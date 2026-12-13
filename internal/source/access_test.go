package source

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

// Pin the expected tool to a fixture and prevent fallback to installed CLIs.
func mockAccessCLI(t *testing.T, tool, unix, windows string) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	cli := mockInventoryCLI(t, "vendor", unix, windows)
	tools := config.ToolPaths{}
	for _, name := range ToolNames() {
		tools[name] = cli + ".unavailable"
		if name == tool || tool == "" {
			tools[name] = cli
		}
	}
	if err := tools.Save(); err != nil {
		t.Fatal(err)
	}
	return cli
}

func TestConnectCommands(t *testing.T) {
	const list = " server list --limit 101 --max-items 101 --no-name-lookup -f json -c Status"
	for _, tc := range []struct {
		provider, tool string
		scope          CloudScope
		args           string
	}{
		{"aws", "aws", CloudScope{Account: "team.dev"}, "sso login --profile team.dev"},
		{"azure", "az", CloudScope{testSubscription, "Dev_Group"}, "login --output none"},
		{"yandex", "yc", CloudScope{"yc-team", testFolder}, "init --profile yc-team"},
		{"selectel", "openstack", CloudScope{"sel-team", "ru-3"}, "--os-cloud sel-team --os-region-name ru-3" + list},
		{"vk", "openstack", CloudScope{"vk-team", "RegionOne"}, "--os-cloud vk-team --os-region-name RegionOne" + list},
		{"docker", "docker", CloudScope{Account: "desktop-linux"}, "--context desktop-linux info --format {{.ServerVersion}}"},
		{"kubernetes", "kubectl", CloudScope{"admin@dev", "team-1"}, "auth can-i get pods --context=admin@dev --namespace=team-1"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			if label := AccessDescription(tc.provider); !strings.HasPrefix(label, tc.tool+" ") {
				t.Fatalf("unexpected confirmation label %q", label)
			}
			cli := mockAccessCLI(t, tc.tool, `
test -z "$OPENAI_API_KEY$GH_TOKEN$OPENDEVOPS_LOKI_TOKEN" || exit 1
if [ "$1" = auth ]; then
  test "$KUBECONFIG" = "$HOME/kube" || exit 1
else
  test -z "$OS_PASSWORD$OS_CLOUD$AWS_PROFILE$YC_TOKEN$AZURE_CLIENT_SECRET$DOCKER_HOST$DOCKER_CONTEXT" || exit 1
fi
printf '%s\n' "$*" >> "$0.args"`, `
if defined OPENAI_API_KEY exit /b 1
if defined GH_TOKEN exit /b 1
if defined OPENDEVOPS_LOKI_TOKEN exit /b 1
if "%1"=="auth" (
  if not "%KUBECONFIG%"=="%USERPROFILE%\kube" exit /b 1
) else (
  if defined OS_PASSWORD exit /b 1
  if defined OS_CLOUD exit /b 1
  if defined AWS_PROFILE exit /b 1
  if defined YC_TOKEN exit /b 1
  if defined AZURE_CLIENT_SECRET exit /b 1
  if defined DOCKER_HOST exit /b 1
  if defined DOCKER_CONTEXT exit /b 1
)
>>"%~f0.args" echo(%*`)
			for _, key := range []string{"OPENAI_API_KEY", "GH_TOKEN", "OPENDEVOPS_LOKI_TOKEN",
				"OS_PASSWORD", "OS_CLOUD", "AWS_PROFILE", "YC_TOKEN", "AZURE_CLIENT_SECRET", "DOCKER_HOST", "DOCKER_CONTEXT"} {
				t.Setenv(key, "private")
			}
			t.Setenv("KUBECONFIG", filepath.Join(os.Getenv("HOME"), "kube"))
			if err := Connect(t.Context(), tc.provider, tc.scope); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(cli + ".args")
			if err != nil || strings.TrimSpace(string(got)) != tc.args {
				t.Fatalf("unexpected command: %q, %v", got, err)
			}
		})
	}
}

func TestConnectRejectsInvalidScopes(t *testing.T) {
	cli := mockAccessCLI(t, "", `echo called > "$0.called"`, `echo called > "%~f0.called"`)
	for _, name := range []string{"default", "desktop-linux", "Team_1.dev"} {
		if err := ValidateDockerContext(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"", "--help", "../dev", "a b", "a\nb", "a&b", "%USER%", "tcp://host:2375",
		"sk-private", "team.ghp_private", strings.Repeat("x", 254)} {
		if ValidateDockerContext(name) == nil {
			t.Error("unsafe Docker context accepted")
		}
		if Connect(t.Context(), "kubernetes", CloudScope{name, "dev"}) == nil {
			t.Error("unsafe Kubernetes context accepted")
		}
	}
	for _, tc := range []struct{ provider, account, location string }{
		{"aws", "", ""},
		{"aws", "--private", "us-east-1"},
		{"aws", "team.ghp_private", ""},
		{"aws", "team", "--private"},
		{"azure", "private", "dev"},
		{"yandex", "private", "--help"},
		{"selectel", "envvars", "ru-3"},
		{"vk", "private", ""},
		{"docker", "private", "unexpected"},
		{"docker", "sk-private", ""},
		{"kubernetes", "private", "Bad_NS"},
		{"kubernetes", "private", ""},
		{"private", "private", "private"},
	} {
		err := Connect(t.Context(), tc.provider, CloudScope{tc.account, tc.location})
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Error("invalid provider or scope accepted or echoed")
		}
	}
	if _, err := os.Stat(cli + ".called"); !os.IsNotExist(err) || AccessDescription("private") != "" {
		t.Error("invalid selection triggered a command or produced a label")
	}
}

func TestConnectFailureAndCancellation(t *testing.T) {
	mockAccessCLI(t, "", `echo private-output
echo private-diagnostic >&2
exit 1`, `echo private-output
echo private-diagnostic 1>&2
exit /b 1`)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	expired, stop := context.WithTimeout(t.Context(), -time.Second)
	defer stop()
	for _, tc := range []struct {
		provider string
		scope    CloudScope
	}{
		{"vk", CloudScope{"private-cloud", "RegionOne"}},
		{"docker", CloudScope{Account: "private-context"}},
		{"kubernetes", CloudScope{"private-context", "team-1"}},
		{"azure", CloudScope{testSubscription, "private-group"}},
		{"aws", CloudScope{"private-profile", "us-east-1"}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			terminal, err := os.CreateTemp(t.TempDir(), "terminal")
			if err != nil {
				t.Fatal(err)
			}
			defer terminal.Close()
			stdout, stderr := os.Stdout, os.Stderr
			defer func() { os.Stdout, os.Stderr = stdout, stderr }()
			os.Stdout, os.Stderr = terminal, terminal
			for _, ctx := range []context.Context{cancelled, expired} {
				if err := Connect(ctx, tc.provider, tc.scope); !errors.Is(err, ctx.Err()) {
					t.Errorf("%s: did not preserve cancellation", tc.provider)
				}
			}
			err = Connect(t.Context(), tc.provider, tc.scope)
			if err == nil || strings.Contains(err.Error(), "private") {
				t.Errorf("%s: failed command was accepted or exposed diagnostics", tc.provider)
			}
			output, err := os.ReadFile(terminal.Name())
			if err != nil {
				t.Fatal(err)
			}
			switch tc.provider {
			case "aws":
				if !strings.Contains(string(output), "private-output") {
					t.Error("AWS SSO prompts did not reach the terminal")
				}
			case "azure":
				if strings.Contains(string(output), "private-output") {
					t.Error("Azure login printed account output")
				}
			default:
				if len(output) != 0 {
					t.Errorf("%s: noninteractive check printed vendor output", tc.provider)
				}
			}
		})
	}
}
