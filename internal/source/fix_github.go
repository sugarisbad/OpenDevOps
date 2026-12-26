package source

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

// FixGitHub uses only GitHub.com and its dedicated credential.
type FixGitHub struct {
	transport http.RoundTripper
}

// FixRefs records the repository node ID and the two branch tips. Only a
// confirmed absent proposal branch has an empty Head.
type FixRefs struct {
	RepoID, Base, Head, HeadID string
}

var (
	gitHubOwner = regexp.MustCompile(`^[A-Za-z0-9]+(-[A-Za-z0-9]+)*$`)
	gitHubRepo  = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
	gitHubID    = regexp.MustCompile(`^[A-Za-z0-9_+/=-]{1,256}$`)
	pinBranch   = regexp.MustCompile(`^opendevops/pin-[0-9a-f]{32}$`)
)

// ValidateFixRepo accepts a GitHub.com owner/name, not a URL or clone path.
func ValidateFixRepo(repo string) error {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || len(owner) > 39 || !gitHubOwner.MatchString(owner) || !gitHubRepo.MatchString(name) ||
		strings.HasSuffix(name, ".") || strings.HasSuffix(strings.ToLower(name), ".git") {
		return errors.New("expected a GitHub.com repository in owner/name form")
	}
	return nil
}

func validGitHubOID(oid string) bool {
	return fixOID.MatchString(oid) && oid != "0000000000000000000000000000000000000000"
}

// Direct RoundTrip skips redirects. A fresh connection without a proxy avoids
// environment-dependent routing and retries on stale pooled connections.
var gitHubTransport = &http.Transport{
	DialContext:            (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
	TLSHandshakeTimeout:    10 * time.Second,
	DisableKeepAlives:      true,
	MaxResponseHeaderBytes: 64 << 10,
}

func (g FixGitHub) graphql(ctx context.Context, query string, variables map[string]string, result any) error {
	token, err := config.ServiceToken("github", "https://api.github.com")
	if err != nil {
		return err
	}
	if token == "" || strings.IndexFunc(token, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return errors.New("set GH_TOKEN or configure GitHub with opendevops setup --connections")
	}
	body, err := json.Marshal(struct {
		Query     string            `json:"query"`
		Variables map[string]string `json:"variables"`
	}{query, variables})
	if err != nil || len(body) > limit {
		return errors.New("cannot encode GitHub request within 2 MiB")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.github.com/graphql", bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid GitHub request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "OpenDevOps")
	transport := g.transport
	if transport == nil {
		transport = gitHubTransport
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("cannot reach GitHub.com")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || len(raw) > limit {
		return errors.New("cannot read GitHub response within 2 MiB")
	}
	// GraphQL can return partial data alongside errors, even with HTTP 200.
	reply := struct {
		Data   any
		Errors []json.RawMessage
	}{Data: result}
	if json.Unmarshal(raw, &reply) != nil || reply.Data == nil || len(reply.Errors) != 0 {
		return errors.New("GitHub did not confirm the requested operation")
	}
	return nil
}

// CheckAccess verifies authentication without reading repository contents.
func (g FixGitHub) CheckAccess(ctx context.Context) error {
	var data struct{ Viewer struct{ ID string } }
	if err := g.graphql(ctx, `query CheckAccess { viewer { id } }`, nil, &data); err != nil {
		return err
	}
	if data.Viewer.ID == "" {
		return errors.New("GitHub did not confirm the signed-in user")
	}
	return nil
}

type gitHubRef struct {
	ID     string
	Name   string
	Target struct{ OID string }
}

// Inspect resolves both short names strictly under refs/heads.
func (g FixGitHub) Inspect(ctx context.Context, repo, base, branch string) (FixRefs, error) {
	if err := ValidateFixRepo(repo); err != nil {
		return FixRefs{}, err
	}
	if ValidateFixBase(base) != nil || base == branch || ValidateFixBase(branch) != nil {
		return FixRefs{}, errors.New("invalid GitHub branch selection")
	}
	const query = `query Inspect($owner: String!, $name: String!, $base: String!, $head: String!) {
		repository(owner: $owner, name: $name, followRenames: false) {
			id
			base: ref(qualifiedName: $base) { target { oid } }
			head: ref(qualifiedName: $head) { id target { oid } }
		}
	}`
	owner, name, _ := strings.Cut(repo, "/")
	vars := map[string]string{"owner": owner, "name": name, "base": "refs/heads/" + base, "head": "refs/heads/" + branch}
	var data struct {
		Repository struct {
			ID   string
			Base gitHubRef
			Head *gitHubRef
		}
	}
	// Only explicit null means absence. An omitted head must fail validation.
	data.Repository.Head = &gitHubRef{}
	if err := g.graphql(ctx, query, vars, &data); err != nil {
		return FixRefs{}, err
	}
	r := data.Repository
	if !gitHubID.MatchString(r.ID) || !validGitHubOID(r.Base.Target.OID) ||
		(r.Head != nil && (!validGitHubOID(r.Head.Target.OID) || !gitHubID.MatchString(r.Head.ID))) {
		return FixRefs{}, errors.New("cannot verify GitHub repository and branch tips")
	}
	refs := FixRefs{RepoID: r.ID, Base: r.Base.Target.OID}
	if r.Head != nil {
		refs.Head = r.Head.Target.OID
		refs.HeadID = r.Head.ID
	}
	return refs, nil
}

// CreateBranch uses createRef, which fails if the proposal ref already exists.
func (g FixGitHub) CreateBranch(ctx context.Context, repoID, branch, baseSHA string) (string, error) {
	if !gitHubID.MatchString(repoID) || !pinBranch.MatchString(branch) || !validGitHubOID(baseSHA) {
		return "", errors.New("invalid GitHub branch creation target")
	}
	const query = `mutation CreateBranch($repo: ID!, $name: String!, $base: GitObjectID!) {
		createRef(input: {repositoryId: $repo, name: $name, oid: $base}) {
			ref { id name target { oid } }
		}
	}`
	vars := map[string]string{"repo": repoID, "name": "refs/heads/" + branch, "base": baseSHA}
	var data struct{ CreateRef struct{ Ref gitHubRef } }
	if err := g.graphql(ctx, query, vars, &data); err != nil {
		return "", err
	}
	if ref := data.CreateRef.Ref; ref.Name != branch || ref.Target.OID != baseSHA || !gitHubID.MatchString(ref.ID) {
		return "", errors.New("cannot confirm the new GitHub branch")
	}
	return data.CreateRef.Ref.ID, nil
}

// Leave space for base64 expansion, query and metadata within the request cap.
const MaxFixPublishBytes = 1 << 20

// CommitPin replaces one reviewed file only if the proposal tip still matches.
func (g FixGitHub) CommitPin(ctx context.Context, refID, expectedSHA, path, updated string) (string, error) {
	if !gitHubID.MatchString(refID) || !validGitHubOID(expectedSHA) || !validFixPath(path) || updated == "" || len(updated) > MaxFixPublishBytes {
		return "", errors.New("invalid GitHub pin commit")
	}
	const query = `mutation CommitPin($ref: ID!, $expected: GitObjectID!, $path: String!, $contents: Base64String!) {
		createCommitOnBranch(input: {
			branch: {id: $ref}
			expectedHeadOid: $expected
			message: {headline: "Pin the container image by digest"}
			fileChanges: {additions: [{path: $path, contents: $contents}]}
		}) {
			commit { oid parents(first: 2) { nodes { oid } } }
		}
	}`
	vars := map[string]string{
		"ref": refID, "expected": expectedSHA,
		"path": path, "contents": base64.StdEncoding.EncodeToString([]byte(updated)),
	}
	return g.commitFiles(ctx, query, vars, expectedSHA)
}

func (g FixGitHub) CommitBatch(ctx context.Context, refID, expectedSHA string, files []PatchFile) (string, error) {
	bad := errors.New("invalid GitHub batch")
	if !gitHubID.MatchString(refID) || !validGitHubOID(expectedSHA) || len(files) < 2 || len(files) > 8 {
		return "", bad
	}
	vars := map[string]string{"ref": refID, "expected": expectedSHA}
	seen := map[string]bool{}
	var args, adds []string
	size := 0
	for i, f := range files {
		size += len(f.Updated)
		key := strings.ToLower(f.Path)
		if seen[key] || !validFixPath(f.Path) || !validFixDiff(f.Path, f.Diff) || f.Updated == "" || size > MaxFixPublishBytes {
			return "", bad
		}
		seen[key] = true
		k := fmt.Sprint(i)
		vars["path"+k] = f.Path
		vars["body"+k] = base64.StdEncoding.EncodeToString([]byte(f.Updated))
		args = append(args, "$path"+k+": String!, $body"+k+": Base64String!")
		adds = append(adds, "{path:$path"+k+", contents:$body"+k+"}")
	}
	query := "mutation Batch($ref:ID!, $expected:GitObjectID!, " + strings.Join(args, ",") + ") { createCommitOnBranch(input:{branch:{id:$ref}, expectedHeadOid:$expected, message:{headline:\"Apply reviewed container fixes\"}, fileChanges:{additions:[" + strings.Join(adds, ",") + "]}}){commit{oid parents(first:2){nodes{oid}}}}}"
	return g.commitFiles(ctx, query, vars, expectedSHA)
}

func (g FixGitHub) commitFiles(ctx context.Context, query string, vars map[string]string, expectedSHA string) (string, error) {
	var data struct {
		CreateCommitOnBranch struct {
			Commit struct {
				OID     string
				Parents struct{ Nodes []struct{ OID string } }
			}
		}
	}
	if err := g.graphql(ctx, query, vars, &data); err != nil {
		return "", err
	}
	commit := data.CreateCommitOnBranch.Commit
	if !validGitHubOID(commit.OID) || commit.OID == expectedSHA ||
		len(commit.Parents.Nodes) != 1 || commit.Parents.Nodes[0].OID != expectedSHA {
		return "", errors.New("cannot confirm the GitHub pin commit and parent")
	}
	return commit.OID, nil
}

// Draft checks both returned tips because createPullRequest accepts branch
// names, not expected OIDs. A mismatch can mean a draft was already created.
func (g FixGitHub) Draft(ctx context.Context, repoID, base, branch, baseSHA, headSHA string) (int, error) {
	if !gitHubID.MatchString(repoID) || ValidateFixBase(base) != nil || base == branch || !pinBranch.MatchString(branch) ||
		!validGitHubOID(baseSHA) || !validGitHubOID(headSHA) || baseSHA == headSHA {
		return 0, errors.New("invalid GitHub draft target")
	}
	const query = `mutation Draft($repo: ID!, $base: String!, $head: String!, $body: String!) {
		createPullRequest(input: {
			repositoryId: $repo, headRepositoryId: $repo
			baseRefName: $base, headRefName: $head
			draft: true, maintainerCanModify: false
			title: "Review container configuration fixes", body: $body
		}) {
			pullRequest { number isDraft baseRefName headRefName baseRefOid headRefOid }
		}
	}`
	vars := map[string]string{
		"repo": repoID, "base": base, "head": branch,
		"body": "OpenDevOps proposes reviewed container configuration fixes.\n\nReviewed base: `" + baseSHA + "`\n\nReviewed head: `" + headSHA + "`",
	}
	var data struct {
		CreatePullRequest struct {
			PullRequest struct {
				Number                   int
				IsDraft                  bool
				BaseRefName, HeadRefName string
				BaseRefOID, HeadRefOID   string
			}
		}
	}
	if err := g.graphql(ctx, query, vars, &data); err != nil {
		return 0, err
	}
	pr := data.CreatePullRequest.PullRequest
	if pr.Number <= 0 || !pr.IsDraft || pr.BaseRefName != base || pr.HeadRefName != branch || pr.BaseRefOID != baseSHA || pr.HeadRefOID != headSHA {
		return 0, errors.New("cannot confirm the GitHub draft and reviewed branch tips")
	}
	return pr.Number, nil
}

// Checks reads a single commit's aggregate status. This is not a merge gate.
func (g FixGitHub) Checks(ctx context.Context, repo, sha string) (string, error) {
	bad := errors.New("cannot verify GitHub check target")
	if ValidateFixRepo(repo) != nil || !validGitHubOID(sha) {
		return "", bad
	}
	owner, name, _ := strings.Cut(repo, "/")
	const query = `query Checks($owner:String!, $name:String!, $sha:GitObjectID!) {
repository(owner:$owner,name:$name){object(oid:$sha){... on Commit {oid statusCheckRollup{state}}}}}`
	var data struct {
		Repository struct {
			Object struct {
				OID               string
				StatusCheckRollup struct{ State string }
			}
		}
	}
	if err := g.graphql(ctx, query, map[string]string{"owner": owner, "name": name, "sha": sha}, &data); err != nil {
		return "", err
	}
	if data.Repository.Object.OID != sha {
		return "", bad
	}
	state := data.Repository.Object.StatusCheckRollup.State
	switch state {
	case "EXPECTED", "PENDING", "SUCCESS", "FAILURE", "ERROR":
		return state, nil
	}
	return "UNKNOWN", nil
}
