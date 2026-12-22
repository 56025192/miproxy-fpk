package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/metacubex/mihomo/common/convert"
	mihomolog "github.com/metacubex/mihomo/log"
	"go.yaml.in/yaml/v3"
)

func init() {
	// The library's warnings can contain an entire rejected share URI.
	// This affects the embedded parser only, not the separate mihomo process.
	mihomolog.SetLevel(mihomolog.SILENT)
}

var errSubscription = errors.New("未识别到可用节点，请检查订阅是否过期，或使用 Clash、通用 Base64、节点链接或受支持的 JSON")

func subscriptionURL(link string) string {
	for _, prefix := range []string{"sub://", "shadowrocket://add/"} {
		if strings.HasPrefix(link, prefix) {
			body, _, _ := strings.Cut(strings.TrimPrefix(link, prefix), "#")
			if b, err := convert.TryDecodeBase64(body); err == nil {
				return strings.TrimSpace(string(b))
			}
		}
	}
	u, err := url.Parse(link)
	if err == nil {
		switch strings.ToLower(u.Scheme + "://" + u.Host) {
		case "clash://install-config", "clashmeta://install-config", "sing-box://import-remote-profile":
			return u.Query().Get("url") // The usual HTTP(S) validation still applies.
		}
	}
	return link
}

func nodeScheme(line string) string {
	scheme, _, ok := strings.Cut(line, "://")
	if !ok {
		return ""
	}
	switch scheme = strings.ToLower(scheme); scheme {
	case "ss", "ssr", "vmess", "vless", "trojan", "hysteria", "hysteria2", "hy2", "tuic", "anytls", "socks", "socks5", "socks5h", "http", "https", "mierus":
		return scheme
	}
	return ""
}

func trimSubscription(raw []byte) []byte {
	return bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(raw), []byte("\xef\xbb\xbf")))
}

// Keep native Clash documents byte-for-byte, including their rules and providers.
// All other formats are converted before candidate validation and cache writes.
func normalizeSubscription(raw []byte) ([]byte, string, error) {
	if raw == nil {
		return nil, "", nil
	}
	if len(raw) > maxSub {
		return nil, "", errors.New("订阅超过 16 MiB")
	}
	data := trimSubscription(raw)
	prefix := ""
	for depth := 0; depth < 2 && !bytes.ContainsAny(data, ":{[<"); depth++ {
		b, err := convert.TryDecodeBase64(strings.Map(func(r rune) rune {
			switch r {
			case ' ', '\t', '\r', '\n':
				return -1
			}
			return r
		}, string(data)))
		if err != nil || !utf8.Valid(b) {
			break
		}
		data = trimSubscription(b)
		prefix = "Base64 · "
	}
	if len(data) == 0 || data[0] == '<' || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, "", errSubscription
	}
	var list nodeList
	switch {
	case (data[0] == '{' || data[0] == '[') && json.Valid(data):
		var doc any
		if json.Unmarshal(data, &doc) != nil || !boundedDepth(doc, 32) {
			return nil, "", errSubscription
		}
		if m, ok := doc.(object); !ok || (m["proxies"] == nil && m["proxy-providers"] == nil) {
			if err := list.fromJSON(doc); err != nil {
				return nil, "", err
			}
		}
	default:
		if err := list.fromText(data); err != nil {
			return nil, "", err
		}
	}
	if list.format == "" {
		if prefix != "" {
			return data, prefix + "Clash", nil
		}
		return raw, "", nil
	}
	if len(list.nodes) == 0 {
		return nil, "", errSubscription
	}
	group := object{"name": "PROXY", "type": "select", "proxies": append(list.names, "DIRECT", "REJECT")}
	out, err := yaml.Marshal(object{"proxies": list.nodes, "proxy-groups": []object{group}})
	if err != nil || len(out) > maxSub {
		return nil, "", errors.New("转换失败或转换后超过 16 MiB")
	}
	report := fmt.Sprintf("%s%s · %d 个节点", prefix, list.format, len(list.nodes))
	if n := list.total - len(list.nodes); n > 0 {
		report += fmt.Sprintf(" · 跳过 %d 项", n)
	}
	return out, report, nil
}

type nodeList struct {
	format string
	nodes  []object
	names  []string
	seen   map[string]int
	total  int
}

func str(v any) string { s, _ := v.(string); return s }

func (l *nodeList) add(p object) error {
	l.total++
	if l.total > 10000 {
		return errors.New("单份订阅最多转换 10000 项")
	}
	if p == nil {
		return nil
	}
	port, err := strconv.Atoi(fmt.Sprint(p["port"]))
	if err != nil || port < 1 || port > 65535 || str(p["type"]) == "" || strings.TrimSpace(str(p["server"])) == "" {
		return nil
	}
	p["port"] = port
	switch p["type"] {
	case "vless", "vmess":
		if str(p["uuid"]) == "" {
			return nil
		}
	case "ss", "ssr", "trojan", "hysteria2", "anytls":
		if str(p["password"]) == "" {
			return nil
		}
	}
	if l.seen == nil {
		l.seen = map[string]int{"PROXY": 1, "GLOBAL": 1, "DIRECT": 1, "REJECT": 1, "REJECT-DROP": 1, "PASS": 1, "COMPATIBLE": 1}
	}
	name := strings.TrimSpace(str(p["name"]))
	if name == "" {
		name = fmt.Sprintf("%s %d", strings.ToUpper(str(p["type"])), l.total)
	}
	base := name
	for l.seen[name] > 0 {
		l.seen[base]++
		name = fmt.Sprintf("%s (%d)", base, l.seen[base])
	}
	l.seen[name] = 1
	p["name"] = name
	l.names = append(l.names, name)
	l.nodes = append(l.nodes, p)
	return nil
}

// Parse separately so a malformed entry cannot abort a mixed subscription.
func parseNode(line string) (node object) {
	defer func() {
		if recover() != nil {
			node = nil
		}
	}()
	scheme := nodeScheme(line)
	if scheme == "" || len(line) > 128<<10 {
		return nil
	}
	if scheme == "vmess" || scheme == "ss" {
		_, body, _ := strings.Cut(line, "://")
		payload, remark, _ := strings.Cut(body, "#")
		if decoded, err := convert.TryDecodeBase64(payload); err == nil {
			if scheme == "vmess" {
				var fields object
				if json.Unmarshal(decoded, &fields) != nil || fields == nil || !boundedDepth(fields, 32) {
					return nil
				}
				if str(fields["ps"]) == "" {
					fields["ps"], _ = url.PathUnescape(remark)
				}
				decoded, _ = json.Marshal(fields)
				line = "vmess://" + base64.StdEncoding.EncodeToString(decoded)
			} else {
				if at := bytes.LastIndexByte(decoded, '@'); at >= 0 {
					auth, address := string(decoded[:at]), string(decoded[at+1:])
					line = "ss://" + base64.RawURLEncoding.EncodeToString([]byte(auth)) + "@" + address + "#" + remark
				}
			}
		}
	}
	nodes, err := convert.ConvertsV2Ray([]byte(line))
	if err != nil || len(nodes) != 1 {
		return nil
	}
	p := nodes[0]
	if scheme == "http" || scheme == "https" || str(p["type"]) == "socks5" {
		u, err := url.Parse(line)
		if err != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
			return nil
		}
		if password, ok := u.User.Password(); ok {
			p["username"], p["password"] = u.User.Username(), password
		}
		p["skip-cert-verify"] = false
	}
	return p
}
