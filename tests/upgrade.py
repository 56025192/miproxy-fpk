"""Test in-place upgrades of trusted native FPKs on an isolated Linux test host."""
import argparse
import ctypes
import http.client
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tarfile
import tempfile
import threading


def unpack(package, directory):
    with tarfile.open(package) as archive:
        archive.extractall(directory, filter="data")
    with tarfile.open(directory / "app.tgz") as archive:
        archive.extractall(directory / "target", filter="data")


def reap(file):
    pid = int(file.read_text().split()[0])
    threading.Thread(target=os.waitpid, args=(pid, 0), daemon=True).start()


def test(old, new, version, case):
    with tempfile.TemporaryDirectory(prefix="mi-") as temp:
        stage = Path(temp)
        var, etc, target = stage / "var", stage / "etc", stage / "target"
        var.mkdir()
        etc.mkdir()
        target.symlink_to(old / "target")
        env = dict(PATH=os.environ["PATH"], TRIM_APPNAME="miproxy", TRIM_APPDEST=str(target),
                   TRIM_PKGVAR=str(var), TRIM_PKGETC=str(etc), TRIM_OLD_APPVER=version,
                   TRIM_TEMP_LOGFILE=str(stage / "error"))

        def cmd(package, script, *args, **fields):
            subprocess.run([package / "cmd" / script, *args], cwd=stage, env={**env, **fields},
                           timeout=100, check=True)

        def request(path, payload=None, token=""):
            client = http.client.HTTPConnection("localhost")
            client.sock = socket.socket(socket.AF_UNIX)
            client.sock.settimeout(5)
            client.sock.connect(str(target / "app.sock"))
            client.request("POST" if payload else "GET", "/app/miproxy/" + path,
                           body=json.dumps(payload) if payload else None,
                           headers={"X-Trim-Userid": "1000", "X-Trim-Isadmin": "true",
                                    "Content-Type": "application/json", "X-MiProxy": token})
            response = client.getresponse()
            assert response.status == 200
            data = json.loads(response.read())
            client.close()
            return data

        source = stage / "nodes.yaml"
        source.write_text("""proxies:
  - {name: home-node, type: http, server: 127.0.0.1, port: 12345}
proxy-groups:
  - {name: PROXY, type: select, proxies: [home-node, DIRECT]}
rules:
  - MATCH,PROXY
dns:
  enable: true
  listen: 127.0.0.1:20597
  nameserver: [223.5.5.5]
""")
        password = secrets.token_hex(12)
        legacy = version == "2.7.0"
        config = var / "config.yaml"
        for port in (7890, 9090, 20597):
            with socket.socket() as sock:
                assert sock.connect_ex(("127.0.0.1", port)) != 0, f"port {port} busy"
        try:
            cmd(old, "install_callback", wizard_sub_type="local", wizard_sub_path=str(source),
                wizard_proxy_user="tester", wizard_proxy_pass=password, wizard_secret=secrets.token_hex(12))
            if not legacy:
                cmd(old, "main", "start")
            cmd(old, "main", "status")
            reap(var / ("app.pid" if legacy else "run/manager.pid"))
            if version == "3.1.0":
                token = request("manage")["token"]
                request("manage", {"action": "profile-add", "source": "snapshot", "name": "backup",
                                   "content": source.read_text().replace("home-node", "spare-node")}, token)
                profiles = request("manage")["profiles"]
                assert len(profiles) == 2
                source.unlink()
            previous = config.read_bytes()
            snapshot = var / "before-2.9/config.yaml"
            snapshot.parent.mkdir(exist_ok=True)
            snapshot.write_bytes(b"previous snapshot")
            if case == "broken-cache":
                (var / "proxy_providers/subscription.yaml").write_bytes(b"broken")
                source.unlink()
            if case == "empty-settings":
                (etc / "settings.conf").write_bytes(b"")
            if case == "broken-cache" and (new / "cmd/local-prepare").exists():
                # A non-root daemon cannot own or signal a previous root daemon.
                refused = subprocess.run([new / "cmd/upgrade_init"], cwd=stage, env=env, timeout=5)
                assert refused.returncode != 0
                cmd(old, "main", "stop")
            cmd(new if case == "broken-cache" else old, "upgrade_init")
            target.unlink()
            target.symlink_to(new / "target")
            cmd(new, "upgrade_callback")
            cmd(new, "main", "status")
            reap(var / "run/manager.pid")
            state = request("manage")
            assert state["online"] and state["auth"] and not state["repair"], state["problem"]
            assert state["port"] == 7890 and not state["tun"]
            if legacy:
                assert state["dns"] == "127.0.0.1:20597"
            assert state["source"] == ("snapshot" if case == "empty-settings" else "local")
            assert state["profiles"][0]["id"] == state["activeID"]
            if version == "3.1.0":
                assert [p["id"] for p in state["profiles"]] == [p["id"] for p in profiles]
                assert b"spare-node" in (var / "sources" / (profiles[1]["id"] + ".yaml")).read_bytes()
            else:
                assert len(state["profiles"]) == 1
            assert (var / "sources" / (state["activeID"] + ".yaml")).read_bytes() == (var / "proxy_providers/subscription.yaml").read_bytes()
            assert "home-node" in request("api/proxies")["proxies"]
            assert "tester:" + password in config.read_text()
            assert snapshot.read_bytes() == b"previous snapshot"
            assert (var / "before-3.1.1/config.yaml").read_bytes() == previous
            with socket.socket() as sock:
                assert sock.connect_ex(("127.0.0.1", 9090)) != 0
            print("PASS", version, case, "upgrade, auto-start, gateway, nodes, authentication and backup")
        finally:
            if target.resolve() == new / "target":
                cmd(new, "main", "stop")
            elif not legacy:
                cmd(old, "main", "stop")
            if (var / "app.pid").exists():
                cmd(old, "main", "stop")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("current")
    parser.add_argument("v27", nargs="?")
    parser.add_argument("--from-29", type=Path)
    parser.add_argument("--from-301", type=Path)
    parser.add_argument("--from-310", type=Path)
    parser.add_argument("v28", nargs="?")
    parser.add_argument("v29", nargs="?")
    args = parser.parse_args()
    # Reap orphaned old cores so v2.7's kill -0 check sees their exit.
    assert ctypes.CDLL(None).prctl(36, 1, 0, 0, 0) == 0
    with tempfile.TemporaryDirectory(prefix="pkg-") as temp:
        old, new = Path(temp) / "old", Path(temp) / "new"
        unpack(args.current, new)
        if args.from_310:
            unpack(args.from_310, old)
            test(old, new, "3.1.0", "normal")
            raise SystemExit
        if args.from_301:
            unpack(args.from_301, old)
            test(old, new, "3.0.1", "normal")
            raise SystemExit
        if args.from_29:
            unpack(args.from_29, old)
            test(old, new, "2.9.0", "normal")
            raise SystemExit
        if not args.v27:
            parser.error("provide v27 or --from-29")
        unpack(args.v27, old)
        for case in ("normal", "broken-cache", "empty-settings"):
            test(old, new, "2.7.0", case)
        if args.v28:
            mid = Path(temp) / "mid"
            unpack(args.v28, mid)
            test(mid, new, "2.8.0", "normal")

        if args.v29:
            prior = Path(temp) / "prior"
            unpack(args.v29, prior)
            test(prior, new, "2.9.0", "normal")
