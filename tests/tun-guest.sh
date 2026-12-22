#!/bin/bash
# Only as /init inside the disposable, offline QEMU guest from tun-vm.sh.
[[ $$ == 1 && -f /miproxy-vm-test && -d /new/target ]] || exit 1
export PATH=/usr/sbin:/usr/bin:/sbin:/bin HOME=/root
busybox mount -t proc none /proc
busybox --install -s /bin
trap 'poweroff -f' EXIT
trap 'echo "Guest assertion failed on line $LINENO"' ERR
set -eu
mount -t devtmpfs none /dev
mount -t sysfs none /sys
mount -t tmpfs tmpfs /vol1
modprobe tun
modprobe nf_tables
ip link set lo up
ip link add eth0 type dummy
ip address add 192.0.2.2/24 dev eth0
ip link set eth0 up
ip route add default via 192.0.2.1
base=/var/apps/miproxy
cd "$base"
mkdir /vol1/{etc,var}
ln -s /vol1/var var
ln -s /vol1/etc etc
ln -s /old/target target
export TRIM_APPDEST=$base/target TRIM_PKGETC=$base/etc TRIM_PKGVAR=$base/var
export TRIM_UID=1005 TRIM_GID=1005 TRIM_APPNAME=miproxy TRIM_TEMP_LOGFILE=/tmp/error
test "$(stat -c %a /dev/net/tun)" = 600
wizard_proxy_user=sample wizard_proxy_pass=testonly wizard_tun_enable=true /old/cmd/install_callback
/old/cmd/main start
/old/cmd/main status
for i in $(seq 1 30); do
    if grep -q "Tun adapter listening" var/info.log; then break; fi
    sleep 1
done
grep "Tun adapter listening" var/info.log
if /new/cmd/local-prepare upgrade; then echo 'Accepted live root service'; exit 1; fi
test "$(stat -c %u etc/settings.json)" = 0
mkdir var/before-2.9
echo old > var/before-2.9/config.yaml
cp var/config.yaml /tmp/previous
/old/cmd/upgrade_init
export TRIM_OLD_APPVER=2.9.0
unlink target
cp -a /new/target /vol1/
ln -s /vol1/target target
/new/cmd/upgrade_callback
/new/cmd/main status
test "$(stat -c %u etc/settings.json)" = 1005
test "$(stat -c %u var/config.yaml)" = 1005
cmp /tmp/previous var/before-3.1.0/config.yaml
grep -qx old var/before-2.9/config.yaml
getfacl -cn /dev/net/tun | grep -qx 'user:1005:rw-'
getcap target/server/mihomo
for proc in manager core; do
    status=/proc/$(cut -d ' ' -f 1 "var/run/$proc.pid")/status
    grep -E 'Uid|CapEff' "$status"
    test "$(awk '/^Uid:/{print $3}' "$status")" = 1005
    caps=0000000000000000
    if [[ $proc == core ]]; then caps=0000000000001000; fi
    test "$(awk '/^CapEff:/{print $2}' "$status")" = "$caps"
done
api() {
    setpriv --reuid=33 --regid=33 --clear-groups curl -fsS --max-time 30 --unix-socket "$base/target/app.sock" \
        -H 'X-Trim-Userid: 1000' -H 'X-Trim-Isadmin: true' "http://localhost/app/miproxy/$1" "${@:2}"
}
api manage | grep -q '"tunActive":true'
api manage | grep -q '"auth":true'
echo 'PASS root migration, separate backup, gateway access and automatic TUN recovery'
token=$(api manage | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
# A live subscription switch must preserve TUN and proxy authentication.
for node in first second; do
    payload=$(printf '{"action":"profile-add","name":"%s","source":"snapshot","content":"proxies: [{name: %s, type: http, server: 127.0.0.1, port: 12345}]"}' "$node" "$node")
    api manage -H "X-MiProxy: $token" -d "$payload" | grep -q '"ok":true'
done
api api/proxies | grep -q '"first"'
new_id=$(api manage | sed -n 's/.*"id":"\([A-Z2-7]*\)","name":"second".*/\1/p')
test -n "$new_id"
api manage -H "X-MiProxy: $token" -d "{\"action\":\"profile-switch\",\"id\":\"$new_id\"}" | grep -q '"ok":true'
api api/proxies | grep -q '"second"'
api manage | grep -q '"tunActive":true'
api manage | grep -q '"auth":true'
echo 'PASS live subscription switch with TUN and authentication'
for v in false true; do
    api manage -H "X-MiProxy: $token" -d "{\"action\":\"tun\",\"tun\":$v}" | grep -q '"ok":true'
    api manage | grep -q "\"tunActive\":$v"
done
stats=/sys/class/net/miproxy/statistics
rx=$(cat "$stats/rx_bytes")
tx=$(cat "$stats/tx_bytes")
# Documentation-only destination. No real NIC or upstream is attached.
ping -c 1 -W 5 198.51.100.21
test "$(cat "$stats/rx_bytes")" -gt "$rx"
test "$(cat "$stats/tx_bytes")" -gt "$tx"
echo 'PASS toggles and TUN counter increments'
/new/cmd/main stop
test ! -e /run/miproxy-tun.acl
test "$(stat -c %a /dev/net/tun)" = 600
unset TRIM_UID TRIM_GID
/new/cmd/main start
api manage | grep -q '"tunActive":true'
wizard_data_action=delete /new/cmd/uninstall_init
test ! -e /run/miproxy-tun.acl
test ! -e var/before-3.1.0/config.yaml
test ! -e etc/settings.json
test "$(stat -c %a /dev/net/tun)" = 600
test ! -e "var/sources/$new_id.yaml"
echo 'PASS restart, uninstall and device ACL cleanup'
echo MI_VM_OK
