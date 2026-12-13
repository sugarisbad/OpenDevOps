package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func testSSHScope() SSHScope {
	return SSHScope{
		Host: "web-1.example.test", User: "ops_reader", Port: 2222,
		KnownHosts: "missing dir/known hosts", Identity: "missing dir/id test",
		Service: "web_api-v2.1.service",
	}
}

func TestSSHScopeValidation(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	short := testSSHScope()
	short.KnownHosts = "Users/RUNNER~1/known hosts"
	if err := short.Validate("disk"); err != nil {
		t.Fatal("literal short name rejected:", err)
	}
	for _, host := range []string{"web", "Web-2.example.test", "192.0.2.1", "2001:db8::1", "::1"} {
		s := testSSHScope()
		s.Host = host
		for _, port := range []int{1, 65535} {
			s.Port = port
			if err := s.Validate("service"); err != nil {
				t.Errorf("preview required files or SSH for %s: %v", host, err)
			}
		}
	}
	check := func(kind string, s SSHScope) {
		t.Helper()
		want := s.Validate(kind)
		raw, err := SSH(t.Context(), kind, s)
		if want == nil || raw != "" || err == nil || err.Error() != want.Error() || strings.Contains(err.Error(), "private") {
			t.Errorf("expected scope rejection before file checks for %q %+v", kind, s)
		}
	}
	for _, kind := range []string{"", "Service", "ssh", "disk; private", "pressure\n"} {
		check(kind, testSSHScope())
	}
	for _, host := range []string{
		"", "-V", "-oProxyCommand=private", "ssh://private", "ops@host", "host:22", "host/dir", "host .test",
		"[::1]", "fe80::1%eth0", "host\n", "a..b", "a.-b", "a-.b", "a_b", "a*", "a.", "127.1", "0x7f.0.0.1",
		"0177.0.0.1", "1234", "256.0.0.1", strings.Repeat("x", 64), strings.Repeat("abc.", 63) + "ab",
	} {
		s := testSSHScope()
		s.Host = host
		check("disk", s)
	}
	for _, user := range []string{"", "root", "RoOt", "0", "-l", "user@host", "a b", "a;private", "ops\n", "user:private"} {
		s := testSSHScope()
		s.User = user
		check("pressure", s)
	}
	for _, port := range []int{-1, 0, 65536} {
		s := testSSHScope()
		s.Port = port
		check("disk", s)
	}
	for _, path := range []string{
		"", " ", "-", "-oProxyCommand=private", "None", "//server/private", `\\server\private`, "https://private",
		"~/private", "~user/private", "%h", "%:/private", `":/private`, "${HOME}/private", "id\nprivate", "id\x00", `a" "private`, "a' 'private", "id#private", "id*",
	} {
		s := testSSHScope()
		s.KnownHosts = path
		check("disk", s)
		s = testSSHScope()
		s.Identity = path
		check("disk", s)
	}
}

func TestSSHService(t *testing.T) {
	for _, name := range []string{"a.service", "web_API-v2.1.service", strings.Repeat("a", 120) + ".service"} {
		if err := ValidateService(name); err != nil {
			t.Error(err)
		}
	}
	for _, name := range []string{
		"", "web", ".service", "web.socket", "-a.service", "a..service", "../web.service", `/tmp/web.service`,
		`a\b.service`, "*.service", "a b.service", "a;private.service", "$(private).service", "a@b.service",
		"a.service\n", strings.Repeat("a", 121) + ".service",
	} {
		s := testSSHScope()
		s.Service = name
		if ValidateService(name) == nil || s.Validate("service") == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

// Run a copy of the test executable as ssh. Capture argv after OS quoting,
// without relying on a shell, a real key or any network service.
func init() {
	if name := filepath.Base(os.Args[0]); name != "ssh" && name != "ssh.exe" {
		return
	}
	if len(os.Args) < 3 {
		os.Exit(2)
	}
	switch os.Args[len(os.Args)-2] {
	case "failure.test":
		fmt.Println("private output")
		fmt.Fprintln(os.Stderr, "private diagnostics", os.Args)
		os.Exit(1)
	case "stdout.test":
		fmt.Print(strings.Repeat("x", limit+1))
	case "stderr.test":
		fmt.Fprint(os.Stderr, strings.Repeat("x", limit+1))
	default:
		fmt.Fprintln(os.Stderr, "private diagnostics")
		if err := json.NewEncoder(os.Stdout).Encode(os.Args[1:]); err != nil {
			os.Exit(2)
		}
	}
	os.Exit(0)
}

func mockSSH(t *testing.T) SSHScope {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	name := "ssh"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0700); err != nil {
		t.Fatal(err)
	}
	s := testSSHScope()
	s.KnownHosts = filepath.Join(dir, "private known hosts")
	s.Identity = filepath.Join(dir, "private identity")
	for _, path := range []string{s.KnownHosts, s.Identity} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestSSHCommands(t *testing.T) {
	s := mockSSH(t)
	for kind, remote := range map[string]string{
		"service":  "LC_ALL=C /usr/bin/systemctl show --no-pager --property=LoadState,ActiveState -- web_api-v2.1.service",
		"disk":     "LC_ALL=C /usr/bin/df -Pk /",
		"pressure": "LC_ALL=C /usr/bin/grep -H '^some ' /proc/pressure/cpu /proc/pressure/memory /proc/pressure/io",
	} {
		raw, err := SSH(t.Context(), kind, s)
		if err != nil {
			t.Fatal(err)
		}
		var args []string
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			t.Fatal(err)
		}
		end := []string{"-l", s.User, "-p", "2222", "--", s.Host, remote}
		if len(args) < len(end)+4 || !slices.Equal(args[:4], []string{"-F", "none", "-n", "-T"}) ||
			!slices.Equal(args[len(args)-len(end):], end) {
			t.Fatalf("unexpected SSH invocation: %q", args)
		}
		options := args[4 : len(args)-len(end)]
		for _, opt := range []string{
			"BatchMode=yes", "ConnectTimeout=5", "StrictHostKeyChecking=yes", "GlobalKnownHostsFile=none",
			`UserKnownHostsFile="` + filepath.ToSlash(s.KnownHosts) + `"`, "VerifyHostKeyDNS=no", "UpdateHostKeys=no",
			"PreferredAuthentications=publickey", "IdentitiesOnly=yes", "ClearAllForwardings=yes", "ForwardAgent=no",
			"ForwardX11=no", "ProxyCommand=none", "ProxyJump=none", "PermitLocalCommand=no", "ControlMaster=no", "ControlPath=none",
		} {
			if i := slices.Index(options, opt); i < 1 || options[i-1] != "-o" {
				t.Errorf("missing SSH option %s", opt)
			}
		}
		if i := slices.Index(options, s.Identity); i < 1 || options[i-1] != "-i" {
			t.Error("missing explicit identity")
		}
	}
}

func TestSSHRequiresRegularFiles(t *testing.T) {
	s := mockSSH(t)
	dir := t.TempDir()
	for _, path := range []string{dir, filepath.Join(dir, "private missing")} {
		for _, field := range []*string{&s.KnownHosts, &s.Identity} {
			original := *field
			*field = path
			raw, err := SSH(t.Context(), "disk", s)
			if raw != "" || err == nil || strings.Contains(err.Error(), "private") {
				t.Error("accepted or exposed missing or non-regular file")
			}
			*field = original
		}
	}
}

func TestSSHFailure(t *testing.T) {
	s := mockSSH(t)
	for _, host := range []string{"failure.test", "stdout.test", "stderr.test"} {
		s.Host = host
		raw, err := SSH(t.Context(), "disk", s)
		if raw != "" || err == nil || strings.Contains(err.Error(), "private") ||
			(host != "failure.test" && !strings.Contains(err.Error(), "2 MiB")) {
			t.Errorf("expected redacted failure for %s", host)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if raw, err := SSH(ctx, "disk", s); raw != "" || !errors.Is(err, context.Canceled) {
		t.Error("SSH did not preserve cancellation")
	}
}

func TestSSHEnv(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "local-agent")
	blocked := []string{"OPENAI_API_KEY", "AWS_SECRET_ACCESS_KEY", "SSH_ASKPASS", "SSH_SK_PROVIDER", "DISPLAY", "LD_PRELOAD", "HTTP_PROXY"}
	for _, key := range blocked {
		t.Setenv(key, "private")
	}
	env := sshEnv()
	if !slices.Contains(env, "SSH_AUTH_SOCK=local-agent") {
		t.Error("missing local agent socket")
	}
	for _, key := range blocked {
		if slices.Contains(env, key+"=private") || os.Getenv(key) != "private" {
			t.Errorf("leaked or mutated %s", key)
		}
	}
}
