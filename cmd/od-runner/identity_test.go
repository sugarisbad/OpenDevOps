package main

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPinnedUID(t *testing.T) {
	var requests atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RequestURI() != "/apis/apps/v1/namespaces/shop/deployments/web" {
			t.Error("wrong operation")
			http.Error(w, "", 403)
			return
		}
		fmt.Fprintf(w, `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"web","namespace":"shop","uid":"uid-%d","resourceVersion":"1","generation":1},"spec":{"replicas":1},"status":{"observedGeneration":1}}`, requests.Add(1))
	}))
	defer s.Close()
	cert := s.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	crt := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]})
	data, _ := json.Marshal(map[string]any{"current-context": "lab", "contexts": []any{map[string]any{"name": "lab", "context": map[string]string{"cluster": "k", "user": "u"}}}, "clusters": []any{map[string]any{"name": "k", "cluster": map[string]any{"server": s.URL, "certificate-authority-data": crt}}}, "users": []any{map[string]any{"name": "u", "user": map[string]any{"client-certificate-data": crt, "client-key-data": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})}}}})
	ctx := context.Background()
	c := agentwire.Client{}
	for _, args := range [][]string{{"other", s.URL, "web=shop/web"}, {"lab", s.URL, "web=shop/.."}, {"lab", s.URL + "/foo", "web=shop/web"}} {
		if setupWatch(ctx, &c, args, strings.NewReader(string(data))) == nil {
			t.Fatal("scope")
		}
	}
	if requests.Load() != 0 || setupWatch(ctx, &c, []string{"lab", s.URL, "web=shop/web"}, strings.NewReader(string(data))) != nil {
		t.Fatal("pin")
	}
	if c.Probe(ctx, c.Targets[0]) != "identity-changed" {
		t.Fatal("accepted replacement")
	}
}
