package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func eventApp(t *testing.T) app {
	t.Helper()
	a := app{data: t.TempDir()}
	if err := os.Mkdir(a.runFile(""), 0700); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestEventHistory(t *testing.T) {
	a := eventApp(t)
	if v := a.events(); v == nil || len(v) != 0 {
		t.Fatalf("expected empty list, got %#v", v)
	}
	path := a.runFile("events.json")
	seed := make([]eventEntry, eventLimit)
	for i := range seed {
		seed[i].Message = fmt.Sprint(i)
	}
	data, err := json.Marshal(seed)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	before := time.Now().Unix()
	if err := a.lock(func() error {
		a.event("info", "TUN", "虚拟网卡已启用")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	entries := a.events()
	if len(entries) != eventLimit || entries[1] != seed[0] || entries[eventLimit-1] != seed[eventLimit-2] {
		t.Fatalf("unexpected history order or size: %d", len(entries))
	}
	first := entries[0]
	if first.Time < before || first.Time > time.Now().Unix() || first.Level != "info" || first.Category != "TUN" || first.Message != "虚拟网卡已启用" {
		t.Fatalf("unexpected event: %+v", first)
	}
	for _, file := range []string{path, a.runFile("events.lock")} {
		if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0600 {
			t.Fatalf("incorrect mode for %s: %v, %v", file, fi, err)
		}
	}
}

func TestEventConcurrentWriters(t *testing.T) {
	a := eventApp(t)
	if err := os.WriteFile(a.runFile("events.json"), []byte("["), 0600); err != nil {
		t.Fatal(err)
	}
	const writers = 24
	var wg sync.WaitGroup
	for i := range writers {
		wg.Go(func() { a.event("info", "测试", fmt.Sprint(i)) })
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, entry := range a.events() {
		seen[entry.Message] = true
	}
	if len(seen) != writers {
		t.Fatalf("lost events, got %d of %d", len(seen), writers)
	}
}

func TestEventRefusesSymlinks(t *testing.T) {
	for _, name := range []string{"events.json", "events.lock", "run"} {
		t.Run(name, func(t *testing.T) {
			a := eventApp(t)
			outside := t.TempDir()
			target := filepath.Join(outside, "events.json")
			const content = `[{"message":"private"}]`
			if err := os.WriteFile(target, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			link, dest := a.runFile(name), target
			if name == "run" {
				link, dest = filepath.Join(a.data, "run"), outside
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(dest, link); err != nil {
				t.Fatal(err)
			}
			a.event("info", "测试", "测试")
			if len(a.events()) != 0 {
				t.Fatal("unexpected journal access")
			}
			if data, err := os.ReadFile(target); err != nil || string(data) != content {
				t.Fatalf("external file changed: %v", err)
			}
		})
	}
}
