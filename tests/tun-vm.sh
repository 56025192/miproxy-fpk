#!/usr/bin/env bash
# Debian x86_64, trusted FPKs only. All lifecycle hooks execute inside QEMU.
set -euo pipefail
[[ $# == 2 && $(uname -m) == x86_64 ]] || exit 1
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
fs=$work/root
mkdir -p "$fs"/{usr/bin,etc,dev,proc,sys,run,tmp,var/apps/miproxy,root,vol1,lib/modules,lib64,old/target,new/target}
touch "$fs/miproxy-vm-test"
install -m755 "$(dirname "$0")/tun-guest.sh" "$fs/init"
for pkg in old new; do
    tar -xzf "$1" -C "$fs/$pkg" cmd app.tgz
    tar -xzf "$fs/$pkg/app.tgz" -C "$fs/$pkg/target" server data
    mv "$fs/$pkg/app.tgz" "$work/$pkg.tgz"
    shift
done
tools=${TOOLS_ROOT:-}
kernel=( "$tools"/boot/vmlinuz-*-cloud-amd64 )
release=${kernel[0]##*/vmlinuz-}
cp -r "$tools/usr/lib/modules/$release" "$fs/lib/modules/"
cp "$tools"/usr/bin/{busybox,kmod} "$fs/usr/bin/"
ln -s kmod "$fs/usr/bin/modprobe"
ln -s usr/bin "$fs/bin"
ln -s usr/bin "$fs/sbin"
ln -s bin "$fs/usr/sbin"
ln -s busybox "$fs/usr/bin/sh"
bins=(/usr/bin/{bash,id,setpriv,ip,setfacl,getfacl,curl} /usr/sbin/{setcap,getcap})
cp -L "${bins[@]}" "$fs/usr/bin/"
ldd "${bins[@]}" "$tools/usr/bin/kmod" | awk '{for(i=1;i<=NF;i++)if ($i ~ /^\// && $i !~ /:$/)print $i}' | sort -u |
    while read -r lib; do cp -L --parents "$lib" "$fs/"; done
printf 'root:x:0:0:root:/root:/bin/sh\nmiproxy:x:1005:1005::/tmp:/bin/sh\nwww-data:x:33:33::/tmp:/bin/sh\n' > "$fs/etc/passwd"
printf 'root:x:0:\nmiproxy:x:1005:\nwww-data:x:33:\n' > "$fs/etc/group"
echo '127.0.0.1 localhost' > "$fs/etc/hosts"
chmod -R a+rX "$fs"
(cd "$fs"; find . -print0 | "$tools/usr/bin/cpio" --null -o -H newc --owner=0:0 --quiet) > "$work/initrd"
timeout 300 "$tools/usr/bin/qemu-system-x86_64" -L "$tools/usr/share/seabios" -machine accel=tcg -cpu max \
    -smp 2 -m 2100 -nic none -nodefaults -display none -serial stdio -no-reboot \
    -kernel "${kernel[0]}" -initrd "$work/initrd" -append 'console=ttyS0 loglevel=3 panic=-1' | tee "$work/output"
grep -q '^MI_VM_OK' "$work/output"
