package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

func (a app) runFile(name string) string { return a.data + "/run/" + name }
func (a app) live() bool                 { _, e := os.Stat(a.runFile("online")); return e == nil && a.running() }
func (a app) retry() error               { return atomicWrite(a.runFile("retry"), []byte("1")) }
func (a app) problem(text string) {
	log.Print(text)
	a.event("error", "内核", "代理启动失败或意外退出，请检查概览中的错误提示")
	if err := atomicWrite(a.runFile("problem"), []byte(text)); err != nil {
		log.Print(err)
	}
}

type coreProcess struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func (c *coreProcess) stop() {
	if c.cmd == nil {
		return
	}
	c.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-c.done:
	case <-time.After(6 * time.Second):
		c.cmd.Process.Kill()
		<-c.done
	}
	*c = coreProcess{}
}

func (a app) launch(c *coreProcess) error {
	if b, e := os.ReadFile(a.runFile("repair")); e == nil {
		return errors.New(string(b))
	}
	s, e := a.read()
	if e != nil {
		return errors.New("设置不可用，请先恢复配置")
	}
	if e = a.check(a.config()); e != nil {
		return e
	}
	probe, e := net.Listen("tcp", fmt.Sprintf(":%d", s.Port))
	if errors.Is(e, os.ErrPermission) {
		return fmt.Errorf("端口 %d 需要额外权限，请选择 1024 以上端口", s.Port)
	}
	if e != nil {
		return fmt.Errorf("代理端口 %d 已被占用，请在设置中更换端口", s.Port)
	}
	probe.Close()
	f, e := os.OpenFile(a.data+"/info.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	cmd := exec.Command(a.binary(), "-d", a.data, "-f", a.config())
	cmd.Stderr, cmd.Stdout = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	if e = cmd.Start(); e != nil {
		return e
	}
	done := make(chan struct{})
	c.cmd, c.done = cmd, done
	go func() { cmd.Wait(); close(done) }()
	if e = atomicWrite(a.runFile("core.pid"), []byte(fmt.Sprintf("%d %s", cmd.Process.Pid, startTicks(cmd.Process.Pid)))); e != nil {
		return e
	}
	for range 200 {
		select {
		case <-done:
			return errors.New("内核未能启动，请检查订阅或关闭 TUN 后重试")
		case <-time.After(100 * time.Millisecond):
			if a.core("GET", "/version", nil) != nil {
				continue
			}
			conn, e := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", s.Port), time.Second)
			if e == nil {
				conn.Close()
				return nil
			}
		}
	}
	return errors.New("内核启动超时，请检查代理端口和订阅")
}

// Keep the gateway available for repairs, independently of core readiness.
func (a app) serve() error {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	if err := a.stopOrphan(); err != nil {
		return err
	}
	ln, err := a.listen()
	if err != nil {
		return err
	}
	defer ln.Close()
	server := http.Server{Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	failure := make(chan error, 1)
	go func() { failure <- server.Serve(ln) }()
	var child coreProcess
	stop := make(chan struct{})
	a.event("info", "服务", "管理服务已启动，使用非 root 包用户")
	defer close(stop)
	defer func() {
		server.Close()
		a.event("info", "服务", "管理服务正在停止")
		child.stop()
		for _, name := range []string{"core.sock", "online", "core.pid", "manager.pid"} {
			os.Remove(a.runFile(name))
		}
	}()
	boot := func() {
		os.Remove(a.runFile("retry"))
		os.Remove(a.runFile("online"))
		child.stop()
		if err := a.bootCore(&child); err != nil {
			child.stop()
			a.problem(err.Error())
			return
		}
		os.Remove(a.runFile("problem"))
		a.event("info", "内核", "mihomo 控制接口与代理端口已就绪")
		if saved, e := a.read(); e == nil && privilegedDNS(saved.DNSListen) {
			a.event("warn", "设置", "旧 DNS 监听端口需要额外权限，请在高级 DNS 设置改用 1053 或留空")
		}
		if reason := a.permissions().issue(); reason != "" {
			a.event("warn", "TUN", reason)
		} else {
			a.event("info", "TUN", "mihomo 网络权限和设备检查通过")
		}
		if err := atomicWrite(a.runFile("online"), []byte("1")); err != nil {
			a.problem(err.Error())
		}
	}
	boot()
	if err = atomicWrite(a.pid(), []byte(fmt.Sprintf("%d %s", os.Getpid(), startTicks(os.Getpid())))); err != nil {
		return err
	}
	go a.schedule()
	go a.monitorTun(stop)
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-sig:
			return nil
		case err := <-failure:
			return err
		case <-child.done:
			child = coreProcess{}
			os.Remove(a.runFile("online"))
			a.problem("内核意外停止，请重试或检查设置")
		case <-ticker.C:
			if _, e := os.Stat(a.runFile("retry")); e == nil {
				// Never wait behind a stop command which holds the same lock.
				if e = a.withLock(syscall.LOCK_EX|syscall.LOCK_NB, func() error { boot(); return nil }); e != nil && !errors.Is(e, syscall.EWOULDBLOCK) {
					a.problem(e.Error())
				}
			}
		}
	}
}

// Executing a file with capabilities can clear the parent-death signal.
// Only clean up the exact previous core after its supervisor has gone.
func (a app) stopOrphan() error {
	p := a.coreProcess()
	if p == nil {
		return nil
	}
	defer p.Release()
	if err := p.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	for range 60 {
		old := a.coreProcess()
		if old == nil {
			return nil
		}
		old.Release()
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("上一个 mihomo 实例尚未退出，请先停止旧版服务")
}
