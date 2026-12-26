package source

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuildTrust(t *testing.T) {
	dir := t.TempDir()
	save := func(name string, b []byte) string {
		path := filepath.Join(dir, name)
		if e := os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
		return path
	}
	public, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	trust := func(pub ed25519.PublicKey) string {
		der, e := x509.MarshalPKIXPublicKey(pub)
		if e != nil {
			t.Fatal(e)
		}
		return save("pub", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	}
	target := buildTarget{"github", "demo/app", "build", "90", strings.Repeat("b", 40), "issuer", "sha256:" + strings.Repeat("a", 64)}
	raw, _ := json.Marshal(target)
	policy := save("target", raw)
	sign := func(issued int64) string {
		b, _ := json.Marshal(buildStatement{target, issued})
		r, _ := json.Marshal(signedBuild{b, ed25519.Sign(priv, append([]byte(buildDomain), b...))})
		return save("record", r)
	}
	now := time.Now().Unix()
	other, _, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	if VerifyBuild(policy, trust(other), sign(now), dir, nil).State != "invalid_signature" {
		t.Fatal("wrong key")
	}
	key := trust(public)
	for _, ts := range []int64{now - 3601, now + 3600} {
		if VerifyBuild(policy, key, sign(ts), dir, nil).State != "expired" {
			t.Fatal("bad lifetime")
		}
	}
	record := sign(now)
	ch := make(chan string, 2)
	for range 2 {
		go func() { ch <- VerifyBuild(policy, key, record, dir, nil).State }()
	}
	counts := map[string]int{}
	counts[<-ch]++
	counts[<-ch]++
	if counts["ok"] != 1 || counts["replay"] != 1 {
		t.Fatal(counts)
	}
	if VerifyBuild(policy, key, sign(now-1), dir, nil).State != "replay" {
		t.Fatal("reissued run")
	}
}
