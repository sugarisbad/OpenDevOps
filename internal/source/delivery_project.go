package source

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// InspectDelivery pins one direct local branch ref. Only Git metadata and the
// recursive tree listing are needed; even dependency manifests stay unread.
func InspectDelivery(ctx context.Context, s DeliverySpec) (DeliveryProject, error) {
	if err := s.Validate(); err != nil {
		return DeliveryProject{}, err
	}
	badRoot := errors.New("delivery requires the root of a local SHA-1 Git worktree")
	dir, err := filepath.Abs(s.Repo)
	if err != nil {
		return DeliveryProject{}, badRoot
	}
	root, err := os.Lstat(dir)
	if err != nil || !root.IsDir() {
		return DeliveryProject{}, badRoot
	}
	dotGit, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil || (!dotGit.IsDir() && !dotGit.Mode().IsRegular()) {
		return DeliveryProject{}, badRoot
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	info, err := fixGit(ctx, dir, "", "rev-parse", "--show-toplevel", "--show-object-format", "--is-bare-repository", "--is-inside-work-tree")
	if err != nil {
		return DeliveryProject{}, err
	}
	top, flags, _ := strings.Cut(info, "\n")
	if flags != "sha1\nfalse\ntrue\n" {
		return DeliveryProject{}, badRoot
	}
	actual, err := os.Stat(top)
	if err != nil || !os.SameFile(root, actual) {
		return DeliveryProject{}, badRoot
	}

	ref := "refs/heads/" + s.Base
	line, err := fixGit(ctx, dir, "", "for-each-ref", "--count=1", "--format=%(refname) %(objecttype) %(objectname) %(symref)", ref)
	if err != nil {
		return DeliveryProject{}, err
	}
	fields := strings.Fields(line)
	if len(fields) != 3 || fields[0] != ref || fields[1] != "commit" || !fixOID.MatchString(fields[2]) {
		return DeliveryProject{}, errors.New("delivery base must identify an existing local branch commit")
	}
	commit := fields[2]
	tree, err := fixGit(ctx, dir, "", "ls-tree", "-r", "-z", "--full-tree", commit)
	if err != nil {
		return DeliveryProject{}, err
	}
	return deliveryTree(s.Name, commit, tree)
}

func deliveryTree(name, commit, tree string) (DeliveryProject, error) {
	files := make(map[string]bool)
	cmd := "cmd/" + name
	for tree != "" {
		record, rest, ok := strings.Cut(tree, "\x00")
		header, path, _ := strings.Cut(record, "\t")
		mode, oid, _ := strings.Cut(header, " blob ")
		if !ok || (mode != "100644" && mode != "100755") || !fixOID.MatchString(oid) || !validFixPath(path) {
			return DeliveryProject{}, errors.New("delivery requires regular files with simple paths, without symlinks or submodules")
		}
		// Docker gives a Dockerfile-specific ignore file priority over ours.
		if strings.EqualFold(path, "Dockerfile.dockerignore") {
			return DeliveryProject{}, errors.New("remove the Dockerfile-specific ignore override before delivery")
		}
		if strings.HasPrefix(path, "cmd/") && strings.HasSuffix(path, "/main.go") && path != cmd+"/main.go" {
			return DeliveryProject{}, errors.New("expected only one Go command matching the application name")
		}
		files[path] = true
		tree = rest
	}

	switch {
	case files["go.mod"] && !files["package.json"] && !files["requirements.txt"]:
		root, command := files["main.go"], files[cmd+"/main.go"]
		if root != command && !files[cmd+"/go.mod"] {
			entry := "."
			if command {
				entry = "./" + cmd
			}
			return DeliveryProject{Commit: commit, Runtime: "go", Entry: entry}, nil
		}
	case files["package.json"] && files["package-lock.json"] && !files["go.mod"] && !files["requirements.txt"]:
		return DeliveryProject{Commit: commit, Runtime: "node", Entry: "npm start"}, nil
	case files["requirements.txt"] && files["main.py"] && !files["go.mod"] && !files["package.json"]:
		return DeliveryProject{Commit: commit, Runtime: "python", Entry: "main.py"}, nil
	}
	return DeliveryProject{}, errors.New("expected one project: go.mod with main.go at root or cmd/<name>, package.json with package-lock.json, or requirements.txt with main.py")
}

// Docker Official Images: Docker Hub OCI index digests (including Linux amd64
// and arm64), not the architecture-specific manifests listed under each tag.
const deliveryGo = `FROM golang:1.26-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOTOOLCHAIN=local go build -mod=readonly -buildvcs=false -trimpath -o /app %s

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /app /app
`

const deliveryNode = `FROM node:24-trixie-slim@sha256:dba4ec110a0d6a2f5c030319586a231e634325e344b80577e25f9cbf303aa6f7
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --ignore-scripts --no-audit --no-fund
COPY . .
ENV NODE_ENV=production HOME=/tmp NPM_CONFIG_IGNORE_SCRIPTS=true
`

const deliveryPython = `FROM python:3.13-slim-trixie@sha256:168d3a5d10f2152f8e8d77b6843ac82c22a846cfefeef7afdf9aa630404e82a7
WORKDIR /app
COPY requirements.txt ./
RUN python -m pip install --no-cache-dir --only-binary=:all: -r requirements.txt
COPY . .
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 HOME=/tmp
`

// Exclusions follow the source allowlist so local config and dependency
// directories cannot be re-included by a matching source extension.
const deliveryExclusions = `**/.*
**/.git
**/.env*
**/.npmrc
**/.netrc
**/.ssh
**/.aws
**/.kube
**/*.key
**/*.pem
**/*credential*
**/*secret*
**/token.*
**/node_modules
**/venv
**/__pycache__
`

// DeliveryBuild renders reviewable files without consulting the repository,
// resolving tags or running a build. Treat even a saved project as untrusted.
func DeliveryBuild(s DeliverySpec, p DeliveryProject) (map[string]string, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	if !fixOID.MatchString(p.Commit) || p.Commit == strings.Repeat("0", 40) {
		return nil, errors.New("expected a full delivery commit SHA-1")
	}
	var build, command, sources string
	switch {
	case p.Runtime == "go" && (p.Entry == "." || p.Entry == "./cmd/"+s.Name):
		build = fmt.Sprintf(deliveryGo, p.Entry)
		command = `ENTRYPOINT ["/app"]`
		sources = "!go.mod\n!go.sum\n!**/*.go\n!**/*.s\n!**/*.h\n"
		if p.Entry == "./cmd/opendevops" {
			// The CLI embeds the playbook; CI also runs its fixture-driven
			// tests in the build stage. Only the binary and CA bundle ship.
			sources += `!internal/source/scale-playbook.yml
!docs/schema/report-v1.json
!evaluations/cases.json
!examples/**/*.json
!examples/linux/**/*.txt
!examples/deployment.diff
!examples/rollout.log
`
		}
	case p.Runtime == "node" && p.Entry == "npm start":
		build = deliveryNode
		command = `CMD ["npm", "start"]`
		sources = "!package.json\n!package-lock.json\n!**/*.js\n!**/*.cjs\n!**/*.mjs\n"
	case p.Runtime == "python" && p.Entry == "main.py":
		build = deliveryPython
		command = `CMD ["python", "main.py"]`
		sources = "!requirements.txt\n!**/*.py\n"
	default:
		return nil, errors.New("invalid delivery runtime or entry point")
	}
	return map[string]string{
		"Dockerfile":    build + fmt.Sprintf("USER 10001:10001\nENV PORT=%d\nEXPOSE %d\n%s\n", s.Port, s.Port, command),
		".dockerignore": "**\n" + sources + deliveryExclusions,
	}, nil
}
