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
	Content                                   string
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
			json.NewEncoder(w).Encode(object{
				"token": token, "online": online, "problem": string(issue), "repair": repair == nil || err != nil,
				"tunActive": online && s.Tun && tunUp(), "tunIssue": tunProblem(), "warning": string(warning), "root": os.Geteuid() == 0,
				"mode": s.Mode, "tun": s.Tun, "port": s.Port, "auth": s.User != "", "dns": s.DNSListen,
				"source": s.Type, "host": host, "hours": s.Hours, "updated": last.Unix(),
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

func (a app) change(in action) error {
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
				s.URL = strings.TrimSpace(in.URL)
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
	if in.Action == "settings" {
		os.Remove(a.runFile("tun-warning"))
	}
	if !live {
		return a.retry()
	}
	return nil
}
