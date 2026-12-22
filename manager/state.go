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
	"syscall"
	"time"
)

type app struct{ dest, data, etc string }

func (a app) binary() string   { return a.dest + "/server/mihomo" }
func (a app) config() string   { return a.data + "/config.yaml" }
func (a app) cache() string    { return a.data + "/proxy_providers/subscription.yaml" }
func (a app) settings() string { return a.etc + "/settings.json" }

func (a app) lock(fn func() error) error {
	f, err := os.OpenFile(a.data+"/run/update.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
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
	cfg, err := a.render(s, raw)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	next := []change{{a.cache(), raw}, {a.settings(), encoded}, {a.config(), cfg}}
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
		if live {
			return nil
		}
		return a.check(a.config())
	}
	candidate := a.data + "/run/candidate.yaml"
	if err = atomicWrite(candidate, cfg); err != nil {
		return err
	}
	defer os.Remove(candidate)
	if err = a.check(candidate); err != nil {
		return err
	}
	for _, f := range prev {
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
		if err = a.reload(); err != nil {
			return errors.Join(errors.New("热重载失败，尝试恢复上一份配置"), err, writeFiles(prev), a.reload())
		}
	}
	return nil
}

func (a app) prepare() error {
	for _, dir := range []string{a.data + "/run", a.data + "/proxy_providers", a.etc} {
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

func (a app) install() error {
	// Older versions logged complete subscription URLs. Restrict retained logs too.
	for _, logName := range []string{"info.log", "manager.log", "refresh_sub.log", "install_callback.log", "config_callback.log"} {
		name := a.data + "/" + logName
		if fi, e := os.Lstat(name); e == nil && fi.Mode().IsRegular() {
			if err := os.Chmod(name, 0600); err != nil {
				return err
			}
		}
	}
	for _, name := range geo {
		data, err := os.ReadFile(a.dest + "/data/" + name)
		if err != nil {
			return err
		}
		if err = atomicWrite(a.data+"/"+name, data); err != nil {
			return err
		}
	}
	s, err := a.read()
	old := a.etc + "/settings.conf"
	fresh := false
	if os.IsNotExist(err) {
		b, e := os.ReadFile(old)
		fresh = os.IsNotExist(e)
		if e != nil && !fresh {
			return e
		}
		if fresh {
			if _, e = os.Stat(a.config()); e == nil {
				return errors.New("发现未托管的 config.yaml，请先备份并移走，避免覆盖")
			}
		} else if e = os.Chmod(old, 0600); e != nil {
			return e
		}
		s, err = legacy(b)
	}
	if err != nil {
		return err
	}
	var raw []byte
	if fresh {
		if err = s.wizard(); err != nil {
			return err
		}
		raw, err = subscription(s)
	} else if s.Type != "none" {
		raw, err = os.ReadFile(a.cache())
		if os.IsNotExist(err) {
			raw, err = subscription(s)
		}
	}
	if err != nil {
		return err
	}
	if err = a.apply(s, raw, a.running()); err != nil {
		return err
	}
	// After successful migration remove the old plaintext settings from active use.
	if _, err = os.Stat(old); err == nil {
		return os.Rename(old, old+".bak")
	}
	return nil
}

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
	raw, err := subscription(s)
	if err != nil {
		return err
	}
	return a.apply(s, raw, a.running())
}

func (a app) uninstall() error {
	if err := a.stop(); err != nil {
		return err
	}
	if os.Getenv("wizard_data_action") != "delete" {
		return nil
	}
	// Only files owned by MiProxy. Never follow a directory symlink or touch the original local subscription.
	for _, dir := range []string{"run", "proxy_providers", "target"} {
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
	for _, name := range paths {
		if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
