package main

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.yaml.in/yaml/v3"
)

// The 2.7 core and refresh worker live outside the package target. Verify
// command lines before signaling anything, even when a PID file still exists.
func (a app) stopLegacy() error {
	for _, worker := range []struct {
		pid  string
		args []string
	}{
		{"refresh_sub.pid", []string{"bash", a.data + "/refresh_sub"}},
		{"app.pid", []string{a.data + "/target/mihomo", "-d", a.data, "-f", a.config()}},
	} {
		file := a.data + "/" + worker.pid
		raw, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		pid, e := strconv.Atoi(strings.TrimSpace(string(raw)))
		if e != nil || pid <= 1 {
			continue
		}
		p, e := os.FindProcess(pid)
		if e != nil {
			continue
		}
		defer p.Release()
		proc := fmt.Sprintf("/proc/%d/cmdline", pid)
		expected := []byte(strings.Join(worker.args, "\x00") + "\x00")
		matches := func() bool { v, _ := os.ReadFile(proc); return bytes.Equal(v, expected) }
		if !matches() {
			continue
		}
		if err = p.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return err
		}
		for i := 0; i < 80 && matches(); i++ {
			if i == 50 {
				if err = p.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
					return err
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		if matches() {
			return errors.New("旧版进程未能停止")
		}
		os.Remove(file)
	}
	return nil
}

// Preserve the pre-upgrade files independently from the normal rotation of .bak files.
func (a app) saveUpgrade() error {
	dir := a.data + "/before-3.1.0"
	if err := os.Mkdir(dir, 0700); err != nil {
		if !os.IsExist(err) {
			return err
		}
		fi, e := os.Lstat(dir)
		if e != nil || !fi.IsDir() {
			return errors.New("备份目录无效")
		}
	}
	for _, p := range []string{a.config(), a.settings(), a.etc + "/settings.conf", a.cache()} {
		for _, src := range []string{p, p + ".bak"} {
			dst := dir + "/" + filepath.Base(src)
			if _, e := os.Lstat(dst); e == nil {
				continue
			}
			b, e := os.ReadFile(src)
			if os.IsNotExist(e) {
				continue
			}
			if e != nil {
				return e
			}
			if e = atomicWrite(dst, b); e != nil {
				return e
			}
		}
	}
	return nil
}

type previousConfig struct {
	Port      int                     `yaml:"mixed-port"`
	Auth      []string                `yaml:"authentication"`
	Tun       struct{ Enable bool }   `yaml:"tun"`
	DNS       struct{ Listen string } `yaml:"dns"`
	Proxies   []any                   `yaml:"proxies"`
	Providers object                  `yaml:"proxy-providers"`
}

func (a app) migrate() (settings, []byte, error) {
	s, err := a.read()
	if err == nil {
		return s, nil, nil
	}
	if !os.IsNotExist(err) {
		return s, nil, err
	}
	// A valid generated config can recover an incomplete old settings file.
	old, readErr := os.ReadFile(a.config())
	var prev previousConfig
	valid := readErr == nil && yaml.Unmarshal(old, &prev) == nil && prev.Port > 0
	var legacyErr error
	for _, file := range []string{a.etc + "/settings.conf", a.etc + "/settings.conf.bak"} {
		b, e := os.ReadFile(file)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return s, nil, e
		}
		s, legacyErr = legacy(b)
		if legacyErr == nil {
			break
		}
	}
	if s.Type == "" || legacyErr != nil {
		if !valid {
			return s, nil, errors.New("旧设置缺失或损坏，请从管理页恢复")
		}
		s = settings{Port: prev.Port, Tun: prev.Tun.Enable, Type: "none"}
		if len(prev.Proxies)+len(prev.Providers) > 0 {
			s.Type = "snapshot"
		}
	}
	if valid {
		s.DNSListen = prev.DNS.Listen
		if s.User == "" && len(prev.Auth) > 0 {
			if len(prev.Auth) != 1 {
				return s, nil, errors.New("旧配置有多组认证，请确认代理账号")
			}
			s.User, s.Password, _ = strings.Cut(prev.Auth[0], ":")
			if s.User == "" || s.Password == "" {
				return s, nil, errors.New("旧代理认证不完整")
			}
		}
	}
	if s.Type == "snapshot" {
		return s, old, s.validate()
	}
	return s, nil, s.validate()
}

func (a app) install(upgrade bool) error {
	for _, name := range []string{a.etc + "/settings.conf", a.config(), a.cache(), a.data + "/info.log", a.data + "/manager.log", a.data + "/refresh_sub.log", a.data + "/install_callback.log", a.data + "/config_callback.log"} {
		if fi, e := os.Lstat(name); e == nil && fi.Mode().IsRegular() {
			if err := os.Chmod(name, 0600); err != nil {
				return err
			}
		}
	}
	existing := upgrade
	for _, file := range []string{a.settings(), a.config(), a.etc + "/settings.conf", a.etc + "/settings.conf.bak", a.cache()} {
		if _, err := os.Stat(file); err == nil {
			existing = true
		}
	}
	var s settings
	var raw []byte
	var err error
	if existing {
		s, raw, err = a.migrate()
	} else {
		s = settings{Port: 7890, Type: "none"}
		err = s.wizard()
	}
	if err != nil {
		return err
	}
	var previous []change
	// Restore GEO files if candidate validation or migration fails.
	for _, name := range geo {
		old, e := os.ReadFile(a.data + "/" + name)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		previous = append(previous, change{a.data + "/" + name, old})
	}
	rollback := func(e error) error { return errors.Join(e, writeFiles(previous)) }
	for _, name := range geo {
		b, e := os.ReadFile(a.dest + "/data/" + name)
		if e != nil {
			return rollback(e)
		}
		if e = atomicWrite(a.data+"/"+name, b); e != nil {
			return rollback(e)
		}
	}
	if s.Type != "none" && raw == nil {
		raw, err = os.ReadFile(a.cache())
		if err != nil && !os.IsNotExist(err) {
			return rollback(err)
		}
	}
	if err == nil {
		err = a.apply(s, raw, a.live())
	}
	if err != nil && s.Type != "none" {
		// Restore from the selected profile before fetching or using old backups.
		if s.ActiveID != "" {
			if raw, err = os.ReadFile(a.profileCache(s.ActiveID)); err == nil {
				err = a.apply(s, raw, a.live())
			}
		}
		if err != nil && s.Type != "snapshot" {
			if raw, err = subscription(s); err == nil {
				err = a.apply(s, raw, a.live())
			}
		}
		if err != nil && existing {
			paths := []string{a.config()}
			// After a switch the generic .bak can belong to another subscription.
			if s.ActiveID == "" {
				paths = append(paths, a.cache()+".bak", a.config()+".bak")
			}
			for _, path := range paths {
				b, e := os.ReadFile(path)
				if e != nil {
					continue
				}
				if e = a.apply(s, b, a.live()); e == nil {
					log.Print("已从上次可用配置恢复节点")
					err = nil
					break
				}
			}
		}
	}
	if err != nil {
		return rollback(err)
	}
	if _, e := os.Stat(a.etc + "/settings.conf"); e == nil {
		if e = os.Rename(a.etc+"/settings.conf", a.etc+"/settings.conf.bak"); e != nil {
			return e
		}
	}
	return nil
}

func (a app) upgrade() error {
	if err := a.stop(); err != nil {
		return err
	}
	if err := a.stopLegacy(); err != nil {
		return err
	}
	if err := a.saveUpgrade(); err != nil {
		return fmt.Errorf("升级备份失败: %w", err)
	}
	if err := a.install(true); err != nil {
		log.Print("迁移未完成，进入恢复模式 ", err)
		if e := atomicWrite(a.data+"/run/repair", []byte("旧配置无法自动迁移，原文件已保留。请检查设置或重新导入订阅。")); e != nil {
			return e
		}
	} else {
		os.Remove(a.data + "/run/repair")
	}
	os.Remove(a.data + "/run/resume")
	if os.Getenv("wizard_after_upgrade") == "stop" {
		return nil
	}
	return a.start()
}
