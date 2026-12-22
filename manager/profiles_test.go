package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProfileImportAndSwitch(t *testing.T) {
	s := settings{Port: 7891, Tun: true, Mode: "global", User: "client", Password: "secret",
		Type: "remote", URL: "https://user:private@example.invalid/sub?token=do-not-log", Hours: 6}
	s.syncProfile()
	first := s.Profiles[0]
	s.syncProfile()
	if len(s.Profiles) != 1 || s.ActiveID != first.ID || s.checkProfiles() != nil {
		t.Fatal("reopening legacy settings duplicated the source")
	}
	s.Path, s.Type, s.URL, s.Hours = "/mnt/private/links.yaml", "local", "", 0
	s.syncProfile()
	if len(s.Profiles) != 2 || s.ActiveID == first.ID {
		t.Fatal("wizard replacement dropped an existing source")
	}
	s.selectProfile(profile{Type: "none"})
	s.syncProfile()
	if s.ActiveID != "" || len(s.Profiles) != 2 {
		t.Fatal("pause removed stored subscriptions")
	}
	s.selectProfile(first)
	if !s.Tun || s.Mode != "global" || s.Port != 7891 || s.User != "client" || s.Password != "secret" || s.Hours != 6 || s.URL != first.URL {
		t.Fatal("switch mixed global and source-specific settings")
	}
	out, err := json.Marshal(s.publicProfiles())
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private", "do-not-log", "links.yaml", "secret", "user:"} {
		if strings.Contains(string(out), private) {
			t.Fatal("private profile data in public list")
		}
	}
}

func TestProfileKeys(t *testing.T) {
	p := profile{ID: strings.Repeat("A", 26), Name: "one", Type: "snapshot"}
	for _, s := range []settings{
		{Profiles: []profile{{ID: "../config", Name: "not local", Type: "snapshot"}}},
		{Profiles: []profile{p, p}},
		{Profiles: []profile{p}, ActiveID: strings.Repeat("B", 26)},
	} {
		if s.checkProfiles() == nil {
			t.Fatal("invalid profile references accepted")
		}
	}
}
