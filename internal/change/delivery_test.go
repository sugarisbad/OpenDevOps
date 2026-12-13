package change

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestDeliveryOutputIsolation(t *testing.T) {
	dir := t.TempDir()
	s := source.DeliverySpec{Repo: filepath.Join(dir, "checkout")}
	if err := os.Mkdir(s.Repo, 0700); err != nil {
		t.Fatal(err)
	}
	s.Output = filepath.Join(s.Repo, "bundle")
	if root, err := deliveryParent(s); err == nil {
		root.Close()
		t.Fatal("accepted write inside checkout")
	}
	s.Output = filepath.Join(dir, "bundle")
	parent, err := deliveryParent(s)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	files := map[string]string{".github/workflows/delivery.yml": "manual", "Dockerfile": "fixture"}
	if err := exportDelivery(t.Context(), parent, "bundle", files); err != nil {
		t.Fatal(err)
	}
	files["Dockerfile"] = "replacement"
	if exportDelivery(t.Context(), parent, "bundle", files) == nil {
		t.Fatal("overwrote a racing destination")
	}
	if data, err := os.ReadFile(filepath.Join(s.Output, "Dockerfile")); err != nil || string(data) != "fixture" {
		t.Fatal("unexpected output", err)
	}
}
