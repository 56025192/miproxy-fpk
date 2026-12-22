//go:build linux

// Local FPK only. This short-lived lifecycle helper never runs a wizard,
// reads subscriptions or starts a service. fnOS owns the cmd directory.
package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

var coreSHA string // pinned by the build, before packaging

// Open one literal child of a pinned application directory. Never operate on
// a path after checking it, follow links, or walk arbitrary user content.
func child(parent *os.File, name string, dir bool) (*os.File, error) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return nil, os.ErrInvalid
	}
	flags := syscall.O_NOFOLLOW | syscall.O_NONBLOCK | syscall.O_CLOEXEC
	if dir {
		flags |= syscall.O_DIRECTORY
	}
	fd, err := syscall.Openat(int(parent.Fd()), name, flags, 0)
	runtime.KeepAlive(parent)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	f := os.NewFile(uintptr(fd), name)
	info, err := f.Stat()
	if err != nil || (!dir && (!info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Nlink != 1)) {
		f.Close()
		return nil, fmt.Errorf("拒绝迁移链接或特殊文件 %s", name)
	}
	return f, nil
}

// fnOS owns the top-level symlinks. Only accept the application-specific
// installed roots, not parent directories or paths from the settings.
func appDir(env, name string) *os.File {
	path, err := filepath.EvalSymlinks(os.Getenv(env))
	installed, e := filepath.EvalSymlinks("/var/apps/miproxy/" + name)
	if err != nil || e != nil || path != installed || !filepath.IsAbs(path) || path == "/" {
		log.Fatal("无效的飞牛应用路径 ", env)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		log.Fatal(err)
	}
	return f
}

func own(f *os.File, uid, gid int, mode os.FileMode, change bool) {
	if change {
		// A named ACL inherited from a storage volume can grant access
		// outside the owning group even when the mode reads 0750.
		if uid == 0 {
			err := syscall.Removexattr(fmt.Sprintf("/proc/self/fd/%d", f.Fd()), "system.posix_acl_access")
			if err != nil && err != syscall.ENODATA && err != syscall.ENOTSUP {
				log.Fatal(err)
			}
		}
		if err := f.Chown(uid, gid); err != nil {
			log.Fatal(err)
		}
		if err := f.Chmod(mode); err != nil {
			log.Fatal(err)
		}
	}
	info, err := f.Stat()
	if err != nil {
		log.Fatal(err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	if int(stat.Uid) != uid || int(stat.Gid) != gid || info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky|0777) != mode {
		log.Fatal("应用文件属主或权限异常，请通过飞牛重新安装 ", f.Name())
	}
}

func handover(root *os.File, uid, gid int, names string) {
	own(root, uid, gid, 0700, true)
	for _, name := range strings.Fields(names) {
		f, err := child(root, name, false)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			log.Fatal(err)
		}
		own(f, uid, gid, 0600, true)
		f.Close()
	}
}

func migrate(uid, gid int) {
	etc := appDir("TRIM_PKGETC", "etc")
	data := appDir("TRIM_PKGVAR", "var")
	const settings = "settings.json settings.json.bak settings.conf settings.conf.bak"
	const config = "config.yaml config.yaml.bak"
	const cache = "subscription.yaml subscription.yaml.bak"
	handover(etc, uid, gid, settings)
	handover(data, uid, gid, config+" geoip.dat geosite.dat Country.mmdb cache.db cache.db-shm cache.db-wal info.log manager.log refresh_sub refresh_sub.log refresh_sub.lock refresh_sub.pid app.pid install_callback.log config_callback.log upgrade_init.log upgrade_callback.log")
	for name, files := range map[string]string{
		"run":             "update.lock resume manager.pid core.pid candidate.yaml retry problem online repair tun-warning events.json events.lock",
		"proxy_providers": cache,
		"sources":         "",
		"before-3.1.0":    settings + " " + config + " " + cache,
		"before-3.1.1":    settings + " " + config + " " + cache,
		"before-3.0.1":    settings + " " + config + " " + cache,
		"before-2.9":      settings + " " + config + " " + cache,
		"target":          "mihomo",
	} {
		d, err := child(data, name, true)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			log.Fatal(err)
		}
		if name == "sources" {
			// Only direct children with the generated profile filename format.
			match := regexp.MustCompile("^[A-Z2-7]{26}[.]yaml$")
			names, err := d.Readdirnames(-1)
			if err != nil {
				log.Fatal(err)
			}
			var owned []string
			for _, filename := range names {
				if match.MatchString(filename) {
					owned = append(owned, filename)
				}
			}
			files = strings.Join(owned, " ")
		}
		handover(d, uid, gid, files)
		d.Close()
	}
}

func canGrant(status string) bool {
	var bound, allowed bool
	for _, line := range strings.Split(status, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		switch fields[0] {
		case "CapBnd:":
			n, err := strconv.ParseUint(fields[1], 16, 64)
			bound = err == nil && n&(1<<12) != 0
		case "NoNewPrivs:":
			allowed = fields[1] == "0"
		}
	}
	return bound && allowed
}

// Copy into a fresh root-owned inode in the locked server directory before
// granting a capability. No pre-existing writer can alter the verified bytes.
func installCore(src *os.File, server string, gid int) error {
	f, err := os.CreateTemp(server, ".core-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	hash := sha256.New()
	if _, err = io.Copy(io.MultiWriter(hash, f), src); err != nil {
		return err
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != coreSHA {
		return fmt.Errorf("mihomo 校验失败，请重新安装")
	}
	own(f, 0, gid, 0750, true)
	if err = f.Close(); err != nil {
		return err
	}
	status, _ := os.ReadFile("/proc/self/status")
	if !canGrant(string(status)) || exec.Command("setcap", "cap_net_admin=ep", f.Name()).Run() != nil {
		log.Print("无法单独授予 mihomo 网络管理权限，普通代理仍可用，请在管理页查看 TUN 状态")
	}
	return os.Rename(f.Name(), filepath.Join(server, "mihomo"))
}

// A root-only devtmpfs node still denies open(2) after execve granted
// CAP_NET_ADMIN. Leave normal devices and administrator-defined ACLs alone.
func deviceACL(uid int, mode uint32) (string, string) {
	group := map[uint32]string{0600: "---", 0640: "r--", 0660: "rw-"}[mode]
	if group == "" {
		return "", ""
	}
	before := "user::rw-\ngroup::" + group + "\nother::---"
	after := fmt.Sprintf("user::rw-\nuser:%d:rw-\ngroup::%s\nmask::rw-\nother::---", uid, group)
	return before, after
}

func deviceAccess(uid, gid int, enable bool) error {
	const device = "/dev/net/tun"
	const marker = "/run/miproxy-tun.acl"
	var stat syscall.Stat_t
	if err := syscall.Lstat(device, &stat); err != nil {
		return err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFCHR || stat.Rdev != 0x0ac8 || stat.Uid != 0 {
		return errors.New("TUN 设备身份异常")
	}
	mode := stat.Mode & 07777
	if enable && (mode&0006 == 0006 || (int(stat.Gid) == gid && mode&0060 == 0060)) {
		return nil
	}
	if !enable {
		raw, err := os.ReadFile(marker)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		var dev, ino uint64
		var owner int
		var group uint32
		if _, err := fmt.Sscan(string(raw), &dev, &ino, &owner, &group, &mode); err != nil ||
			dev != uint64(stat.Dev) || ino != stat.Ino || owner != uid || group != stat.Gid {
			return errors.New("TUN 设备或账号已变更，保留现有权限")
		}
	}
	before, after := deviceACL(uid, mode)
	if before == "" {
		return nil
	}
	out, err := exec.Command("getfacl", "-cn", device).Output()
	if err != nil {
		return err
	}
	acl := strings.TrimSpace(string(out))
	if !enable {
		if acl == after {
			if err := exec.Command("setfacl", "-b", device).Run(); err != nil {
				return err
			}
		} else if acl != before {
			return errors.New("TUN ACL 已由外部修改，跳过回收")
		}
		return os.Remove(marker)
	}
	if acl != before {
		return nil
	}
	// /run is root-owned and cleared at boot. Record ownership before
	// granting access. Never remove someone else's named ACL on shutdown.
	f, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, stat.Dev, stat.Ino, uid, stat.Gid, mode)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = exec.Command("setfacl", "-m", fmt.Sprintf("u:%d:rw", uid), device).Run()
	}
	if err != nil {
		os.Remove(marker)
	}
	return err
}

func checkStopped() {
	// A 2.9 supervisor has a different binary name and can survive a
	// target swap. Never chown live state or unlink its gateway socket.
	table, err := os.ReadFile("/proc/net/unix")
	if err != nil {
		log.Fatal(err)
	}
	for _, line := range strings.Split(string(table), "\n") {
		for _, socket := range []string{os.Getenv("TRIM_PKGVAR") + "/run/core.sock", os.Getenv("TRIM_APPDEST") + "/app.sock"} {
			if strings.HasSuffix(line, " "+socket) {
				log.Fatal("请先在应用中心停止旧版 MiProxy，再执行更新")
			}
		}
	}
}

func main() {
	log.SetFlags(0)
	uid, e := strconv.Atoi(os.Getenv("TRIM_UID"))
	gid, g := strconv.Atoi(os.Getenv("TRIM_GID"))
	if len(os.Args) != 2 || os.Geteuid() != 0 || e != nil || g != nil || uid <= 0 || gid <= 0 {
		log.Fatal("无效的应用身份")
	}
	change := os.Args[1] == "install" || os.Args[1] == "upgrade"
	target := appDir("TRIM_APPDEST", "target")
	if change {
		// Deny all package writes until server has been pinned and protected.
		checkStopped()
		own(target, 0, gid, 0755, true)
	} else {
		own(target, 0, gid, os.ModeSticky|0775, false)
	}
	server, err := child(target, "server", true)
	if err != nil {
		log.Fatal(err)
	}
	own(server, 0, gid, 0750, change)
	manager, err := child(server, "manager-bin", false)
	if err != nil {
		log.Fatal(err)
	}
	own(manager, 0, gid, 0750, change)
	core, err := child(server, "mihomo", false)
	if err != nil {
		log.Fatal(err)
	}
	if change {
		if err = installCore(core, filepath.Join(target.Name(), "server"), gid); err != nil {
			log.Fatal(err)
		}
		migrate(uid, gid)
		// A stale root-owned socket cannot be removed by the package user
		// once the sticky bit is in place. The previous service must be stopped.
		socket := filepath.Join(target.Name(), "app.sock")
		if fi, e := os.Lstat(socket); e == nil && fi.Mode()&os.ModeSocket != 0 {
			if err = os.Remove(socket); err != nil {
				log.Fatal(err)
			}
		}
		// The package can now create app.sock, but cannot rename or remove server.
		own(target, 0, gid, os.ModeSticky|0775, true)
	} else {
		own(core, 0, gid, 0750, false)
	}

	action := os.Args[1]
	enable := action == "start" || action == "restart" || (action == "upgrade" && os.Getenv("wizard_after_upgrade") != "stop")
	if enable || action == "stop" || action == "uninstall" || action == "upgrade" {
		if err := deviceAccess(uid, gid, enable); err != nil {
			log.Print("TUN 设备权限处理未完成，请检查设备和 ACL: ", err)
		}
	}
}
