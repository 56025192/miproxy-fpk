"""Run the packaged Linux core and real lifecycle scripts with disposable fnOS paths."""
import http.client
import json
import os
from pathlib import Path
import platform
import shutil
import socket
import subprocess
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

root = Path(__file__).resolve().parents[1]
arch = {"aarch64": "arm64", "x86_64": "x86_64"}[platform.machine()]
fixture = b"""proxies:
  - {name: nodeA, type: http, server: 127.0.0.1, port: 12345}
"""


class Subscription(BaseHTTPRequestHandler):
    body = fixture

    def do_GET(self):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(self.body)

    def log_message(self, *args):
        pass


def run(stage):
    app, var, etc = stage / "app", stage / "data", stage / "etc"
    for d in (app, var, etc):
        real = stage / ("real-" + d.name)
        real.mkdir()
        d.symlink_to(real)
    (app / "server").mkdir()
    env = dict(PATH=os.environ["PATH"], TRIM_APPDEST=str(app), TRIM_PKGVAR=str(var),
               TRIM_PKGETC=str(etc), TRIM_TEMP_LOGFILE=str(stage / "error"))
    shutil.copy(root / "app/server" / arch / "mihomo", app / "server/mihomo")
    (app / "server/mihomo").chmod(0o755)
    for folder in ("ui", "data"):
        (app / folder).symlink_to(root / "app" / folder)
    subprocess.run(["go", "build", "-o", app / "server/manager", "./manager"], cwd=root, check=True)

    def cmd(script, *args, code=0, **fields):
        p = subprocess.run([root / "cmd" / script, *args], env={**env, **fields}, timeout=90)
        assert p.returncode == code, (script, args, p.returncode, code)

    def request(path, admin="true", code=200, **headers):
        client = http.client.HTTPConnection("localhost", timeout=5)
        client.sock = socket.socket(socket.AF_UNIX)
        client.sock.settimeout(5)
        client.sock.connect(str(app / "app.sock"))
        client.request("GET", "/app/miproxy/" + path,
                       headers={"X-Trim-Userid": "1000", "X-Trim-Isadmin": admin, **headers})
        r = client.getresponse()
        assert r.status == code, (path, r.status, code)
        data = r.read() if code != 101 else b""
        client.close()
        return data

    config = var / "config.yaml"
    settings = etc / "settings.json"
    cache = var / "proxy_providers/subscription.yaml"
    server = ThreadingHTTPServer(("127.0.0.1", 0), Subscription)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = f"http://127.0.0.1:{server.server_port}/?token=private123"
    try:
        cmd("install_init")
        cmd("install_callback", wizard_proxy_user="test", wizard_proxy_pass='abc:#"9')
        assert "external-controller:" not in config.read_text()
        assert config.stat().st_mode & 0o777 == 0o600
        cmd("main", "status", code=3)
        with socket.socket() as busy:
            busy.bind(("127.0.0.1", 7890))
            busy.listen()
            cmd("main", "start", code=1)
        cmd("main", "start")
        cmd("main", "start")
        cmd("main", "status")
        request("", "false", 403)
        request("api/version", code=403, Origin="https://other.invalid")
        assert b"MiProxy" in request("")
        assert b"zashboard" in request("zashboard/")
        assert b"MetaCubeXD" in request("metacubexd/")
        assert b"/app/miproxy/api" in request("metacubexd/config.js")
        assert json.loads(request("api/version"))["meta"]
        request("api/traffic", code=101, Connection="Upgrade", Upgrade="websocket",
                **{"Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ=="})
        print("PASS install, start/status, gateway, admin checks, WebSocket")
        cmd("config_callback", wizard_sub_type="remote", wizard_sub_url=url, wizard_refresh_interval="6")
        assert "nodeA" in json.loads(request("api/proxies"))["proxies"]
        Subscription.body = fixture.replace(b"nodeA", b"nodeB")
        cmd("refresh_sub")
        assert "nodeB" in json.loads(request("api/proxies"))["proxies"]
        snapshot = [p.read_bytes() for p in (settings, cache, config)]
        for bad in [b"html", b"proxies: [", fixture + b"rules: [BADRULE]\n"]:
            Subscription.body = bad
            cmd("refresh_sub", code=1)
            assert snapshot == [p.read_bytes() for p in (settings, cache, config)]
        # Simulate failure *after* the candidate passed mihomo -t.
        Subscription.body = fixture
        sock = var / "run/core.sock"
        detached = var / "run/detached.sock"
        sock.rename(detached)
        try:
            cmd("refresh_sub", code=1)
            assert snapshot == [p.read_bytes() for p in (settings, cache, config)]
        finally:
            detached.rename(sock)
        assert b"nodeB" in request("api/proxies")
        Subscription.body = b"invalid"
        assert "private123" not in (var / "manager.log").read_text()
        print("PASS live subscription update and invalid input preservation")
        cmd("upgrade_init")
        cmd("main", "status", code=3)
        cmd("upgrade_callback")
        cmd("main", "status")
        assert b"nodeB" in request("api/proxies")
        cmd("uninstall_init", wizard_data_action="keep")
        assert not (app / "app.sock").exists()
        assert not (var / "run/core.sock").exists()
        cmd("uninstall_callback")
        cmd("install_callback", wizard_sub_type="none")
        assert snapshot == [p.read_bytes() for p in (settings, cache, config)]
        cmd("main", "start")
        cmd("main", "restart")
        local = stage / "local.yaml"
        local.write_bytes(fixture)
        cmd("config_callback", wizard_sub_type="local", wizard_sub_path=str(local))
        assert b"nodeA" in request("api/proxies")
        cmd("config_callback", wizard_sub_type="none")
        assert not cache.exists() and b"nodeA" not in request("api/proxies")
        sentinel = var / "user.file"
        sentinel.write_text("untouched")
        cmd("uninstall_init", wizard_data_action="delete")
        assert sentinel.exists() and local.exists() and not settings.exists() and not config.exists()
        print("PASS upgrade, keep/reinstall, local file, disabled subscription and purge")
        (etc / "settings.conf").write_text("wizard_http_port=7890; wizard_api_port=9090; wizard_tun_enable=false\n"
            "wizard_sub_type=remote; wizard_refresh_interval=6\nwizard_sub_url=" + url + "\n")
        cache.write_bytes(fixture)
        config.write_text("bad: yaml: v2.7")
        cmd("upgrade_callback")
        assert json.loads(settings.read_text())["Hours"] == 6 and b"nodeA" in config.read_bytes()
        assert (var / "config.yaml.bak").read_text() == "bad: yaml: v2.7"
        print("PASS v2.7 settings migration using cached nodes while remote is unavailable")
    except Exception:
        for log in var.glob("*.log"):
            print(log.name, log.read_text()[-1500:])
        raise
    finally:
        cmd("main", "stop")
        server.shutdown()
        server.server_close()


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="miproxy-") as temp:
        run(Path(temp))
