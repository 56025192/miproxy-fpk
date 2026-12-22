package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestSettingsMigration(t *testing.T) {
	s, err := legacy([]byte("wizard_http_port=8001; wizard_api_port=9090; wizard_tun_enable=false; wizard_api_port=9090; wizard_tun_enable=true\r\nwizard_sub_type=remote; wizard_refresh_interval=6\nwizard_sub_url=https://example.invalid/?token=a=b\nwizard_proxy_user=admin\nwizard_proxy_pass=a; wizard_tun_enable=false\n"))
	if err != nil || s.Port != 8001 || !s.Tun || s.Hours != 6 || s.Password != "a; wizard_tun_enable=false" || !strings.HasSuffix(s.URL, "a=b") {
		t.Fatal("migration failed", err)
	}
	t.Setenv("wizard_proxy_pass", "")
	t.Setenv("wizard_sub_type", "keep")
	t.Setenv("wizard_refresh_interval", "keep")
	before := s
	if err := s.wizard(); err != nil || !reflect.DeepEqual(s, before) {
		t.Fatal("empty fields overwrote saved values")
	}
}

func TestManagedFields(t *testing.T) {
	a := app{data: t.TempDir()}
	s := settings{Port: 7890, Tun: true, Type: "remote", URL: "https://example.invalid/sub", User: "test", Password: "a:#\""}
	raw := []byte("external-controller: 0.0.0.0:9090\ntun: {enable: false}\nlisteners: [other]\ndns: {listen: '0.0.0.0:53', nameserver: [1.1.1.1]}\nproxies:\n- {name: test, type: http, server: 127.0.0.1, port: 8888}\nproxy-groups:\n- {name: AUTO, type: select, proxies: [test]}\n")
	b, err := a.render(s, raw)
	if err != nil {
		t.Fatal(err)
	}
	var cfg object
	if err = yaml.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["external-controller"] != nil || cfg["external-controller-unix"] != a.coreSocket() || cfg["listeners"] != nil || cfg["dns"].(object)["listen"] != nil || cfg["tun"].(object)["enable"] != true || cfg["authentication"].([]any)[0] != "test:"+s.Password || cfg["rules"].([]any)[1] != "MATCH,AUTO" {
		t.Fatal("unexpected configuration")
	}
}

func TestGatewayAccess(t *testing.T) {
	a := app{dest: t.TempDir()}
	for _, tc := range []struct {
		path, method, admin string
		code                int
	}{
		{"/api/version", "GET", "", 403}, {"/api/traffic", "GET", "false", 403},
		{"/api/restart", "POST", "true", 403}, {"/api/configs", "PUT", "true", 403},
		{"/../config.yaml", "GET", "true", 404}, {"", "GET", "true", 307},
	} {
		r := httptest.NewRequest(tc.method, prefix+tc.path, nil)
		r.Header.Set("X-Trim-Userid", "1000")
		r.Header.Set("X-Trim-Isadmin", tc.admin)
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Errorf("%s: %d", tc.path, w.Code)
		}
	}
}

func TestUninstallRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	a := app{data: dir, etc: dir, dest: dir}
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(dir, "run")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("wizard_data_action", "delete")
	if err := a.run("uninstall"); err == nil {
		t.Fatal("followed symlink")
	}
}

func TestRejectMultipleDocuments(t *testing.T) {
	_, err := (app{}).render(settings{Type: "local"}, []byte("proxies: [example]\n---\nrules: []\n"))
	if err == nil {
		t.Fatal("multiple documents accepted")
	}
}
