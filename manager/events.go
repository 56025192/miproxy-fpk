package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const eventLimit = 150

type eventEntry struct {
	Time     int64  `json:"time"`
	Level    string `json:"level"`
	Category string `json:"category"`
	Message  string `json:"message"`
}

// Pin run for the whole operation, including atomicWrite's temporary file and
// rename. The fnOS var directory itself may legitimately be a symlink.
func (a app) eventDir() (*os.File, string, error) {
	dir, err := os.OpenFile(filepath.Dir(a.runFile("events.json")), os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, "", err
	}
	return dir, fmt.Sprintf("/proc/self/fd/%d/", dir.Fd()), nil
}

func readEvents(path string) ([]eventEntry, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if os.IsNotExist(err) {
		return []eventEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return nil, err
	}
	// A damaged journal should not prevent recording subsequent events.
	var entries []eventEntry
	if json.Unmarshal(data, &entries) != nil || entries == nil {
		return []eventEntry{}, nil
	}
	return entries[:min(len(entries), eventLimit)], nil
}

// Readers see a complete snapshot from either side of the atomic rename.
func (a app) events() []eventEntry {
	dir, base, err := a.eventDir()
	if err != nil {
		return []eventEntry{}
	}
	defer dir.Close()
	entries, err := readEvents(base + "events.json")
	if err != nil {
		return []eventEntry{}
	}
	return entries
}

// Only pass short, application-defined messages. Never pass raw core output,
// credentials, subscription URLs or arbitrary error text to the web journal.
func (a app) event(level, category, message string) {
	dir, base, err := a.eventDir()
	if err != nil {
		return
	}
	defer dir.Close()
	// CLI and server writers may already hold update.lock.
	lock, err := os.OpenFile(base+"events.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return
	}
	defer lock.Close()
	fi, err := lock.Stat()
	if err != nil || !fi.Mode().IsRegular() || syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) != nil {
		return
	}
	path := base + "events.json"
	prev, err := readEvents(path)
	if err != nil {
		return
	}
	entries := []eventEntry{{Time: time.Now().Unix(), Level: level, Category: category, Message: message}}
	entries = append(entries, prev[:min(len(prev), eventLimit-1)]...)
	data, err := json.Marshal(entries)
	if err == nil {
		_ = atomicWrite(path, data)
	}
}
