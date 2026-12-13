package source

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

var (
	dockerContextName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	kubeContextName   = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.:@/-]{0,252}$`)
)

// ValidateDockerContext requires an explicit name, never a daemon address.
func ValidateDockerContext(name string) error {
	if !dockerContextName.MatchString(name) || strings.Contains(name, "..") || inventoryCredential.MatchString(name) {
		return errors.New("expected a Docker context name using letters, digits, dots, underscores or hyphens")
	}
	return nil
}

// AccessDescription labels the action for confirmation without inspecting the
// environment or interpolating any user input.
func AccessDescription(provider string) string {
	switch provider {
	case "aws":
		return "aws sso login for the named profile"
	case "azure":
		return "az login --output none"
	case "yandex":
		return "yc init for the named profile"
	case "selectel", "vk":
		return "openstack server list to read server statuses in the named cloud and region"
	case "docker":
		return "docker info to check engine access in the named context"
	case "kubernetes":
		return "kubectl auth can-i get pods in the named context and namespace"
	default:
		return ""
	}
}

// Connect runs a confirmed vendor login or a noninteractive access check.
// Only the interactive vendor CLIs have access to the terminal.
func Connect(ctx context.Context, provider string, scope CloudScope) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var tool string
	var args []string
	timeout := 10 * time.Minute
	switch provider {
	case "selectel", "vk":
		_, err := Inventory(ctx, provider, scope)
		return err
	case "kubernetes":
		if !kubeContextName.MatchString(scope.Account) || strings.Contains(scope.Account, "..") ||
			strings.Contains(scope.Account, "//") || inventoryCredential.MatchString(scope.Account) ||
			!ValidNamespace(scope.Location) || inventoryCredential.MatchString(scope.Location) {
			return errors.New("expected a Kubernetes context and namespace")
		}
		// Use the same kubeconfig and credential plugin defaults as Cluster.
		_, err := run(ctx, "kubectl", "auth", "can-i", "get", "pods",
			"--context="+scope.Account, "--namespace="+scope.Location)
		if errors.Is(err, context.DeadlineExceeded) {
			return context.DeadlineExceeded
		}
		if errors.Is(err, context.Canceled) {
			return context.Canceled
		}
		if err != nil {
			return errors.New("cannot verify permission to get pods; check kubectl, the context and namespace")
		}
		return nil
	case "docker":
		if scope.Location != "" {
			return errors.New("Docker requires only a context")
		}
		if err := ValidateDockerContext(scope.Account); err != nil {
			return err
		}
		tool, args = "docker", []string{"--context", scope.Account, "info", "--format", "{{.ServerVersion}}"}
		timeout = 30 * time.Second
	case "aws":
		// Cluster authentication can use an SSO profile without a VM region.
		profile := config.Settings{AWSProfile: scope.Account}
		if scope.Account == "" || profile.Validate() != nil || inventoryCredential.MatchString(scope.Account) ||
			(scope.Location != "" && (!awsRegion.MatchString(scope.Location) || inventoryCredential.MatchString(scope.Location))) {
			return errors.New("expected an AWS profile and optional region")
		}
		tool, args = "aws", []string{"sso", "login", "--profile", scope.Account}
	case "azure", "yandex":
		if err := scope.Validate(provider); err != nil {
			return err
		}
		if provider == "azure" {
			tool, args = "az", []string{"login", "--output", "none"}
		} else {
			tool, args = "yc", []string{"init", "--profile", scope.Account}
		}
	default:
		return errors.New("unsupported connection provider")
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	path, err := executable(tool)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = inventoryEnv(provider)
	// Browser logins need the desktop session. Docker needs its context store,
	// but must not inherit DOCKER_HOST, even when checking "default".
	keys := []string{"DISPLAY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS"}
	if provider == "docker" {
		keys = []string{"DOCKER_CONFIG", "SSH_AUTH_SOCK", "XDG_RUNTIME_DIR"}
	} else {
		cmd.Stdin, cmd.Stderr = os.Stdin, os.Stderr
		if provider == "azure" {
			// Suppress the account list and its interactive subscription picker.
			cmd.Env = append(cmd.Env, "AZURE_CORE_LOGIN_EXPERIENCE_V2=off")
		} else {
			cmd.Stdout = os.Stderr
		}
	}
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	err = cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if provider == "docker" {
			return errors.New("cannot access the Docker engine; check the context and permissions")
		}
		return errors.New("vendor login failed; check the CLI configuration and try again")
	}
	return nil
}
