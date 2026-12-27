package main

import (
	"bytes"
	"context"
	"testing"
)

func TestLocalDeny(t *testing.T) {
	t.Setenv("OD_LOCAL_LAB", "")
	for _, k := range []string{"shell", "https://example.invalid", "deploy", "../helm", "terraform", "opentofu", "compose --help", "systemd;id"} {
		if _, err := collect(context.Background(), k); err == nil {
			t.Fatal(k)
		}
	}
	var l limited
	if _, e := l.Write(bytes.Repeat([]byte{1}, 1<<20)); e != nil {
		t.Fatal(e)
	}
	if _, e := l.Write([]byte("x")); e == nil {
		t.Fatal("unbounded output")
	}
}
