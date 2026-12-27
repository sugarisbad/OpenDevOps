package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalCollector(t *testing.T) {
	raw := memory("MemTotal: 1024 kB\nMemAvailable: 512 kB\nPrivate: canary")
	if strings.Contains(raw, "canary") || raw == "" {
		t.Fatal("unexpected fields")
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.String() != "/console/api" || r.Method != "POST" || r.Header.Get("Cookie") != "" || !strings.Contains(string(b), "MemTotal") {
			t.Error("wrong request")
		}
		io.WriteString(w, "{}")
	}))
	defer srv.Close()
	if !send(srv.Client(), srv.URL, "memory", raw, strings.Repeat("a", 64)) {
		t.Fatal("send")
	}
}
