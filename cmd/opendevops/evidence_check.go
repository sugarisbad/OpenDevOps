package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"io"
	"strings"
)

func runEvidenceCheck(ctx context.Context, kind string, args []string, in io.Reader, out, stderr io.Writer) int {
	fs := flag.NewFlagSet(kind, flag.ContinueOnError)
	fs.SetOutput(stderr)
	var target, folder, id, repo, digest, deploy, runtime, osName, arch, variant string
	var live bool
	var project, cluster, domain, bucket, root string
	if kind == "selectel-check" {
		fs.StringVar(&project, "project", "", "MKS project UUID")
		fs.StringVar(&cluster, "cluster", "", "MKS cluster UUID")
		fs.StringVar(&domain, "domain", "", "expected regional S3 API domain")
		fs.StringVar(&bucket, "bucket", "", "expected S3 bucket")
		fs.StringVar(&root, "url", "", "bucket root without credentials")
	}
	if kind == "yc-check" {
		fs.StringVar(&target, "kind", "", "service-account, lockbox, postgresql or metric")
		fs.StringVar(&folder, "folder", "", "expected folder ID")
		fs.StringVar(&id, "id", "", "resource ID or exact metric name")
	}
	if kind == "image-check" {
		fs.BoolVar(&live, "run", false, "anonymous registry read")
		fs.StringVar(&repo, "repository", "", "registry/repository")
		fs.StringVar(&digest, "ci", "", "CI digest")
		fs.StringVar(&deploy, "deployment", "", "pinned Deployment image")
		fs.StringVar(&runtime, "runtime", "", "running imageID")
		fs.StringVar(&osName, "os", "linux", "target OS")
		fs.StringVar(&arch, "arch", "", "target architecture")
		fs.StringVar(&variant, "variant", "", "target variant")
	}
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	approve := func(scope string) bool {
		fmt.Fprintf(stderr, "Read %s %q? Type yes: ", kind, scope)
		line, err := bufio.NewReader(io.LimitReader(in, 16)).ReadString('\n')
		return err == nil && strings.TrimSpace(line) == "yes"
	}
	emit := func(report any, err error, ok bool) int {
		if err != nil {
			fmt.Fprintln(stderr, "Invalid evidence, unsupported scope or cancelled request")
			return 2
		}
		if json.NewEncoder(out).Encode(report) != nil {
			return 2
		}
		if !ok {
			return 1
		}
		return 0
	}
	if kind == "selectel-check" {
		if project != "" && cluster != "" && fs.NFlag() == 2 {
			state, e := source.SelectelProject(ctx, project, cluster, approve, nil)
			return emit(map[string]string{"mks": state}, e, state == "matched")
		}
		if domain == "" || bucket == "" || root == "" || fs.NFlag() != 3 {
			return 2
		}
		state := source.SelectelBucket(domain, bucket, root)
		return emit(map[string]string{"bucket_scope": state}, nil, state == "virtual_hosted" || state == "path_style")
	}
	if kind == "yc-check" {
		r, e := source.YCMetadata(ctx, target, folder, id, approve)
		return emit(r, e, r.Access == "readable" && (r.Status == "present" || r.Status == "ACTIVE" || r.Status == "RUNNING" && r.Health == "ALIVE"))
	}
	if live {
		b, _ := json.Marshal(analysis.ImageSample{Repository: repo, CI: digest, Deployment: deploy, Runtime: runtime, OS: osName, Architecture: arch, Variant: variant})
		r, e := source.RegistryCheck(ctx, b, approve)
		return emit(r, e, r.Matched())
	}
	if fs.NFlag() != 0 {
		return 2
	}
	b, e := io.ReadAll(io.LimitReader(in, 2097153))
	if e != nil {
		return 2
	}
	if kind == "vkcs-check" {
		r, e := analysis.CheckVKPlan(b)
		return emit(r, e, !r.Blocked)
	}
	r, e := source.RegistryCheck(ctx, b, nil)
	return emit(r, e, r.Matched())
}
