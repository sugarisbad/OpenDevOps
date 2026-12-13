package source

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBootstrapEnvCredentialPluginPaths(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, dir)
	}
	paths := map[string]string{
		"AWS_CONFIG_FILE":             filepath.Join(dir, "aws config"),
		"AWS_SHARED_CREDENTIALS_FILE": filepath.Join(dir, "aws credentials"),
		"AWS_CA_BUNDLE":               filepath.Join(dir, "ca.pem"),
		"CLOUDSDK_CONFIG":             t.TempDir(),
		"CLOUDSDK_PYTHON":             filepath.Join(dir, "python"),
		"AZURE_CONFIG_DIR":            t.TempDir(),
	}
	for key, path := range paths {
		t.Setenv(key, path)
	}
	blocked := []string{
		"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_PROFILE",
		"GOOGLE_APPLICATION_CREDENTIALS", "CLOUDSDK_AUTH_ACCESS_TOKEN", "CLOUDSDK_CORE_PROJECT",
		"AZURE_CLIENT_SECRET", "AZURE_ACCESS_TOKEN", "YC_TOKEN", "KUBECONFIG", "OPENAI_API_KEY",
	}
	for _, key := range blocked {
		t.Setenv(key, "fixture")
	}
	for _, tool := range []string{"kubectl", "ssh", "yc"} {
		env := bootstrapEnv(tool)
		for key, path := range paths {
			if slices.Contains(env, key+"="+path) != (tool == "kubectl") {
				t.Errorf("%s: incorrect path isolation for %s", tool, key)
			}
		}
		for _, entry := range env {
			key, _, _ := strings.Cut(entry, "=")
			if slices.Contains(blocked, strings.ToUpper(key)) {
				t.Errorf("%s: unexpected environment variable %s", tool, key)
			}
		}
	}
}
