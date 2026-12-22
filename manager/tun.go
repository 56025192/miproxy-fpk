package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const tunDir = "/sys/class/net/miproxy/"

// Only the child needs network administration. Neither a root UID nor a file
// capability proves that the running core actually received it.
type tunStatus struct {
	ManagerUID  int    `json:"managerUID"`
	CoreUID     int    `json:"coreUID"`
	Admin       bool   `json:"admin"`
	Device      bool   `json:"device"`
	ConfigKnown bool   `json:"configKnown"`
	Enabled     bool   `json:"enabled"`
	Link        bool   `json:"link"`
	Index       int    `json:"index"`
	Counters    bool   `json:"counters"`
	Rx          uint64 `json:"rx"`
	Tx          uint64 `json:"tx"`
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

func (t tunStatus) issue() string {
	switch {
	case t.CoreUID < 0:
		return "无法确认 mihomo 进程权限，请检查内核状态"
	case !t.Admin:
		return "mihomo 缺少 CAP_NET_ADMIN 网络管理权限"
	case !t.Device:
		return "无法打开 /dev/net/tun，请检查驱动和设备权限"
	}
	return ""
}
func (t tunStatus) active() bool { return t.ConfigKnown && t.Enabled && t.Link }

func (a app) permissions() tunStatus {
	t := tunStatus{ManagerUID: os.Geteuid(), CoreUID: -1}
	if p := a.coreProcess(); p != nil {
		defer p.Release()
		status, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", p.Pid))
		t.CoreUID, t.Admin = effectiveIdentity(string(status))
	}
	if f, e := os.OpenFile("/dev/net/tun", os.O_RDWR, 0); e == nil {
		t.Device = true
		f.Close()
	}
	return t
}

func (a app) inspectTun(online bool) tunStatus {
	t := a.permissions()
	if !online {
		return t
	}
	client := http.Client{Transport: a.transport(), Timeout: 900 * time.Millisecond}
	if resp, e := client.Get("http://localhost/configs"); e == nil {
		defer resp.Body.Close()
		var cfg struct {
			Tun struct {
				Enable *bool
				Device string
			}
		}
		if resp.StatusCode == 200 && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&cfg) == nil && cfg.Tun.Enable != nil {
			t.ConfigKnown = true
			t.Enabled = *cfg.Tun.Enable && cfg.Tun.Device == "miproxy"
		}
	}
	iface, e := net.InterfaceByName("miproxy")
	if e != nil || iface.Flags&net.FlagUp == 0 {
		return t
	}
	if _, e = os.Stat(tunDir + "tun_flags"); e != nil {
		return t
	}
	t.Link = true
	t.Index = iface.Index
	counter := func(name string) (uint64, error) {
		raw, err := os.ReadFile(tunDir + "statistics/" + name + "_bytes")
		if err != nil {
			return 0, err
		}
		return strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	}
	var rxErr, txErr error
	t.Rx, rxErr = counter("rx")
	t.Tx, txErr = counter("tx")
	t.Counters = rxErr == nil && txErr == nil
	return t
}

func (a app) verifyTun(enable bool) error {
	return a.waitTun(enable, 4*time.Second)
}

func (a app) waitTun(enable bool, timeout time.Duration) error {
	until := time.Now().Add(timeout)
	var t tunStatus
	for time.Now().Before(until) {
		t = a.inspectTun(true)
		if t.ConfigKnown && t.Enabled == enable && t.Link == enable {
			return nil
		}
		if enable && t.ConfigKnown && t.CoreUID >= 0 && (!t.Device || !t.Admin) {
			return errors.New(t.issue())
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !enable {
		return errors.New("未确认 TUN 关闭")
	}
	if reason := t.issue(); reason != "" {
		return errors.New(reason)
	}
	if !t.ConfigKnown {
		return errors.New("无法读取 mihomo 的 TUN 状态")
	}
	if !t.Enabled {
		return errors.New("mihomo 未启用 TUN，请检查设备、路由或防火墙支持")
	}
	return errors.New("miproxy 虚拟网卡未就绪")
}

func (t tunStatus) observation() (string, string, string) {
	next, level, msg := "down", "warn", "已请求开启 TUN，尚未确认内核和网卡状态"
	if t.active() {
		next, level, msg = "up", "info", "内核已启用 TUN，miproxy 网卡在线"
		if t.Counters && (t.Rx > 0 || t.Tx > 0) {
			next, msg = "traffic", fmt.Sprintf("内核与网卡在线，已记录流量（接收 %d B，发送 %d B）", t.Rx, t.Tx)
		}
	}

	return next, level, msg
}

// Log only transitions. Never expose raw mihomo logs, destination hosts,
// credentials, local paths or tokens through the diagnostic endpoint.
func (a app) monitorTun(stop <-chan struct{}) {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	var last string
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			s, e := a.read()
			if e != nil || !s.Tun || !a.live() {
				last = ""
				continue
			}
			t := a.inspectTun(true)
			next, level, msg := t.observation()
			if next != last {
				a.event(level, "TUN", msg)
				last = next
			}
		}
	}
}

func (a app) bootCore(c *coreProcess) error {
	s, err := a.read()
	if err != nil || !s.Tun {
		return a.launch(c)
	}
	if _, e := os.Stat(a.runFile("repair")); e == nil {
		return a.launch(c)
	}
	// Launch before checking capabilities: execve grants the file capability
	// to mihomo, while the manager deliberately has none.
	problem := "内核启动失败，请检查订阅和代理端口"
	if err = a.launch(c); err == nil {
		// On cold starts the API and proxy port can be available several
		// seconds before Linux finishes creating the interface and routes.
		if err = a.waitTun(true, 15*time.Second); err == nil {
			os.Remove(a.runFile("tun-warning"))
			return nil
		}
		problem = err.Error() // only the predefined diagnostic messages from waitTun
	} else if c.cmd == nil {
		// Do not turn TUN off for unrelated preflight failures such as a busy port.
		return err
	}
	log.Print("TUN 启动检查失败 ", err)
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
	if reason := a.permissions().issue(); reason != "" {
		problem = reason
	}
	msg := "TUN 未启动，已恢复普通代理。" + problem
	a.event("warn", "TUN", msg)
	return atomicWrite(a.runFile("tun-warning"), []byte(msg))
}
