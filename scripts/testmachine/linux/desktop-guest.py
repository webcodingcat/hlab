#!/usr/bin/env python3
"""Runs in the guest of a desktop run VM (python3 standard library only); tray.sh feeds it over SSH.

  desktop-guest.py before             debian-13: the names facts before the cloud starts, into ~/names.before
  desktop-guest.py server <system>    server web1 (cpx11, fsn1) through hlab's API with the token in ~/tok, waits until
                                      it runs; on debian-13 also the zone lab.test with the A record web
  desktop-guest.py names              debian-13: ~/names.txt, the facts of "before" plus the ones while the cloud runs

The token is read from ~/tok (mode 0600) and never printed.
"""
import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.request

API = "http://api.hetzner.internal/v1"
HOME = os.path.expanduser("~")


def run(*cmd):
    p = subprocess.run(cmd, capture_output=True, text=True)
    return p.stdout.strip()


def call(method, path, body=None):
    with open(os.path.join(HOME, "tok")) as f:
        token = f.read().strip()
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(API + path, data=data, method=method,
                                 headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"})
    end = time.time() + 90
    while True:
        try:
            with urllib.request.urlopen(req, timeout=60) as r:
                return json.load(r)
        except urllib.error.HTTPError as e:
            sys.exit("%s %s: %d %s" % (method, path, e.code, e.read().decode()[:300]))
        except urllib.error.URLError as e:
            if time.time() > end:
                sys.exit("%s %s: %s" % (method, path, e.reason))
            time.sleep(3)


def units():
    out = []
    for unit in ("NetworkManager", "systemd-resolved"):
        out.append("%s: %s" % (unit, run("systemctl", "is-active", unit) or "unknown"))
    return out


def resolv_first():
    with open("/etc/resolv.conf") as f:
        return f.readline().rstrip("\n")


def before():
    lines = ["## units"] + units() + ["## resolv.conf before the cloud start", resolv_first()]
    with open(os.path.join(HOME, "names.before"), "w") as f:
        f.write("\n".join(lines) + "\n")


def server(system):
    image = "debian-13" if system == "debian-13" else "ubuntu-24.04"
    created = call("POST", "/servers", {"name": "web1", "server_type": "cpx11", "image": image, "location": "fsn1"})
    sid = created["server"]["id"]
    end = time.time() + 300
    while True:
        s = call("GET", "/servers/%s" % sid)["server"]
        if s.get("status") == "running":
            break
        if time.time() > end:
            sys.exit("server web1 is %s after 300 s" % s.get("status"))
        time.sleep(3)
    ip = s["public_net"]["ipv4"]["ip"]
    if system == "debian-13":
        call("POST", "/zones", {"name": "lab.test", "mode": "primary"})
        call("POST", "/zones/lab.test/rrsets", {"name": "web", "type": "A", "ttl": 60, "records": [{"value": ip}]})
    with open(os.path.join(HOME, "server.txt"), "w") as f:
        f.write("server web1 %s\n" % ip)


def names():
    with open(os.path.join(HOME, "names.before")) as f:
        lines = f.read().rstrip("\n").split("\n")
    with open(os.path.join(HOME, "server.txt")) as f:
        ip = f.read().split()[-1]
    lines += ["## resolv.conf while the cloud runs", resolv_first(), "## hosts"]
    end = time.time() + 90
    while True:
        got = [run("getent", "hosts", n) for n in ("api.hetzner.internal", "web.lab.test", "debian.org")]
        if (ip in got[1] and got[0] and got[2]) or time.time() > end:
            break
        time.sleep(3)
    lines += [g for g in got if g] + ["## server", "server web1 %s" % ip]
    with open(os.path.join(HOME, "names.txt"), "w") as f:
        f.write("\n".join(lines) + "\n")


if __name__ == "__main__":
    cmd = sys.argv[1] if len(sys.argv) > 1 else ""
    if cmd == "before":
        before()
    elif cmd == "server" and len(sys.argv) == 3:
        server(sys.argv[2])
    elif cmd == "names":
        names()
    else:
        sys.exit("usage: desktop-guest.py before | server <system> | names")
