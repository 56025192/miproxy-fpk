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

func (a app) pid() string { return a.data + "/run/manager.pid" }
func (a app) manager() string {
	return a.dest + "/server/manager"
}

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
	return ownedProcess(a.pid(), a.manager(), "serve", a.data)
}
func (a app) coreProcess() *os.Process {
	return ownedProcess(a.runFile("core.pid"), a.binary(), "-d", a.data, "-f", a.config())
}
func ownedProcess(file string, expected ...string) *os.Process {
	b, err := os.ReadFile(file)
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
	if ticks != startTicks(pid) || !bytes.Equal(args, []byte(strings.Join(expected, "\x00")+"\x00")) {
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
		return a.stopOrphan()
	}
	defer p.Release()
	if err := p.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	for range 150 {
		if !a.running() {
			return a.stopOrphan()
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
	type scheduleKey struct {
		ID, URL string
		Hours   int
	}
	var last scheduleKey
	var next time.Time
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for ; ; <-ticker.C {
		s, err := a.read()
		if err != nil || s.Type != "remote" || s.Hours == 0 {
			next = time.Time{}
			continue
		}
		key := scheduleKey{s.ActiveID, s.URL, s.Hours}
		if key != last || next.IsZero() {
			last = key
			next = time.Now().Add(time.Duration(s.Hours) * time.Hour)
		}
		if time.Now().Before(next) {
			continue
		}
		skipped := false
		err = a.lock(func() error {
			current, e := a.read()
			if e != nil {
				return e
			}
			if current.Type != "remote" || (scheduleKey{current.ActiveID, current.URL, current.Hours}) != key {
				skipped = true
				return nil
			}
			return a.update(true)
		})
		if skipped {
			next = time.Time{}
			continue
		}
		if err != nil {
			log.Println("订阅刷新失败", err)
			a.event("warn", "订阅", "自动刷新失败，请检查订阅和网络")
		} else {
			log.Println("订阅刷新完成")
			a.event("info", "订阅", "自动刷新完成")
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
	if os.Geteuid() == 0 && action != "stop" && action != "status" {
		return errors.New("管理程序拒绝以 root 运行，请检查应用权限与包用户设置")
	}
	if action == "serve" {
		status, err := os.ReadFile("/proc/self/status")
		if err != nil {
			return errors.New("无法校验管理服务权限")
		}
		if uid, admin := effectiveIdentity(string(status)); uid <= 0 || admin {
			return errors.New("拒绝使用特权身份启动管理服务")
		}
		return a.serve()
	}
	if action == "status" {
		if !a.running() {
			os.Exit(3)
		}
		return nil
	}
	if err := a.prepare(); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return errors.New("应用用户无法访问旧版数据。请先备份，确认应用账号有读写权限，或在全新环境安装")
		}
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

func effectiveIdentity(status string) (int, bool) {
	uid := -1
	var caps uint64
	for _, line := range strings.Split(status, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "Uid:":
			if len(fields) > 2 {
				if n, e := strconv.Atoi(fields[2]); e == nil {
					uid = n
				}
			}
		case "CapEff:":
			caps, _ = strconv.ParseUint(fields[1], 16, 64)
		}
	}
	return uid, caps&(1<<12) != 0
}
