package source

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const (
	driverOwner = "abcdef0123456789"
	driverUUID  = "c1700de3-b8cb-4d8a-9990-e4ebf052e9aa"
	driverToken = "t1.test-sensitive"
)

// Like the SSH fixture, use a native test executable on both Windows and Unix.
func init() {
	name := filepath.Base(os.Args[0])
	if (name != "yc" && name != "yc.exe") || len(os.Args) < 5 || os.Args[1] != "iam" || os.Args[4] != "driver-test" {
		return
	}
	fmt.Fprintln(os.Stderr, "sensitive diagnostics")
	if !slices.Equal(os.Args[1:], []string{"iam", "create-token", "--profile", "driver-test", "--folder-id", testFolder,
		"--format", "text", "--no-pager", "--no-browser", "--no-cli-auto-prompt", "--retry", "0"}) || os.Getenv("YC_TOKEN") != "" {
		os.Exit(1)
	}
	fmt.Println(driverToken)
	os.Exit(0)
}

func ycReply(status int, data string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data)),
		Header: http.Header{"Location": {"https://example.invalid"}}}, nil
}

func TestYCDriverPreflight(t *testing.T) {
	s := offlineClusterSpec(t, "k3s")
	s.Profile, s.Folder = "driver-test", testFolder
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("YC_TOKEN", "ambient")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	name := "yc"
	if runtime.GOOS == "windows" {
		name += ".exe"
		t.Setenv("PATHEXT", ".EXE")
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0700); err != nil {
		t.Fatal(err)
	}
	key := "ssh-ed25519 " + base64.StdEncoding.EncodeToString([]byte("\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20"+strings.Repeat("x", 32)))
	for _, invalid := range []string{"-----BEGIN PRIVATE KEY-----", "ssh-rsa AAAA", "ssh-ed25519 invalid", key + "\n" + key,
		"command=echo " + key, strings.Replace(key, "ssh-ed25519", "ssh-rsa", 1), key + strings.Repeat(" ", 16<<10)} {
		if err := os.WriteFile(s.PublicKey, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ycReadPublicKey(s.PublicKey); err == nil || strings.Contains(err.Error(), invalid) {
			t.Fatal("unsafe public key accepted or disclosed")
		}
	}
	if err := os.WriteFile(s.PublicKey, []byte(key+" comment\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var calls []string
	folder := `{"id":"` + testFolder + `","cloudId":"cloud-id","status":"ACTIVE"}`
	rt := fixRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.Header.Get("Authorization") != "Bearer "+driverToken || req.Header.Get("Idempotency-Key") != "" {
			t.Fatal("unexpected preflight request")
		}
		calls = append(calls, req.URL.String())
		if req.URL.String() == ycFolders+testFolder {
			return ycReply(200, folder)
		}
		return ycReply(200, `{"id":"image-id","folderId":"standard-images","family":"`+ycUbuntu+`","status":"READY"}`)
	})
	first, err := openYC(t.Context(), s, "", false, rt)
	if err != nil || first.ImageID() != "image-id" || first.publicKey != key || len(first.Evidence()) != 64 {
		t.Fatal("preflight failed:", err)
	}
	first.token = "rotated"
	pinned, err := openYC(t.Context(), s, first.ImageID(), false, rt)
	if err != nil || pinned.Evidence() != first.Evidence() {
		t.Fatal("token rotation changed evidence:", err)
	}
	pinned.publicKey += "a"
	if pinned.Evidence() == first.Evidence() {
		t.Fatal("SSH key changed without invalidating evidence")
	}
	if err := os.Remove(s.PublicKey); err != nil {
		t.Fatal(err)
	}
	deleting, err := openYC(t.Context(), s, "", true, rt)
	if err != nil || deleting.ImageID() != "" || !slices.Equal(calls, []string{ycFolders + testFolder,
		ycImages + ":latestByFamily?folderId=standard-images&family=" + ycUbuntu, ycFolders + testFolder, ycImages + "/image-id", ycFolders + testFolder}) {
		t.Fatalf("unexpected preflight calls %v: %v", calls, err)
	}
	if _, err := deleting.Create(t.Context(), s.Steps()[0], nil, driverOwner, driverUUID); err == nil {
		t.Fatal("delete-only driver allowed creation")
	}
	folder = `{"id":"other","cloudId":"cloud-id","status":"ACTIVE"}`
	if _, err := openYC(t.Context(), s, "", true, rt); err == nil {
		t.Fatal("accepted another folder")
	}
}

func TestYCDriverSubmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := YCDriver{spec: offlineClusterSpec(t, "managed"), token: driverToken}
		step := d.spec.Steps()[0]
		posts, polls := 0, 0
		d.transport = fixRoundTrip(func(req *http.Request) (*http.Response, error) {
			if _, ok := req.Context().Deadline(); !ok {
				t.Fatal("request without deadline")
			}
			if req.Method == "POST" && req.URL.String() == ycCollection("network") && req.Header.Get("Idempotency-Key") == driverUUID {
				posts++
				if posts == 1 {
					return nil, errors.New("sensitive transport error")
				}
				return ycReply(200, `{"id":"op1"}`)
			}
			if req.Method != "GET" || req.URL.String() != ycOperations+"op1" || req.Header.Get("Idempotency-Key") != "" {
				t.Fatal("unexpected poll or write")
			}
			polls++
			switch polls {
			case 1:
				return ycReply(403, "sensitive")
			case 2:
				return ycReply(200, `{"id":"op1","done":false}`)
			default:
				return ycReply(200, `{"id":"op1","done":true,"response":{"id":"network-id"}}`)
			}
		})
		for range 2 {
			if _, err := d.Create(t.Context(), step, nil, driverOwner, driverUUID); err == nil || errors.Is(err, ErrYCRejected) || strings.Contains(err.Error(), "sensitive") {
				t.Fatal("ambiguous create treated as rejected, successful or disclosed")
			}
		}
		r, err := d.Create(t.Context(), step, nil, driverOwner, driverUUID)
		if err != nil || r.ID != "network-id" || posts != 3 || polls != 3 {
			t.Fatalf("retry failed: %v (%d posts, %d polls)", err, posts, polls)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := d.Create(ctx, step, nil, driverOwner, driverUUID); !errors.Is(err, context.DeadlineExceeded) || polls != 3 {
			t.Fatal("operation polling ignored deadline")
		}
	})
}

func TestYCDriverRejectsUnsafeResponses(t *testing.T) {
	d := YCDriver{spec: offlineClusterSpec(t, "managed"), token: driverToken}
	step := d.spec.Steps()[0]
	for _, tc := range []struct {
		status   int
		body     string
		rejected bool
	}{
		{400, driverToken, true}, {401, driverToken, true}, {403, driverToken, true}, {422, driverToken, true},
		{409, driverToken, false}, {429, driverToken, false}, {500, driverToken, false}, {307, driverToken, false},
		{200, `{"id":"../other"}`, false}, {200, `{"id":"op","done":true,"response":{"id":"../other"}}`, false},
		{200, `{"id":"op","done":true,"error":{"code":3,"message":"sensitive"}}`, false},
		{200, `{"id":"op","done":true,"response":{"id":"x"}}` + strings.Repeat(" ", limit), false},
	} {
		calls := 0
		d.transport = fixRoundTrip(func(*http.Request) (*http.Response, error) {
			calls++
			return ycReply(tc.status, tc.body)
		})
		_, err := d.Create(t.Context(), step, nil, driverOwner, driverUUID)
		if err == nil || errors.Is(err, ErrYCRejected) != tc.rejected || calls != 1 || strings.Contains(err.Error(), "sensitive") {
			t.Fatalf("unsafe response handling for HTTP %d: %v", tc.status, err)
		}
	}
}

func TestYCDriverDeleteGuards(t *testing.T) {
	d := YCDriver{spec: offlineClusterSpec(t, "k3s"), imageID: "img", publicKey: "ssh-ed25519 key"}
	step := ClusterStep{Kind: "server", Key: "server-0", Zone: d.spec.Zone}
	resource := ClusterResource{ID: "vm-id", PrivateIP: "10.128.0.2", PublicIP: "192.0.2.33"}
	vm := `{"id":"vm-id","folderId":"` + d.spec.Folder + `","zoneId":"` + step.Zone + `","name":"` + d.spec.Name + `-server-0-` + driverOwner + `","labels":{"opendevops":"` + driverOwner + `"},"networkInterfaces":[{"primaryV4Address":{"address":"10.128.0.2","oneToOneNat":{"address":"192.0.2.33"}}}]}`
	live, status, deletes := vm, 200, 0
	d.transport = fixRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method == "POST" && req.URL.String() == ycCollection(step.Kind) {
			return ycReply(200, `{"id":"op","done":true,"response":{"id":"vm-id"}}`)
		}
		if req.URL.String() != ycCollection(step.Kind)+"/vm-id" {
			t.Fatal("unexpected lookup or deletion target")
		}
		if req.Method == "GET" {
			return ycReply(status, live)
		}
		if req.Method != "DELETE" || req.Header.Get("Idempotency-Key") != driverUUID {
			t.Fatal("unsafe deletion")
		}
		deletes++
		return ycReply(200, `{"id":"op","done":true,"response":{}}`)
	})
	have := ClusterResources{"subnet-0": {ID: "subnet-id"}, "firewall": {ID: "sg-id"}}
	got, err := d.Create(t.Context(), step, have, driverOwner, "c1700de3-b8cb-4d8a-9990-e4ebf052e9ab")
	if err != nil || got != resource {
		t.Fatalf("failed to record VM addresses: %v", err)
	}
	for _, change := range []string{driverOwner, "opendevops", d.spec.Name, step.Zone, d.spec.Folder, "vm-id", "192.0.2.33", "10.128.0.2"} {
		live = strings.Replace(vm, change, "other", 1)
		if d.Delete(t.Context(), step, resource, driverOwner, driverUUID) == nil || deletes != 0 {
			t.Fatal("deleted changed VM:", change)
		}
	}
	live = vm
	if err := d.Delete(t.Context(), step, resource, driverOwner, driverUUID); err != nil || deletes != 1 {
		t.Fatal("delete:", err)
	}
	status = 404
	if d.Check(t.Context(), step, resource, driverOwner) == nil || d.Delete(t.Context(), step, resource, driverOwner, driverUUID) != nil || deletes != 1 {
		t.Fatal("failed to distinguish check and teardown of missing resource")
	}
}

func TestYCDriverDeleteMissingParentOrOperation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := YCDriver{spec: offlineClusterSpec(t, "managed")}
		step := ClusterStep{Kind: "workers", Key: "workers"}
		group := ClusterResource{ID: "node-group-id"}
		parentStatus, deletes := 404, 0
		d.transport = fixRoundTrip(func(req *http.Request) (*http.Response, error) {
			switch req.Method + " " + req.URL.String() {
			case "GET " + ycCollection("workers") + "/node-group-id":
				return ycReply(200, `{"id":"node-group-id","clusterId":"parent-id","name":"`+d.spec.Name+`-workers-`+driverOwner+`","labels":{"opendevops":"`+driverOwner+`"}}`)
			case "GET " + ycCollection("cluster") + "/parent-id":
				return ycReply(parentStatus, `{"id":"parent-id","folderId":"`+d.spec.Folder+`","name":"`+d.spec.Name+`-cluster-`+driverOwner+`","labels":{"opendevops":"`+driverOwner+`"}}`)
			case "DELETE " + ycCollection("workers") + "/node-group-id":
				deletes++
				return ycReply(200, `{"id":"op1"}`)
			case "GET " + ycOperations + "op1":
				return ycReply(404, "")
			default:
				t.Fatal("unexpected node group request")
				return nil, nil
			}
		})
		if d.Delete(t.Context(), step, group, driverOwner, driverUUID) == nil || deletes != 0 {
			t.Fatal("ignored missing parent")
		}
		parentStatus = 200
		if d.Delete(t.Context(), step, group, driverOwner, driverUUID) == nil || deletes != 1 {
			t.Fatal("interpreted missing operation as missing node group")
		}
	})
}

func TestYCDriverFolderGrant(t *testing.T) {
	d := YCDriver{spec: offlineClusterSpec(t, "managed")}
	step := ClusterStep{Kind: "public-role", Key: "public-role"}
	sa := ClusterResource{ID: "owned-sa"}
	grant := `{"roleId":"vpc.publicAdmin","subject":{"type":"serviceAccount","id":"owned-sa"}}`
	current, owner, actions := grant, driverOwner, []string{}
	d.transport = fixRoundTrip(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case ycCollection("cluster-sa") + "/owned-sa":
			return ycReply(200, `{"id":"owned-sa","folderId":"`+d.spec.Folder+`","name":"`+d.spec.Name+`-cluster-sa-`+driverOwner+`","labels":{"opendevops":"`+owner+`"}}`)
		case ycFolders + d.spec.Folder + ":listAccessBindings?pageSize=1000":
			return ycReply(200, `{"accessBindings":[{"roleId":"editor","subject":{"type":"serviceAccount","id":"owned-sa"}}],"nextPageToken":"a&b"}`)
		case ycFolders + d.spec.Folder + ":listAccessBindings?pageSize=1000&pageToken=a%26b":
			return ycReply(200, `{"accessBindings":[`+current+`]}`)
		case ycFolders + d.spec.Folder + ":updateAccessBindings":
			var body struct{ AccessBindingDeltas []ycDelta }
			if req.Method != "POST" || req.Header.Get("Idempotency-Key") == "" || json.NewDecoder(req.Body).Decode(&body) != nil ||
				len(body.AccessBindingDeltas) != 1 || body.AccessBindingDeltas[0].AccessBinding != ycGrant("vpc.publicAdmin", sa.ID) {
				t.Fatal("unsafe folder mutation")
			}
			action := body.AccessBindingDeltas[0].Action
			actions = append(actions, action)
			return ycReply(200, `{"id":"op","done":true,"response":{"effectiveDeltas":[{"action":"`+action+`","accessBinding":`+grant+`}]}}`)
		default:
			t.Fatal("unexpected IAM endpoint")
			return nil, nil
		}
	})
	r, err := d.Create(t.Context(), step, ClusterResources{"cluster-sa": sa}, driverOwner, driverUUID)
	if err != nil || r != sa || d.Check(t.Context(), step, r, driverOwner) != nil {
		t.Fatal("could not record and verify grant:", err)
	}
	remove := func() error {
		return d.Delete(t.Context(), step, r, driverOwner, "c1700de3-b8cb-4d8a-9990-e4ebf052e9ab")
	}
	owner = "other"
	if remove() == nil {
		t.Fatal("removed role from changed service account")
	}
	owner = driverOwner
	current = strings.Replace(grant, `"roleId"`, `"celExpression":"false","roleId"`, 1)
	if remove() == nil {
		t.Fatal("removed conditional grant")
	}
	current = grant
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	current = strings.Replace(grant, sa.ID, "another-sa", 1)
	if remove() != nil || !slices.Equal(actions, []string{"ADD", "REMOVE"}) {
		t.Fatalf("unexpected access updates %v", actions)
	}
}
