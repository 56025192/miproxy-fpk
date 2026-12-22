"""Run the packaged Linux core and real lifecycle scripts with disposable fnOS paths."""
import base64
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
import time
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

    def request(path, admin="true", code=200, payload=None, method=None, **headers):
        client = http.client.HTTPConnection("localhost", timeout=5)
        client.sock = socket.socket(socket.AF_UNIX)
        client.sock.settimeout(5)
        client.sock.connect(str(app / "app.sock"))
        client.request(method or ("POST" if payload else "GET"), "/app/miproxy/" + path, body=json.dumps(payload) if payload else None,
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
            cmd("main", "start")
            health = json.loads(request("manage"))
            assert not health["online"] and "7890" in health["problem"]
            cmd("main", "stop")
        cmd("main", "start")
        cmd("main", "start")
        cmd("main", "status")
        request("", "false", 403)
        request("events", "false", 403)
        request("events", code=403, **{"Sec-Fetch-Site": "cross-site"})
        request("api/version", code=403, Origin="https://other.invalid")
        assert b"MiProxy" in request("") and b"api/proxies" in request("console.js")
        health = json.loads(request("manage"))
        assert health["online"] and "Password" not in health
        assert not any(k.startswith("tun") for k in health)
        for pidfile in ["manager.pid", "core.pid"]:
            pid = (var / "run" / pidfile).read_text().split()[0]
            status = Path("/proc", pid, "status").read_text().splitlines()
            assert int(next(l for l in status if l.startswith("Uid:")).split()[2]) == os.geteuid() != 0
            assert not int(next(l for l in status if l.startswith("CapEff:")).split()[1], 16) & (1 << 12)
        csrf = {"X-MiProxy": health["token"]}
        request("manage", payload={"action":"mode","mode":"global"}, code=403)
        request("manage", payload={"action": "mode", "mode": "global"},
                Origin="http://nas.test:5666", Host="localhost", **csrf)
        request("manage", payload={"action": "mode", "mode": "direct"}, code=403,
                Origin="http://other.test", **{"Sec-Fetch-Site": "cross-site", **csrf})
        request("api/configs", payload={"tun": {"enable": True}}, method="PATCH", code=403)
        assert json.loads(request("manage"))["mode"] == "global"
        request("api/configs", payload={"mode": "rule"}, method="PATCH", code=204,
                Origin="http://nas.test:5666", Host="localhost", **csrf)
        assert json.loads(request("manage"))["mode"] == "rule"
        request("manage", payload={"action":"settings","port":7890,"tun":True}, code=400, **csrf)
        request("manage", payload={"action": "tun", "tun": True}, code=400, **csrf)
        request("manage", payload={"action":"tun"}, code=400, **csrf)
        assert not json.loads(request("api/configs"))["tun"]["enable"]
        assert b"zashboard" in request("zashboard/")
        assert b"MetaCubeXD" in request("metacubexd/")
        assert b"/app/miproxy/api" in request("metacubexd/config.js")
        assert json.loads(request("api/version"))["meta"]
        assert json.loads(request("api/rules"))["rules"]
        delays = json.loads(request(f"api/group/PROXY/delay?url=http%3A%2F%2F127.0.0.1%3A{server.server_port}%2F&timeout=2000"))
        assert "DIRECT" in delays
        request("api/traffic", code=101, Connection="Upgrade", Upgrade="websocket",
                **{"Origin":"https://nas.example:5667","Host":"localhost","Sec-Fetch-Site":"same-origin","Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ=="})
        print("PASS install, start/status, gateway, admin checks, WebSocket")
        request("manage", payload={"action":"source","source":"remote","url":url,"hours":6}, **csrf)
        assert b"private123" not in request("manage")
        assert b"private123" not in request("events") and b"abc:#" not in request("events")
        assert "nodeA" in json.loads(request("api/proxies"))["proxies"]
        Subscription.body = fixture.replace(b"nodeA", b"nodeB")
        request("manage", payload={"action":"refresh"}, **csrf)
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
        def manage():
            return json.loads(request("manage"))

        def profile(action, code=200, **fields):
            request("manage", payload=dict(action="profile-" + action, **fields), code=code, **csrf)

        original = manage()["activeID"]
        assert original and manage()["profiles"][0]["id"] == original
        # A remote source may change its response format between refreshes.
        shared = b"trojan://node-secret@demo.invalid:443?sni=demo.invalid#nodeT"
        plain = b"socks5://user:node-secret@127.0.0.1:1080#nodeS"
        Subscription.body = base64.urlsafe_b64encode(shared + b"\n" + plain + b"\nunsupported://skip")
        profile("add", source="remote", name="通用", url=url+"&base64", hours=1)
        converted = manage()["profiles"][-1]
        assert "2 个节点" in converted["conversion"] and "跳过 1 项" in converted["conversion"]
        assert manage()["activeID"] == original
        cached = var / "sources" / (converted["id"] + ".yaml")
        assert b"proxies:" in cached.read_bytes() and b"trojan://" not in cached.read_bytes()
        Subscription.body = b"<html>Expired</html>"
        profile("switch", id=converted["id"])
        proxies = json.loads(request("api/proxies"))["proxies"]
        assert "nodeT" in proxies and "nodeS" in proxies and "nodeT" in proxies["PROXY"]["all"]
        before = [f.read_bytes() for f in (cache, cached, settings, config)]
        profile("refresh", 400, id=converted["id"])
        assert before == [f.read_bytes() for f in (cache, cached, settings, config)]
        Subscription.body = plain
        cmd("refresh_sub")
        assert b"nodeS" in request("api/proxies") and b"nodeT" not in request("api/proxies")
        assert "1 个节点" in manage()["profiles"][-1]["conversion"]
        assert b"node-secret" not in request("manage") + request("events")
        assert "本地转换完成" in request("events").decode()
        profile("add", source="remote", name="节点", url=shared.decode(), activate=True, hours=12)
        single = manage()["activeID"]
        assert manage()["source"] == "snapshot" and manage()["hours"] == 0
        assert b"nodeT" in request("api/proxies")
        profile("edit", id=single, name="节点", content=json.dumps({"outbounds":[
            {"type":"shadowsocks", "tag":"nodeSS", "server":"demo.invalid", "server_port":443,
             "method":"aes-128-gcm", "password":"node-secret"}]}))
        assert b"nodeSS" in request("api/proxies")
        profile("switch", id=original)
        profile("delete", id=single)
        profile("delete", id=converted["id"])
        Subscription.body = fixture
        print("PASS local conversion, cached switch, failed refresh preservation, timer, URI and sing-box")
        profile("edit", id=original, name="家用", hours=6)
        profile("add", source="remote", name="备用", url=url+"&second=private456", hours=1)
        backup = manage()["profiles"][1]["id"]
        assert manage()["activeID"] == original and b"nodeB" in request("api/proxies")
        profile("add", 400, source="snapshot", name="备用", content=fixture.decode())
        profile("add", 400, source="snapshot", name="坏配置", content="proxies: [")
        profile("switch", 400, id="../../settings.json")
        profile("delete", 400, id=original)
        assert len(manage()["profiles"]) == 2
        # Refresh a non-active source without changing the running core.
        profile("refresh", id=backup)
        assert cache.read_bytes() == fixture.replace(b"nodeA", b"nodeB")
        assert b"nodeB" in request("api/proxies")
        Subscription.body = b"not a subscription"
        profile("refresh", 400, id=backup)
        profile("edit", 400, id=backup, name="改名失败", url=url+"&invalid", hours=12)
        assert manage()["profiles"][1]["name"] == "备用"
        profile("switch", id=backup)
        assert manage()["hours"] == 1 and b"nodeA" in request("api/proxies")
        assert manage()["auth"] and manage()["port"] == 7890
        profile("add", name="离线", source="snapshot", activate=True,
                content=fixture.decode().replace("nodeA", "nodeC"))
        upload = manage()["activeID"]
        assert b"nodeC" in request("api/proxies") and manage()["hours"] == 0
        profile("edit", id=upload, name="本地")
        profile("edit", 400, id=upload, name="本地", content="invalid")
        assert b"nodeC" in request("api/proxies")
        profile("pause", id=upload)
        assert manage()["source"] == "none" and len(manage()["profiles"]) == 3
        profile("switch", id=upload)
        assert b"nodeC" in request("api/proxies")
        cmd("main", "restart")
        csrf = {"X-MiProxy": manage()["token"]}
        assert manage()["activeID"] == upload and b"nodeC" in request("api/proxies")
        assert b"private456" not in request("manage") + request("events")
        assert b"nodeC" not in request("manage")
        # Simulate a reload error, then validate the disk and running state.
        prior = [p.read_bytes() for p in (settings, cache, config)]
        sock.rename(detached)
        try:
            profile("switch", 400, id=original)
        finally:
            detached.rename(sock)
        assert prior == [p.read_bytes() for p in (settings, cache, config)]
        assert manage()["activeID"] == upload and b"nodeC" in request("api/proxies")
        profile("switch", id=original)
        assert manage()["hours"] == 6 and b"nodeB" in request("api/proxies")
        profile("delete", id=backup)
        assert not (var / "sources" / (backup + ".yaml")).exists()
        assert all(p.stat().st_mode & 0o777 == 0o600 for p in (var / "sources").glob("*.yaml"))
        profile("switch", 400, id=backup)
        snapshot = [p.read_bytes() for p in (settings, cache, config)]
        print("PASS multiple subscriptions, cached switching, invalid updates, rollback, privacy and restart")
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
        assert len(manage()["profiles"]) == 2 and manage()["activeID"] == original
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
        assert not (var / "run/events.json").exists() and not (var / "run/events.lock").exists()
        assert not list((var / "sources").glob("*.yaml"))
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
        cmd("main", "stop")
        saved = json.loads(settings.read_text())
        saved["Tun"] = True
        settings.write_text(json.dumps(saved))
        cmd("upgrade_callback", wizard_tun_enable="true")
        health = json.loads(request("manage"))
        assert health["online"] and "Tun" not in json.loads(settings.read_text())
        assert not json.loads(request("api/configs"))["tun"]["enable"]
        assert b"nodeA" in request("api/proxies")
        print("PASS legacy options ignored, ordinary proxy available")
        cmd("main", "stop")
        settings.write_text("{")
        cmd("upgrade_callback")
        health = json.loads(request("manage"))
        assert health["repair"] and not health["online"]
        csrf = {"X-MiProxy": health["token"]}
        reset = dict(action="recover", port=7890, allowReset=True)
        request("manage", payload=reset, code=400, **csrf)
        request("manage", payload=dict(reset, user="tester", password="test-pass"), **csrf)
        for _ in range(50):
            health = json.loads(request("manage"))
            if health["online"]:
                break
            time.sleep(0.1)
        assert health["online"] and health["auth"] and not health["repair"]
        print("PASS repair through gateway with explicit new credentials")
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
