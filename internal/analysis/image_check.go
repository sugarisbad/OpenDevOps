package analysis

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type ImageSample struct {
	Repository, CI, Deployment, Runtime, OS, Architecture, Variant, Manifest string
}
type ImageReport struct {
	Registry   string `json:"registry"`
	Deployment string `json:"deployment"`
	Runtime    string `json:"runtime"`
	Platform   string `json:"platform"`
}

var ociRepo = regexp.MustCompile("^[a-z0-9]+([._-][a-z0-9]+)*(/[a-z0-9]+([._-][a-z0-9]+)*)+$")
var ociPart = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{0,31}$")

func ParseImageSample(raw []byte) (ImageSample, error) {
	var s ImageSample
	if !uniqueInput(raw) || json.Unmarshal(raw, &s) != nil || len(s.Repository) > 255 || !ociRepo.MatchString(s.Repository) || !pinDigest.MatchString(s.CI) || !ociPart.MatchString(s.OS) || !ociPart.MatchString(s.Architecture) || s.Variant != "" && !ociPart.MatchString(s.Variant) {
		return ImageSample{}, invalidEvidence
	}
	return s, nil
}

func (r ImageReport) Matched() bool {
	return r.Registry == "matched" && r.Runtime == "matched" && r.Deployment == "matched" && r.Platform == "matched"
}

func imageState(repo, ref, digest string) string {
	ref = strings.TrimPrefix(ref, "docker-pullable://")
	path, id, ok := strings.Cut(ref, "@")
	if !ok || !pinDigest.MatchString(id) {
		return "unknown"
	}
	if path != repo || id != digest {
		return "mismatch"
	}
	return "matched"
}

// Check the exact bytes of an OCI index before trusting descriptors.
// Bare runtime IDs may identify image configs rather than manifests.
func CheckImage(s ImageSample) ImageReport {
	r := ImageReport{Registry: "unknown", Deployment: imageState(s.Repository, s.Deployment, s.CI), Runtime: "unknown", Platform: "unknown"}
	raw := []byte(s.Manifest)
	if len(raw) == 0 {
		return r
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) != s.CI {
		r.Registry = "digest_mismatch"
		return r
	}
	var doc struct {
		SchemaVersion int
		MediaType     string
		Manifests     []struct {
			Digest, MediaType string
			Size              int64
			Platform          struct{ OS, Architecture, Variant string }
		}
	}
	if !uniqueInput(raw) || json.Unmarshal(raw, &doc) != nil || doc.SchemaVersion != 2 {
		return r
	}
	const single = "application/vnd.oci.image.manifest.v1+json"
	const docker = "application/vnd.docker.distribution.manifest.v2+json"
	switch doc.MediaType {
	case single, docker:
		r.Registry = "matched"
		r.Runtime = imageState(s.Repository, s.Runtime, s.CI)
		return r
	case "application/vnd.oci.image.index.v1+json", "application/vnd.docker.distribution.manifest.list.v2+json":
	default:
		return r
	}
	if len(doc.Manifests) == 0 || len(doc.Manifests) > 256 {
		return r
	}
	r.Registry = "matched"
	var digest string
	for _, v := range doc.Manifests {
		p := v.Platform
		if p.OS != s.OS || p.Architecture != s.Architecture || p.Variant != s.Variant {
			continue
		}
		if digest != "" {
			r.Platform = "ambiguous"
			return r
		}
		if v.Size <= 0 || !pinDigest.MatchString(v.Digest) || v.MediaType != single && v.MediaType != docker {
			return r
		}
		digest = v.Digest
	}
	if digest == "" {
		r.Platform = "not_found"
		return r
	}
	r.Platform = "matched"
	r.Runtime = imageState(s.Repository, s.Runtime, digest)
	return r
}
