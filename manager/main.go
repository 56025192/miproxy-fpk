package main

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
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
	s, err := a.read()
	if err != nil {
		return err
	}
	probe, err := net.Listen("tcp", fmt.Sprintf(":%d", s.Port))
	if err != nil {
		return fmt.Errorf("代理端口 %d 不可用", s.Port)
	}
	probe.Close()
	if err := a.check(a.config()); err != nil {
		return err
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
	for range 300 {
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

func (a app) serve() error {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, os.Interrupt)
	ln, err := a.listen()
	if err != nil {
		return err
	}
	defer ln.Close()
	logFile, err := os.OpenFile(a.data+"/info.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	if err = logFile.Chmod(0600); err != nil {
		return err
	}
	child := exec.Command(a.binary(), "-d", a.data, "-f", a.config())
	child.Stdout, child.Stderr = logFile, logFile
	child.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	if err = child.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() { child.Wait(); close(exited) }()
	defer func() {
		child.Process.Signal(syscall.SIGTERM)
		select {
		case <-exited:
		case <-time.After(8 * time.Second):
			child.Process.Kill()
			<-exited
		}
		os.Remove(a.coreSocket())
		os.Remove(a.pid())
	}()
	for {
		select {
		case <-signals:
			return nil
		case <-exited:
			return errors.New("mihomo 初始化失败")
		case <-time.After(100 * time.Millisecond):
			if a.core("GET", "/version", nil) == nil {
				s, err := a.read()
				if err != nil {
					return err
				}
				conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", s.Port), time.Second)
				if err == nil {
					conn.Close()
					goto ready
				}
			}
		}
	}
ready:
	server := http.Server{Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	defer server.Close()
	failure := make(chan error, 1)
	go func() { failure <- server.Serve(ln) }()
	if err = atomicWrite(a.pid(), []byte(fmt.Sprintf("%d %s", os.Getpid(), startTicks(os.Getpid())))); err != nil {
		return err
	}
	go a.schedule()
	select {
	case <-signals:
		return nil
	case <-exited:
		return errors.New("mihomo 意外停止")
	case err := <-failure:
		return err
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
		case "install", "upgrade":
			return a.install()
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
