package main

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func (a app) pid() string     { return a.data + "/run/manager.pid" }
func (a app) manager() string { return a.dest + "/server/manager" }

// Linux stat field 22 stays fixed throughout a process lifetime. The name in
// parentheses can contain spaces, so count from the final closing parenthesis.
func startTicks(pid int) string {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:]))
	if len(fields) < 20 {
		return ""
	}
	return fields[19]
}

// Never signal a recycled PID or another application's mihomo instance.
func (a app) process() *os.Process {
	b, err := os.ReadFile(a.pid())
	if err != nil {
		return nil
	}
	pidText, ticks, _ := strings.Cut(string(b), " ")
	pid, err := strconv.Atoi(pidText)
	if err != nil || pid <= 1 || ticks == "" {
		return nil
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return nil
	}
	base := fmt.Sprintf("/proc/%d/", pid)
	args, _ := os.ReadFile(base + "cmdline")
	if ticks != startTicks(pid) || !bytes.Equal(args, []byte(a.manager()+"\x00serve\x00"+a.data+"\x00")) {
		proc.Release()
		return nil
	}
	return proc
}
func (a app) running() bool {
	p := a.process()
	if p == nil {
		return false
	}
	p.Release()
	return true
}

func (a app) stop() error {
	p := a.process()
	if p == nil {
		return nil
	}
	defer p.Release()
	if err := p.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	for range 150 {
		if !a.running() {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("MiProxy 未在 15 秒内停止")
}

func (a app) start() error {
	if a.running() {
		return nil
	}
	f, err := os.OpenFile(a.data+"/manager.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.Command(a.manager(), "serve", a.data)
	cmd.Env = []string{"TRIM_PKGVAR=" + a.data, "TRIM_PKGETC=" + a.etc, "TRIM_APPDEST=" + a.dest, "PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=" + a.data}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout = f
	cmd.Stderr = f
	if err = cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for range 950 {
		select {
		case <-done:
			return errors.New("MiProxy 启动失败，请查看 manager.log 和 info.log")
		case <-time.After(100 * time.Millisecond):
			if a.running() {
				return nil
			}
		}
	}
	cmd.Process.Signal(syscall.SIGTERM)
	return errors.New("等待 MiProxy 启动超时")
}

func (a app) schedule() {
	var last settings
	var next time.Time
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ; ; <-ticker.C {
		s, err := a.read()
		if err != nil || s.Type != "remote" || s.Hours == 0 {
			next = time.Time{}
			continue
		}
		if s != last || next.IsZero() {
			last = s
			next = time.Now().Add(time.Duration(s.Hours) * time.Hour)
		}
		if time.Now().Before(next) {
			continue
		}
		err = a.lock(func() error {
			current, e := a.read()
			if e != nil || current != s {
				return e
			}
			return a.update(true)
		})
		if err != nil {
			log.Println("订阅刷新失败", err)
		} else {
			log.Println("订阅刷新完成")
		}
		next = time.Now().Add(time.Duration(s.Hours) * time.Hour)
	}
}

func (a app) run(action string) error {
	for _, dir := range []string{a.data, a.etc, a.dest} {
		if !filepath.IsAbs(dir) || filepath.Clean(dir) == "/" {
			return errors.New("缺少有效的飞牛应用路径")
		}
	}
	if action == "serve" {
		return a.serve()
	}
	if action == "status" {
		if !a.running() {
			os.Exit(3)
		}
		return nil
	}
	if err := a.prepare(); err != nil {
		return err
	}
	return a.lock(func() error {
		switch action {
		case "install":
			if err := a.install(false); err != nil {
				return err
			}
			os.Remove(a.data + "/run/repair")
			return nil
		case "upgrade":
			return a.upgrade()
		case "config", "refresh":
			return a.update(action == "refresh")
		case "uninstall":
			return a.uninstall()
		case "start":
			return a.start()
		case "stop":
			return a.stop()
		case "restart":
			if err := a.stop(); err != nil {
				return err
			}
			return a.start()
		default:
			return errors.New("未知操作")
		}
	})
}

func main() {
	syscall.Umask(0077)
	a := app{os.Getenv("TRIM_APPDEST"), os.Getenv("TRIM_PKGVAR"), os.Getenv("TRIM_PKGETC")}
	if len(os.Args) < 2 {
		os.Exit(1)
	}
	if err := a.run(os.Args[1]); err != nil {
		log.Println(err)
		if p := os.Getenv("TRIM_TEMP_LOGFILE"); p != "" {
			os.WriteFile(p, []byte(err.Error()+"\n"), 0600)
		}
		os.Exit(1)
	}
}
