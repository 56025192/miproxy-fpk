//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCapabilityGate(t *testing.T) {
	const ok = "CapBnd:\t0000000000001000\nNoNewPrivs:\t0"
	if !canGrant(ok) {
		t.Fatal("allowed capability not recognized")
	}
	for _, status := range []string{"", "CapBnd: 1000", "CapBnd: 1000\nNoNewPrivs: 1", "CapBnd: 2000\nNoNewPrivs: 0", "CapBnd: malformed\nNoNewPrivs: 0"} {
		if canGrant(status) {
			t.Fatal("failed to reject restricted or unknown process state")
		}
	}
}

func TestPinnedChildren(t *testing.T) {
	dir := t.TempDir()
	root, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ordinary := filepath.Join(dir, "settings")
	if err = os.WriteFile(ordinary, []byte("example"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := child(root, "settings", false)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = os.Symlink(ordinary, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(dir, filepath.Join(dir, "run")); err != nil {
		t.Fatal(err)
	}
	if err = os.Link(ordinary, filepath.Join(dir, "hard")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../settings", "link", "hard", "settings", "run"} {
		if f, err := child(root, name, name == "run"); err == nil {
			f.Close()
			t.Errorf("accepted %s", name)
		}
	}
}

func TestRejectModifiedCore(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "mihomo")
	if err := os.WriteFile(name, []byte("not the packaged core"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = installCore(f, dir, os.Getgid()); err == nil {
		t.Fatal("accepted unverified core")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatal("left temporary files behind")
	}
}

func TestOnlyKnownFilesMigrated(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("unprivileged fixture only")
	}
	dir := t.TempDir()
	root, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, name := range []string{"settings.json", "unrelated"} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
		if err = os.Chmod(filepath.Join(dir, name), 0640); err != nil {
			t.Fatal(err)
		}
	}
	handover(root, os.Getuid(), os.Getgid(), "settings.json absent.json")
	for name, mode := range map[string]os.FileMode{"settings.json": 0600, "unrelated": 0640} {
		f, err := os.Stat(filepath.Join(dir, name))
		if err != nil || f.Mode().Perm() != mode {
			t.Fatalf("unexpected mode for %s", name)
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != "keep" {
			t.Fatalf("content changed for %s", name)
		}
	}
}

func TestDeviceACL(t *testing.T) {
	for mode, group := range map[uint32]string{0600: "---", 0640: "r--", 0660: "rw-"} {
		before, after := deviceACL(1005, mode)
		if before != "user::rw-\ngroup::"+group+"\nother::---" ||
			after != "user::rw-\nuser:1005:rw-\ngroup::"+group+"\nmask::rw-\nother::---" {
			t.Errorf("unexpected TUN grant for %o", mode)
		}
	}
	for _, mode := range []uint32{0, 0400, 0644, 0666, 0777} {
		if before, after := deviceACL(1005, mode); before != "" || after != "" {
			t.Errorf("unnecessary change to %o", mode)
		}
	}
}
