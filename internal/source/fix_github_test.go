package source

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	ghTestRepo   = "Team-1/hello.world"
	ghTestID     = "R_kgDOabc123"
	ghTestBranch = "opendevops/pin-0123456789abcdef0123456789abcdef"
	ghTestBase   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	ghTestHead   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	ghInspectReply = `{"data":{"repository":{"id":"` + ghTestID + `","base":{"target":{"oid":"` + ghTestBase + `"}},"head":null}}}`
	ghBranchReply  = `{"data":{"createRef":{"ref":{"id":"REF","name":"` + ghTestBranch + `","target":{"oid":"` + ghTestBase + `"}}}}}`
	ghCommitReply  = `{"data":{"createCommitOnBranch":{"commit":{"oid":"` + ghTestHead + `","parents":{"nodes":[{"oid":"` + ghTestBase + `"}]}}}}}`
	ghDraftReply   = `{"data":{"createPullRequest":{"pullRequest":{"number":42,"isDraft":true,"baseRefName":"main","headRefName":"` + ghTestBranch + `","baseRefOid":"` + ghTestBase + `","headRefOid":"` + ghTestHead + `"}}}}`
)

type fixRoundTrip func(*http.Request) (*http.Response, error)

func (f fixRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type fixGraphRequest struct {
	Query     string
	Variables map[string]string
}

func fakeFixGitHub(t *testing.T, reply string) (FixGitHub, *fixGraphRequest) {
	t.Helper()
	t.Setenv("GH_TOKEN", "test-token")
	var request fixGraphRequest
	transport := fixRoundTrip(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		if req.Method != "POST" || req.URL.String() != "https://api.github.com/graphql" ||
			req.Header.Get("Authorization") != "Bearer test-token" || req.Header.Get("Content-Type") != "application/json" {
			t.Fatal("unexpected GitHub destination, method or headers")
		}
		if deadline, ok := req.Context().Deadline(); !ok || time.Until(deadline) > 30*time.Second {
			t.Fatal("missing or excessive GitHub timeout")
		}
		if request.Query != "" || json.NewDecoder(req.Body).Decode(&request) != nil || request.Query == "" {
			t.Fatal("expected one GraphQL operation")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})
	return FixGitHub{transport: transport}, &request
}

func TestValidateFixRepo(t *testing.T) {
	for _, repo := range []string{ghTestRepo, "a/b", "Example/.github", "org/name_2-3"} {
		if err := ValidateFixRepo(repo); err != nil {
			t.Errorf("rejected %q: %v", repo, err)
		}
	}
	for _, repo := range []string{
		"", "/repo", "org/", "org/repo/extra", "org//repo", "https://github.com/org/repo",
		"git@github.com:org/repo", "org/repo.git", "org/.", "org/..", "org/repo?secret", "org/repo#ref",
		"org/hello%2Fworld", " org/repo", "org/repo\n", "a_b/repo", "-org/repo", "org-/repo", "a--b/c",
		"org/répo", strings.Repeat("x", 40) + "/repo", "org/" + strings.Repeat("x", 101),
	} {
		if err := ValidateFixRepo(repo); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("expected safe rejection for %q", repo)
		}
	}
}

func TestGitHubConnectionCheck(t *testing.T) {
	gh, req := fakeFixGitHub(t, `{"data":{"viewer":{"id":"U_test"}}}`)
	if err := gh.CheckAccess(t.Context()); err != nil || !strings.Contains(req.Query, "viewer { id }") || strings.Contains(req.Query, "mutation") || len(req.Variables) > 0 {
		t.Fatal("expected a read-only identity check")
	}
	for _, reply := range []string{`{"data":{"viewer":null}}`, `{"data":{"viewer":{"id":"U_test"}},"errors":[{"message":"private"}]}`} {
		gh, _ := fakeFixGitHub(t, reply)
		if err := gh.CheckAccess(t.Context()); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("unconfirmed viewer or leaked details")
		}
	}
}

func TestFixGitHubInspect(t *testing.T) {
	t.Setenv("GH_HOST", "example.invalid")
	for _, head := range []string{"", ghTestHead} {
		reply := ghInspectReply
		id := ""
		if head != "" {
			id = "REF"
			reply = strings.Replace(reply, "null", `{"id":"REF","target":{"oid":"`+head+`"}}`, 1)
		}
		gh, req := fakeFixGitHub(t, reply)
		got, err := gh.Inspect(t.Context(), ghTestRepo, "release/main", ghTestBranch)
		if err != nil || got != (FixRefs{RepoID: ghTestID, Base: ghTestBase, Head: head, HeadID: id}) {
			t.Fatalf("unexpected refs: %+v, %v", got, err)
		}
		v := req.Variables
		if !strings.HasPrefix(req.Query, "query ") || v["owner"] != "Team-1" || v["name"] != "hello.world" ||
			v["base"] != "refs/heads/release/main" || v["head"] != "refs/heads/"+ghTestBranch {
			t.Fatal("expected read-only qualified branch lookup")
		}
	}
	for _, reply := range []string{
		strings.Replace(ghInspectReply, `,"head":null`, "", 1),
		strings.Replace(ghInspectReply, `null`, `{"target":null}`, 1),
		strings.Replace(ghInspectReply, ghTestBase, "", 1),
		strings.Replace(ghInspectReply, ghTestID, "", 1),
		strings.Replace(ghInspectReply, ghTestBase, "private", 1),
	} {
		gh, _ := fakeFixGitHub(t, reply)
		if got, err := gh.Inspect(t.Context(), ghTestRepo, "main", ghTestBranch); got != (FixRefs{}) || err == nil {
			t.Fatal("accepted incomplete or malformed refs")
		}
	}
}

func TestFixGitHubCreateBranch(t *testing.T) {
	gh, req := fakeFixGitHub(t, ghBranchReply)
	if id, err := gh.CreateBranch(t.Context(), ghTestID, ghTestBranch, ghTestBase); err != nil || id != "REF" {
		t.Fatal(err)
	}
	v := req.Variables
	if !strings.Contains(req.Query, "createRef(") || strings.Contains(req.Query, "updateRef") ||
		v["repo"] != ghTestID || v["name"] != "refs/heads/"+ghTestBranch || v["base"] != ghTestBase {
		t.Fatal("expected create-only branch at the reviewed commit")
	}
	for _, reply := range []string{
		strings.Replace(ghBranchReply, ghTestBranch, "main", 1),
		strings.Replace(ghBranchReply, "REF", "", 1),
		strings.Replace(ghBranchReply, ghTestBase, ghTestHead, 1),
	} {
		gh, _ := fakeFixGitHub(t, reply)
		if _, err := gh.CreateBranch(t.Context(), ghTestID, ghTestBranch, ghTestBase); err == nil {
			t.Fatal("accepted a different ref or target")
		}
	}
}

func TestFixGitHubCommitPin(t *testing.T) {
	const path = "build/Dockerfile"
	updated := "# private\r\nFROM app@sha256:" + strings.Repeat("a", 64) + "\r\n"
	gh, req := fakeFixGitHub(t, ghCommitReply)
	got, err := gh.CommitPin(t.Context(), "REF", ghTestBase, path, updated)
	if err != nil || got != ghTestHead {
		t.Fatalf("unexpected commit: %q, %v", got, err)
	}
	v := req.Variables
	contents, err := base64.StdEncoding.DecodeString(v["contents"])
	if err != nil || string(contents) != updated || v["ref"] != "REF" || !strings.Contains(req.Query, "branch: {id: $ref}") ||
		v["expected"] != ghTestBase || v["path"] != path || !strings.Contains(req.Query, "createCommitOnBranch(") ||
		!strings.Contains(req.Query, "expectedHeadOid: $expected") || !strings.Contains(req.Query, "additions: [{path: $path, contents: $contents}]") ||
		strings.Contains(req.Query, "deletions") || strings.Contains(req.Query, "private") {
		t.Fatal("expected a conditional single-file commit preserving exact bytes")
	}
	for _, reply := range []string{
		strings.Replace(ghCommitReply, ghTestBase, ghTestHead, 1),
		strings.Replace(ghCommitReply, ghTestHead, ghTestBase, 1),
		strings.Replace(ghCommitReply, ghTestHead, "private", 1),
		strings.Replace(ghCommitReply, `"nodes":[`, `"nodes":[{"oid":"`+ghTestBase+`"},`, 1),
	} {
		gh, _ := fakeFixGitHub(t, reply)
		if got, err := gh.CommitPin(t.Context(), "REF", ghTestBase, path, updated); got != "" || err == nil {
			t.Fatal("accepted an unverified commit")
		}
	}
}

func TestFixGitHubDraft(t *testing.T) {
	gh, req := fakeFixGitHub(t, ghDraftReply)
	got, err := gh.Draft(t.Context(), ghTestID, "main", ghTestBranch, ghTestBase, ghTestHead)
	if err != nil || got != 42 {
		t.Fatalf("unexpected draft: %d, %v", got, err)
	}
	v := req.Variables
	if v["repo"] != ghTestID || v["base"] != "main" || v["head"] != ghTestBranch ||
		!strings.Contains(v["body"], ghTestBase) || !strings.Contains(v["body"], ghTestHead) ||
		!strings.Contains(req.Query, "createPullRequest(") || !strings.Contains(req.Query, "repositoryId: $repo") ||
		!strings.Contains(req.Query, "headRepositoryId: $repo") || !strings.Contains(req.Query, "draft: true") ||
		!strings.Contains(req.Query, "maintainerCanModify: false") {
		t.Fatal("expected a same-repository draft with reviewed commits")
	}
	for _, reply := range []string{
		strings.Replace(ghDraftReply, ghTestHead, ghTestBase, 1),
		strings.Replace(ghDraftReply, ghTestBase, ghTestHead, 1),
		strings.Replace(ghDraftReply, ghTestBranch, "other", 1),
		strings.Replace(ghDraftReply, "42", "0", 1),
		strings.Replace(ghDraftReply, "true", "false", 1),
	} {
		gh, _ := fakeFixGitHub(t, reply)
		if got, err := gh.Draft(t.Context(), ghTestID, "main", ghTestBranch, ghTestBase, ghTestHead); got != 0 || err == nil {
			t.Fatal("accepted an unverified draft")
		}
	}
}

func TestFixGitHubRejectsBeforeIO(t *testing.T) {
	gh := FixGitHub{transport: fixRoundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected GitHub request")
		return nil, nil
	})}
	t.Setenv("GITHUB_TOKEN", "private-fallback")
	for _, token := range []string{"", " ", "private\r\nother"} {
		t.Setenv("GH_TOKEN", token)
		if _, err := gh.Inspect(t.Context(), ghTestRepo, "main", ghTestBranch); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("expected safe rejection without explicit GH_TOKEN")
		}
	}
	t.Setenv("GH_TOKEN", "test-token")
	for _, branch := range []string{"main", "refs/heads/" + ghTestBranch, ghTestBranch + "a", ghTestBranch[:len(ghTestBranch)-1], strings.ToUpper(ghTestBranch)} {
		if _, err := gh.CreateBranch(t.Context(), ghTestID, branch, ghTestBase); err == nil {
			t.Fatal("accepted invalid branch name")
		}
	}
	for _, ref := range []string{"", "invalid id", "\n"} {
		if _, err := gh.CommitPin(t.Context(), ref, ghTestBase, "Dockerfile", "updated"); err == nil {
			t.Fatal("accepted invalid commit target")
		}
	}
	if _, err := gh.Draft(t.Context(), ghTestID, ghTestBranch, ghTestBranch, ghTestBase, ghTestHead); err == nil {
		t.Fatal("accepted a draft against itself")
	}
	if _, err := gh.CommitPin(t.Context(), "REF", ghTestBase, "Dockerfile", strings.Repeat("x", limit)); err == nil {
		t.Fatal("accepted oversized encoded request")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := gh.CreateBranch(ctx, ghTestID, ghTestBranch, ghTestBase); !errors.Is(err, context.Canceled) {
		t.Fatal("expected cancellation")
	}
}

func TestFixGitHubResponseLimitsAndErrors(t *testing.T) {
	t.Setenv("GH_TOKEN", "private-token")
	atLimit := ghBranchReply + strings.Repeat(" ", limit-len(ghBranchReply))
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"at limit", 200, atLimit},
		{"overflow", 200, atLimit + " "},
		{"trailing data", 200, ghBranchReply + " private"},
		{"partial data", 200, `{"errors":[{"message":"private"}],` + ghBranchReply[1:]},
		{"redirect", 307, ghBranchReply},
		{"forbidden", 403, "private"},
		{"transport", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			gh := FixGitHub{transport: fixRoundTrip(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				calls++
				if tc.code == 0 {
					return nil, errors.New("private-token")
				}
				return &http.Response{
					StatusCode: tc.code,
					Header:     http.Header{"Location": {"https://example.invalid/private"}},
					Body:       io.NopCloser(strings.NewReader(tc.body)),
				}, nil
			})}
			_, err := gh.CreateBranch(t.Context(), ghTestID, ghTestBranch, ghTestBase)
			if calls != 1 || (err == nil) != (tc.name == "at limit") || (err != nil && strings.Contains(err.Error(), "private")) {
				t.Fatal("unexpected retry, redirect, response acceptance or error disclosure")
			}
		})
	}
}
