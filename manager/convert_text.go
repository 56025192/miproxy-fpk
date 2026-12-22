package main

import (
	"net"
	"strings"
)

// A Clash document is passed on intact. For INI clients import only the node
// section, never rules, script URLs, rewrites, or remote resource sections.
func (l *nodeList) fromText(data []byte) error {
	section := ""
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(line)
			continue
		}
		if section != "" && section != "[proxy]" && section != "[server_local]" {
			continue
		}
		line = strings.TrimPrefix(line, "- ")
		var p object
		switch {
		case nodeScheme(line) != "":
			if l.format == "" {
				l.format = "节点链接"
			}
			p = parseNode(line)
		case section != "" || (strings.Contains(line, "=") && strings.Contains(line, ",") && !strings.Contains(line, ": ")):
			p = parseClientNode(line)
			if p != nil && l.format == "" {
				l.format = "Surge / Quantumult X"
			}
		case l.total == 0 && (strings.HasPrefix(line, "---") || strings.HasPrefix(line, "%YAML") || strings.HasPrefix(line, "{") || strings.Contains(line, ": ") || strings.HasSuffix(line, ":")):
			return nil
		}
		if err := l.add(p); err != nil {
			return err
		}
	}
	if l.format == "" {
		return errSubscription
	}
	return nil
}

// Surge: Name = ss, host, port, encrypt-method=..., password=...
// Quantumult X: shadowsocks=host:port, method=..., password=..., tag=Name
func parseClientNode(line string) object {
	if len(line) > 128<<10 {
		return nil
	}
	name, body, ok := strings.Cut(line, "=")
	if !ok {
		return nil
	}
	parts := strings.Split(body, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	var host, port, kind string
	if h, p, err := net.SplitHostPort(parts[0]); err == nil {
		kind, host, port = strings.ToLower(strings.TrimSpace(name)), h, p
		name = ""
		parts = parts[1:]
	} else if len(parts) >= 3 {
		kind, host, port = strings.ToLower(parts[0]), parts[1], parts[2]
		parts = parts[3:]
	} else {
		return nil
	}
	opts := map[string]string{}
	for _, part := range parts {
		key, val, ok := strings.Cut(part, "=")
		if !ok {
			return nil
		}
		key = strings.ToLower(strings.TrimSpace(key))
		switch key {
		case "tag", "password", "username", "method", "encrypt-method", "tls", "sni", "tls-host", "skip-cert-verify", "tls-verification", "udp-relay", "fast-open", "tfo", "obfs", "obfs-host", "obfs-uri", "ws", "ws-path", "ws-headers":
			opts[key] = strings.TrimSpace(val)
		default:
			return nil
		}
	}
	if opts["tag"] != "" {
		name = opts["tag"]
	}
	p := object{"name": name, "server": host, "port": port, "type": kind, "password": opts["password"], "udp": opts["udp-relay"] == "true"}
	tls := opts["tls"] == "true"
	switch kind {
	case "shadowsocks", "ss":
		cipher := opts["method"]
		if cipher == "" {
			cipher = opts["encrypt-method"]
		}
		if cipher == "" || opts["obfs"] != "" {
			return nil
		}
		p["type"], p["cipher"] = "ss", cipher
	case "http", "https", "socks5", "socks5-tls":
		if kind == "https" {
			p["type"], tls = "http", true
		}
		if kind == "socks5-tls" {
			p["type"], tls = "socks5", true
		}
		p["username"] = opts["username"]
	case "vmess":
		uuid := opts["username"]
		if uuid == "" {
			uuid = opts["password"]
		}
		p["uuid"], p["cipher"], p["alterId"] = uuid, "auto", 0
		delete(p, "password")
	case "trojan":
		tls = true
	default:
		return nil
	}
	obfs := opts["obfs"]
	switch obfs {
	case "", "ws":
	case "over-tls", "wss":
		tls = true
	default:
		return nil
	}
	if opts["ws"] == "true" || obfs == "ws" || obfs == "wss" {
		if kind != "vmess" && kind != "trojan" {
			return nil
		}
		path := opts["ws-path"]
		if path == "" {
			path = opts["obfs-uri"]
		}
		hostHeader := opts["obfs-host"]
		if header := opts["ws-headers"]; header != "" {
			key, value, ok := strings.Cut(header, ":")
			if !ok || !strings.EqualFold(key, "Host") || strings.Contains(value, "|") {
				return nil
			}
			hostHeader = strings.TrimSpace(value)
		}
		ws := object{"path": path}
		if hostHeader != "" {
			ws["headers"] = object{"Host": hostHeader}
		}
		p["network"], p["ws-opts"] = "ws", ws
	}
	if tls {
		sni := opts["sni"]
		if sni == "" {
			sni = opts["tls-host"]
		}
		if sni == "" {
			sni = opts["obfs-host"]
		}
		key := "servername"
		if kind == "trojan" {
			key = "sni"
		}
		p["tls"], p[key], p["skip-cert-verify"] = true, sni, opts["skip-cert-verify"] == "true" || opts["tls-verification"] == "false"
	}
	return p
}
