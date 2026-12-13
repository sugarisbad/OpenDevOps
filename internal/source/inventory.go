package source

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

// CloudScope identifies one profile, project or subscription and one location
// within it. Neither field falls back to the provider's current selection.
type CloudScope struct {
	Account, Location string
}

var (
	awsRegion           = regexp.MustCompile(`^(?:[a-z]{2}|eusc)(?:-[a-z]{2,12}){1,2}-[1-9][0-9]?$`)
	gcpZone             = regexp.MustCompile(`^[a-z]{2,16}-[a-z]{2,12}[1-9][0-9]?-[a-z]$`)
	azureSub            = regexp.MustCompile(`(?i)^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$`)
	azureGroup          = regexp.MustCompile(`^[a-zA-Z0-9_](?:[a-zA-Z0-9_.-]{0,88}[a-zA-Z0-9_-])?$`)
	yandexFolder        = regexp.MustCompile(`^[a-z0-9]{20}$`)
	openStackRegion     = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)
	inventoryCredential = regexp.MustCompile(`(?i)(?:^|[_.-])(?:sk[-_]|akia|asia[a-z0-9]|gh[pousr]_|github_pat_|glpat-|hf_|aiza|xox[baprs]-|` +
		`ya29\.|y0_|t1\.|aqvn|vk1\.|eyj[a-z0-9_-]+\.|(?:bearer|password|secret|token|api[-_]?key)[_.-])`)
)

// Validate checks the exact same inputs as Inventory without looking up a CLI.
func (s CloudScope) Validate(provider string) error {
	_, _, err := s.command(provider)
	return err
}

func (s CloudScope) command(provider string) (string, []string, error) {
	account, location := s.Account, s.Location
	if account == "" || location == "" {
		return "", nil, errors.New("cloud inventory requires both scope fields")
	}
	if len(account) > 128 || len(location) > 90 || inventoryCredential.MatchString(account) || inventoryCredential.MatchString(location) {
		return "", nil, errors.New("expected cloud scope identifiers, not credentials or long values")
	}
	// Use the same conservative profile alphabet for all named CLI profiles.
	profile := config.Settings{AWSProfile: account}
	switch provider {
	case "aws":
		if profile.Validate() != nil || !awsRegion.MatchString(location) {
			return "", nil, errors.New("expected an AWS profile and region")
		}
		return "aws", []string{"ec2", "describe-instance-status", "--include-all-instances",
			"--profile", account, "--region", location, "--max-items", "101",
			"--output", "json", "--no-cli-pager", "--no-cli-auto-prompt"}, nil
	case "gcp":
		project := config.Settings{GCPProject: account}
		if project.Validate() != nil || !gcpZone.MatchString(location) {
			return "", nil, errors.New("expected a Google Cloud project ID and zone")
		}
		return "gcloud", []string{"compute", "instances", "list", "--project=" + account,
			"--zones=" + location, "--limit=101", "--format=json(status)", "--quiet"}, nil
	case "azure":
		if !azureSub.MatchString(account) || !azureGroup.MatchString(location) {
			return "", nil, errors.New("expected an Azure subscription UUID and resource group")
		}
		return "az", []string{"vm", "list", "--subscription", account, "--resource-group", location,
			"--show-details", "--only-show-errors", "--output", "json",
			"--query", "[].{powerState:powerState,provisioningState:provisioningState}"}, nil
	case "yandex":
		if profile.Validate() != nil || !yandexFolder.MatchString(location) {
			return "", nil, errors.New("expected a Yandex Cloud profile and 20-character folder ID")
		}
		return "yc", []string{"compute", "instance", "list", "--profile", account, "--folder-id", location,
			"--format", "json", "--limit", "101", "--no-pager", "--no-browser", "--no-cli-auto-prompt", "--retry", "0"}, nil
	case "selectel", "vk":
		if profile.Validate() != nil || strings.EqualFold(account, "envvars") || !openStackRegion.MatchString(location) {
			return "", nil, errors.New("expected a named project-scoped clouds.yaml profile and OpenStack region")
		}
		// --limit controls page size, not the total. Skip image and flavor
		// lookups: the status column only needs the compute service.
		return "openstack", []string{"--os-cloud", account, "--os-region-name", location,
			"server", "list", "--limit", "101", "--max-items", "101", "--no-name-lookup", "-f", "json", "-c", "Status"}, nil
	default:
		return "", nil, errors.New("unsupported cloud inventory provider")
	}
}

// Pass through runtime essentials and only the selected CLI's config paths.
// kubectl may use any of the cloud credential plugins via its explicit context.
// In particular, OS_* can override clouds.yaml credentials, endpoints and scope.
func inventoryEnv(provider string) []string {
	return slices.DeleteFunc(cloudEnv(config.Settings{}), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "HOME", "USER", "PATH", "TMP", "TEMP", "TMPDIR", "LANG", "LC_ALL", "LC_CTYPE",
			"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "SSL_CERT_FILE", "SSL_CERT_DIR",
			"REQUESTS_CA_BUNDLE", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY",
			"SYSTEMROOT", "WINDIR", "COMSPEC", "PATHEXT", "USERPROFILE", "APPDATA", "LOCALAPPDATA",
			"PROGRAMDATA", "PROGRAMFILES", "PROGRAMFILES(X86)", "HOMEDRIVE", "HOMEPATH", "USERNAME":
			return false
		case "AWS_CONFIG_FILE", "AWS_SHARED_CREDENTIALS_FILE", "AWS_CA_BUNDLE":
			return provider != "aws" && provider != "kubectl"
		case "CLOUDSDK_CONFIG", "CLOUDSDK_PYTHON":
			return provider != "gcp" && provider != "kubectl"
		case "AZURE_CONFIG_DIR":
			return provider != "azure" && provider != "kubectl"
		}
		return true
	})
}

// Inventory returns bounded native JSON, including any provider pagination
// metadata. Never expose a failed command's arguments, output or diagnostics.
func Inventory(ctx context.Context, provider string, scope CloudScope) (string, error) {
	tool, args, err := scope.command(provider)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	path, err := executable(tool)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = inventoryEnv(provider)
	if tool == "openstack" {
		// OpenStack searches the working directory before user configuration.
		// A checkout's clouds.yaml must not shadow the user's named project.
		cmd.Dir, err = os.UserHomeDir()
		if err != nil {
			return "", errors.New("cannot locate the home directory for OpenStack inventory")
		}
	}
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if stdout.overflow || stderr.overflow {
		return "", errors.New("cloud inventory output exceeds 2 MiB; narrow the scope")
	}
	if err != nil {
		return "", errors.New("cannot read cloud inventory; check the provider CLI, scope and read permissions")
	}
	return stdout.data.String(), nil
}
