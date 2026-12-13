package change

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type fakeCloud struct {
	calls               []string
	keys                map[string]string
	lost, reject, drift string
	evidence            string
}

func (d *fakeCloud) ImageID() string  { return "" }
func (d *fakeCloud) Evidence() string { return digest(d.evidence) }

func (d *fakeCloud) Create(_ context.Context, step source.ClusterStep, _ source.ClusterResources, owner, key string) (source.ClusterResource, error) {
	d.calls = append(d.calls, step.Key)
	if d.reject == step.Key {
		return source.ClusterResource{}, source.ErrYCRejected
	}
	if d.keys == nil {
		d.keys = map[string]string{}
	}
	if prev := d.keys[step.Key]; prev != "" && key != prev {
		return source.ClusterResource{}, errors.New("duplicate request with different operation key")
	}
	d.keys[step.Key] = key
	if step.Key == d.lost {
		d.lost = ""
		return source.ClusterResource{}, errors.New("lost response")
	}
	return source.ClusterResource{ID: owner + "-" + step.Key}, nil
}

func (d *fakeCloud) Check(_ context.Context, step source.ClusterStep, r source.ClusterResource, owner string) error {
	if d.drift == step.Key || r.ID != owner+"-"+step.Key {
		return errors.New("changed resource identity")
	}
	return nil
}

func (d *fakeCloud) Delete(ctx context.Context, step source.ClusterStep, r source.ClusterResource, owner, key string) error {
	if err := d.Check(ctx, step, r, owner); err != nil {
		return err
	}
	if key == d.keys[step.Key] {
		return errors.New("operation identity reused for teardown")
	}
	d.calls = append(d.calls, "-"+step.Key)
	if d.lost == "-"+step.Key {
		d.lost = ""
		return errors.New("lost response")
	}
	delete(d.keys, step.Key)
	return nil
}

func provisionFixture() (source.ClusterSpec, provisionRunner, *fakeCloud) {
	spec := source.ClusterSpec{Name: "private-lab", Mode: "managed", Workers: 2, Zone: "ru-central1-a", Version: "1.34", AdminCIDR: "203.0.113.1/32", Profile: "test", Folder: "b1g0123456789abcdef0"}
	d := &fakeCloud{}
	r := provisionRunner{
		open: func(context.Context, source.ClusterSpec, string, bool) (clusterDriver, error) { return d, nil },
		bootstrap: func(_ context.Context, _ source.ClusterSpec, _ source.ClusterResources, path string) error {
			return os.WriteFile(path, []byte("private-kubeconfig"), 0600)
		},
		verify:   func(context.Context, source.ClusterSpec, string) error { return nil },
		confirm:  func(_ context.Context, id string) string { return id },
		progress: func(string) {},
	}
	return spec, r, d
}

func TestProvisionRecoveryAndTeardown(t *testing.T) {
	s, r, d := provisionFixture()
	dir := t.TempDir()
	run := func(destroy bool, want string) ProvisionResult {
		t.Helper()
		result, err := r.run(t.Context(), dir, s, destroy)
		if result.Status != want || (err == nil) != (want == "verified" || want == "destroyed") {
			t.Fatalf("want %s, got %+v: %v", want, result, err)
		}
		return result
	}
	run(true, "invalid")
	d.lost = "subnet-0"
	first := run(false, "write_uncertain")
	if first.Completed != 1 || len(d.calls) != 2 {
		t.Fatal(first, d.calls)
	}
	run(true, "invalid")
	approve := r.confirm
	r.confirm = func(context.Context, string) string { return first.PlanID }
	run(false, "declined")
	r.confirm = approve
	d.evidence = "changed"
	run(false, "read_failed")
	d.evidence = ""
	d.drift = "network"
	run(false, "read_failed")
	d.drift = ""
	s.Workers++
	run(false, "invalid")
	s.Workers--
	if len(d.calls) != 2 {
		t.Fatal("unapproved retries", d.calls)
	}
	verified := run(false, "verified")
	if verified.PlanID == first.PlanID || verified.Completed != len(s.Steps()) || d.calls[2] != "subnet-0" {
		t.Fatal(verified, d.calls)
	}
	d.calls = nil
	run(false, "verified")
	if len(d.calls) != 0 {
		t.Fatal("recreated known resources", d.calls)
	}
	journalPath := filepath.Join(filepath.Dir(verified.Kubeconfig), journal)
	for _, path := range []string{journalPath, filepath.Join(dir, auditName)} {
		data, err := os.ReadFile(path)
		if err != nil || len(data) == 0 {
			t.Fatal(path, err)
		}
		for _, private := range []string{"private-kubeconfig", s.Name, s.Folder, s.AdminCIDR} {
			if strings.Contains(string(data), private) {
				t.Fatal("unexpected data in journal or audit")
			}
		}
	}
	d.lost = "-cluster"
	run(true, "write_uncertain")
	run(false, "invalid")
	run(true, "destroyed")
	want := []string{"-workers", "-cluster"}
	for _, step := range slices.Backward(s.Steps()[:len(s.Steps())-1]) {
		want = append(want, "-"+step.Key)
	}
	if !slices.Equal(d.calls, want) || len(d.keys) != 0 {
		t.Fatal(d.calls)
	}
	for _, path := range []string{journalPath, verified.Kubeconfig} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("left stack file", path)
		}
	}
}

func TestProvisionRejectAndLock(t *testing.T) {
	s, r, d := provisionFixture()
	dir := t.TempDir()
	r.confirm = func(_ context.Context, id string) string {
		if other, err := openStack(dir, s); err == nil {
			other.close()
			t.Fatal("parallel provisioning acquired same lock")
		}
		return id
	}
	d.reject = "firewall"
	result, err := r.run(t.Context(), dir, s, false)
	if !errors.Is(err, source.ErrYCRejected) || result.Status != "rejected" || result.Completed != 2 {
		t.Fatal(result, err)
	}
	result, err = r.run(t.Context(), dir, s, true)
	if err != nil || result.Status != "destroyed" || result.Completed != 2 || len(d.keys) != 0 {
		t.Fatal(result, err)
	}
}

func TestProvisionStopsOnVerificationOrAuditFailure(t *testing.T) {
	s, r, d := provisionFixture()
	dir := t.TempDir()
	r.verify = func(context.Context, source.ClusterSpec, string) error { return errors.New("nodes not ready") }
	result, err := r.run(t.Context(), dir, s, false)
	if err == nil || result.Status != "verify_failed" || result.Kubeconfig == "" {
		t.Fatal(result, err)
	}
	d.calls = nil
	dir = t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, auditName), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := r.run(t.Context(), dir, s, false); err == nil || len(d.calls) != 0 {
		t.Fatal("writes with broken audit", err)
	}
}
