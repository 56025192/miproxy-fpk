package main

// Import node records only. Never translate routing, inbounds or service
// settings from another client into the NAS configuration.
func (l *nodeList) fromJSON(doc any) error {
	items, _ := doc.([]any)
	l.format = "JSON"
	if m, ok := doc.(object); ok {
		switch {
		case m["outbounds"] != nil:
			items, _ = m["outbounds"].([]any)
			l.format = "sing-box"
		case m["servers"] != nil:
			items, _ = m["servers"].([]any)
			l.format = "SIP008"
		case m["server"] != nil:
			items = []any{m}
		}
	}
	for _, item := range items {
		var p object
		switch v := item.(type) {
		case string:
			p = parseNode(v)
		case object:
			switch {
			case l.format == "sing-box":
				switch str(v["type"]) {
				case "selector", "urltest", "direct", "block", "dns":
					continue
				}
				p = singBoxNode(v)
			case v["method"] != nil && v["server_port"] != nil && str(v["plugin"]) == "":
				p = object{"name": v["remarks"], "server": v["server"], "port": v["server_port"], "cipher": v["method"], "password": v["password"], "type": "ss", "udp": true}
			case v["server_port"] != nil:
				p = singBoxNode(v)
			case l.format == "JSON":
				p = v
			}
		}
		if err := l.add(p); err != nil {
			return err
		}
	}
	return nil
}

func singBoxNode(v object) object {
	if str(v["detour"]) != "" || str(v["plugin"]) != "" {
		return nil
	}
	kind := str(v["type"])
	p := object{"name": v["tag"], "type": kind, "server": v["server"], "port": v["server_port"]}
	switch kind {
	case "shadowsocks":
		p["type"], p["cipher"], p["password"], p["udp"] = "ss", v["method"], v["password"], true
	case "vmess":
		p["cipher"] = "auto"
		if str(v["security"]) != "" {
			p["cipher"] = v["security"]
		}
		if v["alter_id"] != nil {
			p["alterId"] = v["alter_id"]
		}
		p["uuid"], p["udp"] = v["uuid"], true
	case "vless":
		p["uuid"], p["udp"] = v["uuid"], true
		if v["flow"] != nil {
			p["flow"] = v["flow"]
		}
	case "trojan", "anytls", "hysteria2", "tuic":
		p["password"] = v["password"]
		if kind == "tuic" {
			p["uuid"] = v["uuid"]
			if v["congestion_control"] != nil {
				p["congestion-controller"] = v["congestion_control"]
			}
		}
		if obfs, ok := v["obfs"].(object); ok {
			p["obfs"], p["obfs-password"] = obfs["type"], obfs["password"]
		}
	case "http", "socks":
		if kind == "socks" {
			if v["version"] != nil && v["version"] != "5" {
				return nil
			}
			p["type"] = "socks5"
		}
		p["username"], p["password"] = str(v["username"]), str(v["password"])
	default:
		return nil
	}
	if tls, ok := v["tls"].(object); ok && tls["enabled"] == true {
		// Do not drop custom trust or client certificates during translation.
		for _, key := range []string{"certificate", "certificate_path", "certificate_public_key_sha256", "client_certificate", "client_certificate_path", "ech"} {
			if tls[key] != nil {
				return nil
			}
		}
		p["tls"], p["skip-cert-verify"] = true, tls["insecure"] == true
		key := "sni"
		if kind == "vless" || kind == "vmess" || kind == "http" {
			key = "servername"
		}
		p[key] = str(tls["server_name"])
		if tls["alpn"] != nil {
			p["alpn"] = tls["alpn"]
		}
		if u, ok := tls["utls"].(object); ok && u["enabled"] == true {
			p["client-fingerprint"] = u["fingerprint"]
		}
		if r, ok := tls["reality"].(object); ok && r["enabled"] == true {
			p["reality-opts"] = object{"public-key": r["public_key"], "short-id": str(r["short_id"])}
		}
	}
	if tr, ok := v["transport"].(object); ok {
		switch str(tr["type"]) {
		case "ws":
			p["network"] = "ws"
			opts := object{"path": str(tr["path"])}
			if tr["headers"] != nil {
				opts["headers"] = tr["headers"]
			}
			if tr["max_early_data"] != nil {
				opts["max-early-data"] = tr["max_early_data"]
			}
			if tr["early_data_header_name"] != nil {
				opts["early-data-header-name"] = tr["early_data_header_name"]
			}
			p["ws-opts"] = opts
		case "grpc":
			p["network"], p["grpc-opts"] = "grpc", object{"grpc-service-name": str(tr["service_name"])}
		default:
			return nil
		}
	}
	return p
}

// Bound nesting before expanding compact JSON into indented YAML.
func boundedDepth(value any, remaining int) bool {
	if remaining == 0 {
		return false
	}
	switch v := value.(type) {
	case object:
		for _, x := range v {
			if !boundedDepth(x, remaining-1) {
				return false
			}
		}
	case []any:
		for _, x := range v {
			if !boundedDepth(x, remaining-1) {
				return false
			}
		}
	}
	return true
}
