package source

import (
	"net/http"
	"testing"
)

func TestYCVersionGate(t *testing.T) {
	d := YCDriver{spec: offlineClusterSpec(t, "managed"), transport: fixRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.String() != "https://mks.api.cloud.yandex.net/managed-kubernetes/v1/versions" {
			t.Fatal("unexpected version query")
		}
		return ycReply(200, `{"availableVersions":[{"releaseChannel":"RAPID","versions":["1.35"]},{"releaseChannel":"REGULAR","versions":["1.34"]}]}`)
	})}
	if err := d.CheckVersion(t.Context()); err != nil {
		t.Fatal(err)
	}
	d.spec.Version = "1.35"
	if d.CheckVersion(t.Context()) == nil {
		t.Fatal("accepted version offered only in another channel")
	}
}
