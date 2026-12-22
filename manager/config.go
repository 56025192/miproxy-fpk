package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

type settings struct {
	Port            int
	Tun             bool
	User, Password  string
	Type, URL, Path string
	Hours           int
	Mode            string
	DNSListen       string
	ActiveID        string
	Profiles        []profile
}

// v2.7's settings writer sometimes appended several keys to the same line.
// Only split the two affected records, never passwords or URLs.
var legacySeparator = regexp.MustCompile(`; (wizard_(?:api_port|tun_enable|refresh_interval)=)`)

func legacy(data []byte) (settings, error) {
	s := settings{Port: 7890, Type: "none"}
	fields := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "wizard_http_port=") || strings.HasPrefix(line, "wizard_sub_type=") {
			line = legacySeparator.ReplaceAllString(line, "\n$1")
		}
		for _, record := range strings.Split(line, "\n") {
			k, v, ok := strings.Cut(strings.TrimSuffix(record, "\r"), "=")
			if ok {
				fields[k] = v
			}
		}
	}
	if v := fields["wizard_http_port"]; v != "" {
		s.Port, _ = strconv.Atoi(v)
	}
	if v := fields["wizard_sub_type"]; v != "" {
		s.Type = v
	}
	s.Tun = fields["wizard_tun_enable"] == "true"
	s.User, s.Password = fields["wizard_proxy_user"], fields["wizard_proxy_pass"]
	s.URL, s.Path = fields["wizard_sub_url"], fields["wizard_sub_path"]
	s.Hours, _ = strconv.Atoi(fields["wizard_refresh_interval"])
	if fields["wizard_http_port"] == "" || fields["wizard_sub_type"] == "" {
		return s, errors.New("旧版设置为空或不完整")
	}
	return s, s.validate()
}

func (s *settings) wizard() error {
	for k, p := range map[string]*string{"proxy_user": &s.User, "proxy_pass": &s.Password, "sub_url": &s.URL, "sub_path": &s.Path} {
		if v := os.Getenv("wizard_" + k); v != "" {
			*p = v
		}
	}
	if os.Getenv("wizard_clear_auth") == "yes" {
		s.User = ""
		s.Password = ""
	}
	if v := os.Getenv("wizard_sub_type"); v != "" && v != "keep" {
		s.Type = v
	}
	if v := os.Getenv("wizard_tun_enable"); v != "" && v != "keep" {
		s.Tun = v == "true"
	}
	if v := os.Getenv("wizard_refresh_interval"); v != "" && v != "keep" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return errors.New("无效的刷新时间")
		}
		s.Hours = n
	}
	if s.Type != "remote" {
		s.URL = ""
	} else {
		s.URL = subscriptionURL(strings.TrimSpace(s.URL))
	}
	if s.Type != "local" {
		s.Path = ""
	}
	return s.validate()
}

func (s settings) validate() error {
	if s.Mode != "" && s.Mode != "rule" && s.Mode != "global" && s.Mode != "direct" {
		return errors.New("不支持的代理模式")
	}
	if s.Port < 1 || s.Port > 65535 || s.Hours < 0 || s.Hours > 24 {
		return errors.New("端口或刷新间隔不正确")
	}
	if (s.User == "") != (s.Password == "") || strings.Contains(s.User, ":") {
		return errors.New("请同时填写代理用户名和密码，用户名不能含冒号")
	}
	switch s.Type {
	case "none", "snapshot":
	case "remote":
		u, err := url.Parse(s.URL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return errors.New("请填写有效的 HTTP(S) 订阅地址")
		}
	case "local":
		if !strings.HasPrefix(s.Path, "/") {
			return errors.New("请填写订阅文件的绝对路径")
		}
	default:
		return errors.New("无法识别订阅类型")
	}
	return nil
}

const maxSub = 16 << 20

func subscription(s settings) ([]byte, error) {
	var src io.ReadCloser
	switch s.Type {
	case "none":
		return nil, nil
	case "snapshot":
		return nil, errors.New("已从备份恢复，请添加新订阅以更新")
	case "local":
		fi, err := os.Stat(s.Path)
		if err != nil || !fi.Mode().IsRegular() {
			return nil, errors.New("本地订阅必须是普通文件")
		}
		f, err := os.Open(s.Path)
		if err != nil {
			return nil, errors.New("无法打开本地订阅")
		}
		src = f
	case "remote":
		client := http.Client{Timeout: 60 * time.Second}
		req, err := http.NewRequest("GET", s.URL, nil)
		if err != nil {
			return nil, errors.New("订阅 URL 无效")
		}
		req.Header.Set("User-Agent", "mihomo/MiProxy")
		resp, err := client.Do(req)
		if err != nil {
			return nil, errors.New("订阅下载失败，请检查地址和网络")
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return nil, fmt.Errorf("订阅返回 HTTP %d", resp.StatusCode)
		}
		src = resp.Body
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, maxSub+1))
	if err != nil || len(data) == 0 || len(data) > maxSub {
		return nil, errors.New("订阅读取失败、为空或超过 16 MiB")
	}
	return data, nil
}

type object = map[string]any

func (a app) render(s settings, raw []byte) ([]byte, error) {
	doc := object{}
	if len(raw) > 0 {
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		if dec.Decode(&doc) != nil || dec.Decode(new(any)) != io.EOF {
			return nil, errors.New("请提供单个有效的 Clash YAML 文档")
		}
	}
	nodes, _ := doc["proxies"].([]any)
	providers, _ := doc["proxy-providers"].(object)
	if s.Type != "none" && len(nodes)+len(providers) == 0 {
		return nil, errors.New("订阅没有可用的 proxies 或 proxy-providers")
	}
	filter := []string{"+.lan", "+.local"}
	if s.Type == "remote" {
		u, _ := url.Parse(s.URL)
		filter = append(filter, "+."+u.Hostname())
	}
	cfg := object{
		"mixed-port": s.Port, "mode": "rule", "allow-lan": true, "log-level": "info", "ipv6": false,
		"external-controller-unix": a.coreSocket(), "geodata-mode": true, "geodata-loader": "memconservative",
		"tun": object{"enable": s.Tun, "stack": "mixed", "device": "miproxy", "mtu": 1500, "strict-route": true,
			"auto-route": true, "auto-redirect": true, "auto-detect-interface": true, "dns-hijack": []string{"any:53", "tcp://any:53"}, "gso": true, "gso-max-size": 65536},
		"dns": object{"enable": true, "enhanced-mode": "fake-ip", "fake-ip-range": "198.18.0.1/16",
			"fake-ip-filter": filter, "nameserver": []string{"223.5.5.5", "119.29.29.29", "8.8.8.8"}},
		"rules": []string{"GEOIP,CN,DIRECT", "MATCH,PROXY"},
	}
	if s.Mode != "" {
		cfg["mode"] = s.Mode
	}
	cfg["profile"] = object{"store-selected": true}
	if s.User != "" {
		cfg["authentication"] = []string{s.User + ":" + s.Password}
	}
	// Subscriptions cannot replace the management channel, listeners or authentication.
	for _, k := range strings.Fields("proxies proxy-providers hosts proxy-groups rules rule-providers sub-rules sniffer") {
		if v := doc[k]; v != nil {
			cfg[k] = v
		}
	}
	if dns, ok := doc["dns"].(object); ok && dns["nameserver"] != nil {
		delete(dns, "listen")
		cfg["dns"] = dns
	}
	if s.Tun || s.DNSListen != "" {
		cfg["dns"].(object)["enable"] = true
	}
	if s.DNSListen != "" {
		cfg["dns"].(object)["listen"] = s.DNSListen
	}
	groups, _ := doc["proxy-groups"].([]any)
	if len(groups) == 0 {
		group := object{"name": "PROXY", "type": "select", "proxies": []string{"DIRECT", "REJECT"}}
		if len(nodes)+len(providers) > 0 {
			group["include-all"] = true
		}
		cfg["proxy-groups"] = []object{group}
	}
	if len(groups) > 0 && doc["rules"] == nil {
		first, _ := groups[0].(object)
		name, _ := first["name"].(string)
		if name == "" {
			return nil, errors.New("缺少代理组名称")
		}
		cfg["rules"] = []string{"GEOIP,CN,DIRECT", "MATCH," + name}
	}
	return yaml.Marshal(cfg)
}
