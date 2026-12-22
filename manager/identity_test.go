package main

import "testing"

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
