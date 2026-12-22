package main

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

func tunProblem() string {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return "无法检查系统网络权限"
	}
	var caps uint64
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "CapEff:"); ok {
			caps, _ = strconv.ParseUint(strings.TrimSpace(v), 16, 64)
		}
	}
	if caps&(1<<12) == 0 {
		return "缺少 CAP_NET_ADMIN 网络管理权限"
	}
	f, err := os.OpenFile("/dev/net/tun", os.O_RDWR, 0)
	if err != nil {
		return "无法打开 /dev/net/tun，请检查系统 TUN 驱动和设备权限"
	}
	f.Close()
	return ""
}
func tunUp() bool {
	iface, e := net.InterfaceByName("miproxy")
	if e != nil || iface.Flags&net.FlagUp == 0 {
		return false
	}
	_, e = os.Stat("/sys/class/net/miproxy/tun_flags")
	return e == nil
}
func verifyTun() error {
	for range 25 {
		if tunUp() {
			return nil
		}
		time.Sleep(120 * time.Millisecond)
	}
	return errors.New("miproxy 虚拟网卡未就绪")
}

// After an upgrade, a previously enabled TUN may no longer be permitted.
// Start with the saved nodes and authentication, keeping the gateway reachable.
func (a app) bootCore(c *coreProcess) error {
	s, err := a.read()
	if err != nil || !s.Tun {
		return a.launch(c)
	}
	if _, e := os.Stat(a.runFile("repair")); e == nil {
		return a.launch(c)
	}
	problem := tunProblem()
	if problem == "" {
		if err = a.launch(c); err != nil {
			problem = err.Error()
		} else if err = verifyTun(); err == nil {
			os.Remove(a.runFile("tun-warning"))
			return nil
		} else {
			problem = err.Error()
		}
	}
	c.stop()
	raw, err := os.ReadFile(a.cache())
	if err != nil && s.Type != "none" {
		return err
	}
	s.Tun = false
	if err = a.apply(s, raw, false); err != nil {
		return err
	}
	if err = a.launch(c); err != nil {
		return err
	}
	return atomicWrite(a.runFile("tun-warning"), []byte("TUN 未启动，已恢复普通代理。"+problem))
}
