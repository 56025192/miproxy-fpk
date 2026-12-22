package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path"

	"strings"
	"time"
)

const prefix = "/app/miproxy"

func (a app) coreSocket() string { return a.data + "/run/core.sock" }
func (a app) transport() *http.Transport {
	return &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", a.coreSocket())
	}, DisableKeepAlives: true, ResponseHeaderTimeout: 60 * time.Second}
}

func (a app) core(method, route string, body io.Reader) error {
	client := http.Client{Transport: a.transport(), Timeout: 45 * time.Second}
	req, err := http.NewRequest(method, "http://localhost"+route, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return errors.New("mihomo 拒绝请求")
	}
	return nil
}

func (a app) handler() http.Handler {
	token := rand.Text()
	console := a.console(token)
	proxy := &httputil.ReverseProxy{
		Transport: a.transport(),
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(&url.URL{Scheme: "http", Host: "localhost"})
			for k := range pr.Out.Header {
				if strings.HasPrefix(strings.ToLower(k), "x-trim-") {
					pr.Out.Header.Del(k)
				}
			}
			for _, k := range []string{"Cookie", "Authorization", "Referer", "Origin", "X-MiProxy"} {
				pr.Out.Header.Del(k)
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			resp.Header.Del("Access-Control-Allow-Origin")
			return nil
		},
	}
	api := http.StripPrefix(prefix+"/api", proxy)
	files := http.StripPrefix(prefix, http.FileServerFS(os.DirFS(a.dest+"/ui")))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if r.Header.Get("X-Trim-Isadmin") != "true" || r.Header.Get("X-Trim-Userid") == "" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "请使用飞牛管理员账号访问", 403)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			// fnOS or an upstream proxy may replace Host. Fetch Metadata is
			// browser supplied and preserved on same-origin fetches and WebSockets.
			// On plain LAN HTTP, Fetch Metadata may be absent. Verify the
			// console token before allowing requests through a rewritten Host.
			trustedConsole := r.Header.Get("X-MiProxy") == token && r.Header.Get("Sec-Fetch-Site") == ""
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || (!trustedConsole && !strings.EqualFold(u.Host, r.Host) && r.Header.Get("Sec-Fetch-Site") != "same-origin") {
				http.Error(w, "origin denied", 403)
				return
			}
		}
		p := r.URL.Path
		if p == prefix {
			http.Redirect(w, r, prefix+"/", http.StatusTemporaryRedirect)
			return
		}
		if !strings.HasPrefix(p, prefix+"/") || path.Clean(p) != strings.TrimSuffix(p, "/") {
			http.NotFound(w, r)
			return
		}
		if p == prefix+"/events" && r.Method == "GET" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			json.NewEncoder(w).Encode(a.events())
			return
		}
		if p == prefix+"/manage" {
			console(w, r)
			return
		}
		if strings.HasPrefix(p, prefix+"/api/") || p == prefix+"/api" {
			route := strings.TrimPrefix(p, prefix+"/api")
			// Lifecycle operations and config file selection belong to fnOS.
			if strings.HasPrefix(route, "/debug") || strings.HasPrefix(route, "/upgrade") || strings.HasPrefix(route, "/restart") ||
				(strings.HasPrefix(route, "/configs") && r.Method == http.MethodPut) {
				http.Error(w, "请通过飞牛应用中心操作", 403)
				return
			}
			// Advanced dashboards can change mode, but listener, auth and
			// TUN changes must pass through the managed settings form.
			if strings.HasPrefix(route, "/configs") && r.Method == http.MethodPatch {
				var patch struct {
					Mode string `json:"mode"`
				}
				dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
				dec.DisallowUnknownFields()
				if strings.TrimSuffix(route, "/") != "/configs" || dec.Decode(&patch) != nil || patch.Mode == "" || dec.Decode(new(any)) != io.EOF {
					http.Error(w, "请通过 MiProxy 设置修改网络参数", 403)
					return
				}
				if err := a.lock(func() error { return a.change(action{Action: "mode", Mode: strings.ToLower(patch.Mode)}) }); err != nil {
					http.Error(w, err.Error(), 400)
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if route == "" {
				r.URL.Path += "/"
			}
			api.ServeHTTP(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "method not allowed", 405)
			return
		}
		if p == prefix+"/metacubexd/config.js" {
			w.Header().Set("Content-Type", "application/javascript")
			io.WriteString(w, "window.__METACUBEXD_CONFIG__={defaultBackendURL:location.origin+'/app/miproxy/api',githubToken:''}")
			return
		}
		if p == prefix+"/" {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; object-src 'none'")
		}
		files.ServeHTTP(w, r)
	})
}

func (a app) listen() (net.Listener, error) {
	name := a.dest + "/app.sock"
	if fi, err := os.Lstat(name); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("app.sock 已被非套接字文件占用")
		}
		if err = os.Remove(name); err != nil {
			return nil, err
		}
	}
	ln, err := net.Listen("unix", name)
	if err != nil {
		return nil, err
	}
	// Only the local gateway should be able to supply trusted X-Trim headers.
	err = os.Chmod(name, 0600)
	if err == nil {
		// Grant access to the gateway on this socket only. Never join a
		// system-wide service group or accept arbitrary local identity headers.
		if _, e := user.Lookup("www-data"); e == nil {
			if e = exec.Command("setfacl", "-m", "u:www-data:rw", name).Run(); e != nil {
				log.Print("网关套接字无法设置 www-data ACL，仅允许属主或特权网关访问")
			}
		}
	}
	if err != nil {
		ln.Close()
		return nil, err
	}
	return ln, nil
}
