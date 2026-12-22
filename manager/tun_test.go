package main

import (
	"strings"
	"testing"
)

func TestEffectiveIdentity(t *testing.T) {
	uid, admin := effectiveIdentity("Uid:\t0 1012 1012 1012\nCapEff:\t0000000000001000\n")
	if uid != 1012 || !admin {
		t.Fatal("effective capability missing")
	}
	for _, s := range []string{"", "Uid: 0 0 0 0\nCapBnd: 0000000000001000", "CapEff: 0000000000002000", "CapEff: unknown"} {
		if _, admin := effectiveIdentity(s); admin {
			t.Fatal("reported network admin without an effective capability")
		}
	}
}

func TestTunEvidence(t *testing.T) {
	status := tunStatus{CoreUID: 1001, Admin: true, Device: true, ConfigKnown: true}
	if status.issue() != "" || status.active() {
		t.Fatal("permission alone is not an active interface")
	}
	status.Enabled = true
	if status.active() {
		t.Fatal("enabled with no link")
	}
	status.Link = true
	if stage, _, _ := status.observation(); stage != "up" {
		t.Fatal("missed active idle interface")
	}
	status.Tx = 128
	if stage, _, _ := status.observation(); stage != "up" {
		t.Fatal("unreadable counters counted as traffic")
	}
	status.Counters = true
	if stage, _, msg := status.observation(); stage != "traffic" || !strings.Contains(msg, "128 B") {
		t.Fatal("missing observed traffic")
	}
	status.ConfigKnown = false
	if stage, _, _ := status.observation(); stage != "down" {
		t.Fatal("stale link reported as active")
	}
}
