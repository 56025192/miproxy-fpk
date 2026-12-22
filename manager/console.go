package main

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type action struct {
	Action, URL, User, Password, Source, Mode string
	Hours, Port                               int
	Tun, ClearAuth, AllowReset                bool
	Content, ID, Name                         string
	Activate                                  bool
	DNS                                       string
}

func (a app) console(token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch r.Method {
		case "GET":
			s, err := a.read()
			issue, _ := os.ReadFile(a.runFile("problem"))
			warning, _ := os.ReadFile(a.runFile("tun-warning"))
			_, repair := os.Stat(a.runFile("repair"))
			if s.Mode == "" {
				s.Mode = "rule"
			}
			if s.Port == 0 {
				s.Port = 7890
			}
			var last time.Time
			if fi, e := os.Stat(a.cache()); e == nil {
				last = fi.ModTime()
			}
			host := ""
			if u, e := url.Parse(s.URL); e == nil {
				host = u.Hostname()
			}
			online := a.live()
			t := a.inspectTun(online)
			json.NewEncoder(w).Encode(object{
				"token": token, "online": online, "problem": string(issue), "repair": repair == nil || err != nil,
				"tunStatus": t, "tunActive": online && t.active(), "tunIssue": t.issue(), "warning": string(warning), "root": os.Geteuid() == 0,
				"mode": s.Mode, "tun": s.Tun, "port": s.Port, "auth": s.User != "", "dns": s.DNSListen,
				"activeID": s.ActiveID, "profiles": s.publicProfiles(), "source": s.Type, "host": host, "hours": s.Hours, "updated": last.Unix(),
			})
		case "POST":
			if r.Header.Get("X-MiProxy") != token {
				http.Error(w, "页面已过期，请刷新", 403)
				return
			}
			var in action
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24<<20))
			dec.DisallowUnknownFields()
			if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
				http.Error(w, "请求内容无效或文件过大", 400)
				return
			}
			err := a.lock(func() error { return a.change(in) })
			if err != nil {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(object{"error": err.Error()})
				return
			}
			json.NewEncoder(w).Encode(object{"ok": true})
		default:
			http.Error(w, "method not allowed", 405)
		}
	}
}

func (a app) change(in action) (result error) {
	defer func() {
		label := map[string]string{
			"profile-add": "添加订阅", "profile-edit": "编辑订阅", "profile-refresh": "刷新订阅", "profile-delete": "删除订阅",
			"profile-switch": "切换订阅", "profile-pause": "停用订阅",
			"retry": "重试启动", "refresh": "刷新订阅", "source": "更新订阅",
			"mode": "切换模式", "settings": "保存设置", "recover": "恢复配置", "tun": "关闭 TUN",
		}[in.Action]
		if label == "" {
			return
		}
		category := "设置"
		switch in.Action {
		case "source", "refresh", "profile-add", "profile-edit", "profile-delete", "profile-refresh", "profile-switch", "profile-pause":
			category = "订阅"
		case "tun":
			category = "TUN"
			if in.Tun {
				label = "启用 TUN"
			}
		}
		if result == nil {
			a.event("info", category, label+"成功")
		} else {
			a.event("warn", category, label+"失败，请检查状态和参数")
		}
	}()

	if in.Action == "retry" {
		if _, e := os.Stat(a.runFile("repair")); e == nil {
			if e = a.install(true); e != nil {
				return e
			}
			os.Remove(a.runFile("repair"))
		}
		return a.retry()
	}
	s, err := a.read()
	_, problem := os.Stat(a.runFile("repair"))
	if err != nil || problem == nil {
		if in.Action != "recover" || !in.AllowReset {
			return errors.New("请先恢复旧配置，或明确选择重新设置")
		}
		if in.User == "" || in.Password == "" {
			return errors.New("为防止认证丢失，重新设置时请填写用户名和密码")
		}
		s = settings{Type: "none", Port: 7890}
		err = nil
		for _, f := range geo {
			b, e := os.ReadFile(a.dest + "/data/" + f)
			if e != nil {
				return e
			}
			if e = atomicWrite(a.data+"/"+f, b); e != nil {
				return e
			}
		}
	} else if in.Action == "recover" {
		return errors.New("配置已恢复，请刷新页面")
	}
	if strings.HasPrefix(in.Action, "profile-") {
		return a.changeProfile(s, in)
	}
	var raw []byte
	oldPort := s.Port
	switch in.Action {
	case "refresh":
		if s.Type != "remote" && s.Type != "local" {
			return errors.New("当前订阅无法刷新")
		}
		raw, err = subscription(s)
	case "source":
		s.Hours = in.Hours
		switch in.Source {
		case "none":
			s.Type = "none"
			s.URL = ""
			s.Path = ""
			s.Hours = 0
		case "remote":
			if strings.TrimSpace(in.URL) != "" {
				s.URL = subscriptionURL(strings.TrimSpace(in.URL))
			}
			s.Type = "remote"
			s.Path = ""
			if err = s.validate(); err != nil {
				return err
			}
			raw, err = subscription(s)
		case "snapshot":
			s.Type = "snapshot"
			s.URL = ""
			s.Path = ""
			s.Hours = 0
			raw = []byte(in.Content)
			if len(raw) > maxSub {
				return errors.New("文件超过 16 MiB")
			}
		default:
			return errors.New("请选择订阅类型")
		}
	case "tun":
		if !a.live() {
			return errors.New("请先启动代理内核")
		}
		s.Tun = in.Tun
	case "mode":
		s.Mode = in.Mode
	case "settings", "recover":
		s.Port = in.Port
		s.Tun = in.Tun
		if in.DNS != "" {
			host, port, e := net.SplitHostPort(in.DNS)
			n, pe := strconv.Atoi(port)
			if e != nil || net.ParseIP(host) == nil || pe != nil || n < 1 || n > 65535 {
				return errors.New("DNS 监听请填写 IP 和端口")
			}
		}
		if s.DNSListen != in.DNS && privilegedDNS(in.DNS) {
			return errors.New("该 DNS 端口需要额外权限，请使用 1053 等高端口")
		}
		s.DNSListen = in.DNS
		if in.ClearAuth && in.Action != "recover" {
			s.User = ""
			s.Password = ""
		} else if in.User != "" || in.Password != "" {
			s.User = in.User
			s.Password = in.Password
		}
	default:
		return errors.New("不支持的操作")
	}
	if err != nil {
		return err
	}
	if err = s.validate(); err != nil {
		return err
	}
	if raw == nil && s.Type != "none" {
		raw, err = os.ReadFile(a.cache())
		if err != nil {
			return errors.New("请重新导入订阅")
		}
	}
	if oldPort != s.Port {
		probe, e := net.Listen("tcp", ":"+strconv.Itoa(s.Port))
		if e != nil {
			return errors.New("新端口不可用")
		}
		probe.Close()
	}
	live := a.live()
	if err = a.apply(s, raw, live); err != nil {
		return err
	}
	if in.Action == "recover" {
		os.Remove(a.runFile("repair"))
	}
	if in.Action == "settings" || in.Action == "tun" {
		os.Remove(a.runFile("tun-warning"))
	}
	if !live {
		return a.retry()
	}
	return nil
}

// Linux allows administrators to choose the first unprivileged port.
func privilegedDNS(address string) bool {
	_, port, e := net.SplitHostPort(address)
	if e != nil {
		return false
	}
	n, e := strconv.Atoi(port)
	if e != nil {
		return false
	}
	value, _ := os.ReadFile("/proc/sys/net/ipv4/ip_unprivileged_port_start")
	first, e := strconv.Atoi(strings.TrimSpace(string(value)))
	if e != nil {
		first = 1024
	}
	return n < first
}
