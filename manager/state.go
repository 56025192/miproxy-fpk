package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type app struct{ dest, data, etc string }

func (a app) binary() string   { return a.dest + "/server/mihomo" }
func (a app) config() string   { return a.data + "/config.yaml" }
func (a app) cache() string    { return a.data + "/proxy_providers/subscription.yaml" }
func (a app) settings() string { return a.etc + "/settings.json" }

func (a app) lock(fn func() error) error {
	return a.withLock(syscall.LOCK_EX, fn)
}

func (a app) withLock(flags int, fn func() error) error {
	f, err := os.OpenFile(a.data+"/run/update.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), flags); err != nil {
		return err
	}
	return fn()
}

func atomicWrite(name string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".miproxy-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}

func (a app) read() (settings, error) {
	var s settings
	data, err := os.ReadFile(a.settings())
	if err != nil {
		return s, err
	}
	if json.Unmarshal(data, &s) != nil {
		return s, errors.New("设置文件已损坏")
	}
	if err := s.checkProfiles(); err != nil {
		return s, err
	}
	return s, s.validate()
}

func (a app) check(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, a.binary(), "-t", "-d", a.data, "-f", path)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("mihomo 配置校验失败，请检查订阅、规则和数据文件 (%w)", err)
	}
	return nil
}

func (a app) reload() error {
	payload, _ := json.Marshal(map[string]string{"path": a.config()})
	return a.core("PUT", "/configs?force=true", bytes.NewReader(payload))
}

type change struct {
	path string
	data []byte
}

func writeFiles(files []change) error {
	var errs []error
	for _, f := range files {
		if f.data == nil {
			if err := os.Remove(f.path); err != nil && !os.IsNotExist(err) {
				errs = append(errs, err)
			}
		} else if err := atomicWrite(f.path, f.data); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Keep the previous validated configuration available until the live core accepts the new one.
func (a app) apply(s settings, raw []byte, live bool) error {
	if live && s.Tun {
		if reason := a.permissions().issue(); reason != "" {
			a.event("warn", "TUN", reason)
			return errors.New(reason)
		}
	}
	raw, report, err := normalizeSubscription(raw)
	if err != nil {
		return err
	}
	cfg, err := a.render(s, raw)
	if err != nil {
		return err
	}
	profileWrite, err := a.syncProfileCache(&s, raw, report)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	next := []change{{a.cache(), raw}, {a.settings(), encoded}, {a.config(), cfg}}
	if profileWrite != nil {
		next = append(next, *profileWrite)
	}
	var prev []change
	same := true
	for _, file := range next {
		old, err := os.ReadFile(file.path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if !bytes.Equal(old, file.data) {
			same = false
		}
		prev = append(prev, change{file.path, old})
	}
	if same {
		if live && s.Tun {
			return a.verifyTun(true)
		}
		if live {
			return nil
		}
		return a.check(a.config())
	}
	if err = a.checkCandidate(cfg); err != nil {
		return err
	}
	for _, f := range prev[:3] {
		if f.data != nil {
			if err = atomicWrite(f.path+".bak", f.data); err != nil {
				return err
			}
		}
	}
	if err = writeFiles(next); err != nil {
		return errors.Join(err, writeFiles(prev))
	}
	if live {
		err = a.reload()
		var previous settings
		_ = json.Unmarshal(prev[1].data, &previous)
		if err == nil && (s.Tun || previous.Tun) {
			err = a.verifyTun(s.Tun)
			if err != nil {
				a.event("warn", "TUN", err.Error())
			}
		}
		if err != nil {
			rollback := errors.Join(writeFiles(prev), a.reload())
			if rollback != nil {
				a.event("error", "内核", "热重载和回滚均未完成，请检查配置并重启")
			} else {
				a.event("warn", "内核", "热重载失败，已重新加载上一份配置")
			}
			return errors.Join(errors.New("热重载失败，尝试恢复上一份配置"), err, rollback)
		}
	}
	if report != "" {
		a.event("info", "订阅", "本地转换完成 · "+report)
	}
	return nil
}

func (a app) prepare() error {
	for _, dir := range []string{a.data + "/run", a.data + "/proxy_providers", a.data + "/sources", a.etc} {
		if dir != a.etc {
			if fi, e := os.Lstat(dir); e == nil && fi.Mode()&os.ModeSymlink != 0 {
				return errors.New("拒绝使用链接形式的运行子目录")
			}
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	if err := os.Chmod(a.data+"/run", 0700); err != nil {
		return err
	}
	return nil
}

var geo = []string{"geoip.dat", "geosite.dat", "Country.mmdb"}

func (a app) update(refresh bool) error {
	s, err := a.read()
	if err != nil {
		return err
	}
	if refresh {
		if s.Type != "remote" {
			return errors.New("当前未配置远程订阅")
		}
	} else if err = s.wizard(); err != nil {
		return err
	}
	var raw []byte
	if s.Type == "snapshot" {
		raw, err = os.ReadFile(a.cache())
	} else {
		raw, err = subscription(s)
	}
	if err != nil {
		return err
	}
	live := a.live()
	if err = a.apply(s, raw, live); err != nil {
		return err
	}
	if !live && a.running() {
		return a.retry()
	}
	return nil
}

func (a app) uninstall() error {
	if err := a.stop(); err != nil {
		return err
	}
	if os.Getenv("wizard_data_action") != "delete" {
		return nil
	}
	// Only files owned by MiProxy. Never follow a directory symlink or touch the original local subscription.
	for _, dir := range []string{"run", "proxy_providers", "sources", "target"} {
		if fi, e := os.Lstat(a.data + "/" + dir); e == nil && fi.Mode()&os.ModeSymlink != 0 {
			return errors.New("拒绝清理链接目录")
		}
	}
	paths := []string{a.settings(), a.etc + "/settings.conf", a.config(), a.cache()}
	for _, p := range paths {
		paths = append(paths, p+".bak")
	}
	for _, name := range append(geo, "cache.db", "cache.db-shm", "cache.db-wal", "info.log", "manager.log", "refresh_sub", "refresh_sub.log", "refresh_sub.lock", "refresh_sub.pid", "app.pid", "install_callback.log", "config_callback.log", "upgrade_init.log", "upgrade_callback.log", "run/resume", "run/update.lock", "run/core.sock", "run/manager.pid", "run/candidate.yaml", "target/mihomo") {
		paths = append(paths, a.data+"/"+name)
	}
	original := paths
	for _, backup := range []string{"before-2.9", "before-3.0.1", "before-3.1.0", "before-3.1.1"} {
		dir := a.data + "/" + backup
		if fi, e := os.Lstat(dir); e == nil && fi.IsDir() {
			for _, p := range original {
				paths = append(paths, dir+"/"+filepath.Base(p))
			}
		}
	}
	for _, name := range []string{"repair", "retry", "online", "problem", "tun-warning", "core.pid", "events.json", "events.lock"} {
		paths = append(paths, a.data+"/run/"+name)
	}
	entries, err := os.ReadDir(a.data + "/sources")
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".yaml")
		if ok && profileID.MatchString(id) && e.Type().IsRegular() {
			paths = append(paths, a.profileCache(id))
		}
	}
	for _, name := range paths {
		if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
