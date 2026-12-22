package main

import (
	"bytes"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestClashPassThrough(t *testing.T) {
	for _, s := range []string{
		"# sample\n---\nproxies: []\nproxy-providers: {p: {type: file}}\n",
		"proxies:\n  - {name: demo, server: test.invalid, port: 80, type: http}\n",
		`{"proxies":[{"name":"demo","server":"test.invalid","port":80,"type":"http"}]}`,
	} {
		got, report, err := normalizeSubscription([]byte(s))
		if err != nil || string(got) != s || report != "" {
			t.Fatalf("native document changed: %v %s", err, report)
		}
		got, report, err = normalizeSubscription([]byte(base64.RawURLEncoding.EncodeToString([]byte(s))))
		if err != nil || !bytes.Equal(got, bytes.TrimSpace([]byte(s))) || !strings.Contains(report, "Base64") {
			t.Fatalf("wrapped Clash: %v %s", err, report)
		}
	}
}

func TestNodeConversion(t *testing.T) {
	const uuid = "12345678-1234-4123-8123-123456789abc"
	vmess := base64.RawURLEncoding.EncodeToString([]byte(`{"v":"2","add":"host.invalid","port":"443","id":"` + uuid + `","net":"ws","path":"/ws","tls":"tls"}`))
	ss := base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:demo"))
	legacy := base64.StdEncoding.EncodeToString([]byte("aes-128-gcm:demo@host.invalid:443"))
	for _, tc := range []struct{ scheme, link, key, want string }{
		{"vmess", "vmess://" + vmess + "#example", "name", "example"},
		{"vless", "vless://" + uuid + "@host.invalid:443?security=tls&type=ws&path=%2Fws&sni=sni.invalid", "servername", "sni.invalid"},
		{"trojan", "trojan://a%23b@host.invalid:443#example", "password", "a#b"},
		{"ss", "ss://" + ss + "@host.invalid:443#example", "cipher", "aes-128-gcm"},
		{"ss", "ss://" + legacy + "#example", "password", "demo"},
		{"hysteria2", "hy2://a%40b@host.invalid:443?sni=sni.invalid", "password", "a@b"},
		{"anytls", "anytls://abc@host.invalid:443?sni=sni.invalid", "password", "abc"},
		{"tuic", "tuic://" + uuid + ":pass@host.invalid:443", "uuid", uuid},
		{"socks5", "socks5://alice:p%3Aass@host.invalid:443", "password", "p:ass"},
		{"http", "https://alice:pass@host.invalid:443", "username", "alice"},
	} {
		t.Run(tc.scheme, func(t *testing.T) {
			b := base64.RawURLEncoding.EncodeToString([]byte(tc.link))
			raw := []byte("\ufeff " + b[:10] + "\r\n " + b[10:])
			out, report, err := normalizeSubscription(raw)
			if err != nil || !strings.Contains(report, "Base64") {
				t.Fatalf("conversion failed: %s %v", report, err)
			}
			var doc struct{ Proxies []object }
			if yaml.Unmarshal(out, &doc) != nil || len(doc.Proxies) != 1 {
				t.Fatalf("invalid output")
			}
			p := doc.Proxies[0]
			if p["type"] != tc.scheme || p[tc.key] != tc.want || p["port"] != 443 || p["server"] != "host.invalid" {
				t.Errorf("wrong result: %v", p)
			}
			if p["skip-cert-verify"] == true {
				t.Error("TLS verification disabled")
			}
		})
	}
}

func TestMixedAndJSON(t *testing.T) {
	for _, tc := range []struct {
		raw, format string
		count       int
	}{
		{"[General]\nfoo=bar\n[Proxy]\nWest = ss, demo.invalid, 8388, encrypt-method=aes-128-gcm, password=pass\n[Rule]\nFINAL,DIRECT", "Surge", 1},
		{"shadowsocks=demo.invalid:443, method=aes-128-gcm, password=pass, tag=East\ntrojan=demo.invalid:443, password=pass, tls-host=host.invalid, tag=West", "Quantumult X", 2},
		{"# mix\nvless://secret@host.invalid\nss://bad\ntrojan://pass@demo.invalid:443#DIRECT\ntrojan://pass@demo.invalid:443#DIRECT\nhy2://pass@host.invalid:443", "跳过 2 项", 3},
		{`["trojan://pass@host.invalid:443","socks5://127.0.0.1:1080"]`, "JSON", 2},
		{`{"servers":[{"server":"host.invalid","server_port":443,"method":"aes-128-gcm","password":"abc","remarks":"demo"}]}`, "SIP008", 1},
		{`{"outbounds":[{"type":"selector"},{"type":"direct"},{"type":"vless","tag":"node","server":"demo.invalid","server_port":443,"uuid":"12345678-1234-4123-8123-123456789abc","tls":{"enabled":true,"server_name":"sni.invalid"},"transport":{"type":"ws","path":"/ws"}}]}`, "sing-box", 1},
	} {
		b, report, err := normalizeSubscription([]byte(tc.raw))
		var doc struct{ Proxies []object }
		if err != nil || !strings.Contains(report, tc.format) || yaml.Unmarshal(b, &doc) != nil || len(doc.Proxies) != tc.count {
			t.Fatalf("%s: %s %v", tc.format, report, err)
		}
		seen := map[string]bool{"": true, "DIRECT": true}
		for _, p := range doc.Proxies {
			n := str(p["name"])
			if seen[n] {
				t.Fatal("name collision")
			}
			seen[n] = true
		}
		cached, _, err := normalizeSubscription(b)
		if err != nil || !bytes.Equal(cached, b) {
			t.Fatal("non-idempotent cache")
		}
	}
}

func TestBadSubscriptions(t *testing.T) {
	for _, bad := range []string{"<html>\ntrojan://secret@demo.invalid:443\n</html>", "vless://secret@demo.invalid", "ss://invalid", "https://demo.invalid:443/expired?token=secret", "expired", "", `{"error":"secret"}`, `{"outbounds":[{"type":"direct"}]}`, "trojan://secret@demo.invalid:99999", strings.Repeat("bad\n", 10001)} {
		raw, report, err := normalizeSubscription([]byte(bad))
		if err == nil || strings.Contains(err.Error()+report, "secret") || raw != nil {
			t.Errorf("invalid subscription accepted or leaked: %v", err)
		}
	}
}

func TestSubscriptionWrapper(t *testing.T) {
	const link = "https://example.invalid/sub?a=1&token=abc%2B"
	for _, prefix := range []string{"sub://", "shadowrocket://add/"} {
		if subscriptionURL(prefix+base64.RawURLEncoding.EncodeToString([]byte(link))+"#home") != link {
			t.Error("lost encoded URL")
		}
	}
	for _, prefix := range []string{"clash://install-config", "clashmeta://install-config", "sing-box://import-remote-profile"} {
		if subscriptionURL(prefix+"?url="+url.QueryEscape(link)) != link {
			t.Error("lost URL query")
		}
		s := settings{Port: 7890, Type: "remote", URL: subscriptionURL(prefix + "?url=file:///etc/passwd")}
		if s.validate() == nil {
			t.Error("accepted non-HTTP subscription")
		}
	}
}
