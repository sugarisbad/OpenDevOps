package analysis

import (
	"strings"
	"testing"
)

const testPinDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestValidatePin(t *testing.T) {
	for _, path := range []string{"Dockerfile", "apps/api_v2/Dockerfile.dev", ".build/web-1.Dockerfile"} {
		if err := ValidatePin(path, 1, testPinDigest); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
	reject := func(path string, line int, digest string) {
		t.Helper()
		if ValidatePin(path, line, digest) == nil {
			t.Errorf("accepted path %q, line %d, digest %q", path, line, digest)
		}
		if updated, diff, err := PinImage(path, line, digest, "FROM app:latest"); err == nil || updated != "" || diff != "" {
			t.Errorf("invalid input produced proposal: %q, %q, %v", updated, diff, err)
		}
	}
	for _, path := range []string{
		"", "/Dockerfile", "C:/Dockerfile", `..\Dockerfile`, "./Dockerfile", "src/../Dockerfile",
		"src//Dockerfile", "Dockerfile/", "foo./Dockerfile", "-x/Dockerfile", "src/-app.Dockerfile",
		".git/Dockerfile", "src/.GiT/Dockerfile", "con/Dockerfile", "aux.Dockerfile", "NUL.txt/Dockerfile",
		"foo bar/Dockerfile", "é/Dockerfile", "foo:\t/Dockerfile", "a\x00/Dockerfile", "a\n+++ b/Dockerfile",
		"*/Dockerfile", "a?/Dockerfile", "[ab]/Dockerfile", ":(glob)Dockerfile", "foo;echo/Dockerfile",
		"Containerfile", "build.yaml", "DockerfileX", "Dockerfile.", ".Dockerfile", "x.Dockerfile.txt",
	} {
		reject(path, 1, testPinDigest)
	}
	for _, line := range []int{0, -1} {
		reject("Dockerfile", line, testPinDigest)
	}
	for _, digest := range []string{
		"", testPinDigest[7:], strings.ToUpper(testPinDigest), "sha256:" + strings.Repeat("A", 64),
		"sha512:" + testPinDigest[7:], testPinDigest[:70], testPinDigest + "0", testPinDigest[:70] + "g",
		" " + testPinDigest, testPinDigest + "\n", testPinDigest + "\n+RUN echo injected",
	} {
		reject("Dockerfile", 1, digest)
	}
}

func TestPinImageSelectedLineOnly(t *testing.T) {
	const path = "service/Dockerfile.dev"
	const prefix = "FROM alpine:latest AS first\r\nENV PRIVATE=hidden-value\n"
	const suffix = "RUN echo hidden-value\r\nFROM alpine:latest AS last"
	const old = "\tFrOm  --platform=linux/arm/v7\tregistry.example:5000/org/a__b-c:latest  aS Stage_2\t\r\n"
	const pinned = "\tFrOm  --platform=linux/arm/v7\tregistry.example:5000/org/a__b-c@" + testPinDigest + "  aS Stage_2\t\r\n"
	const header = "diff --git a/service/Dockerfile.dev b/service/Dockerfile.dev\n" +
		"--- a/service/Dockerfile.dev\n+++ b/service/Dockerfile.dev\n@@ -3 +3 @@\n"
	updated, diff, err := PinImage(path, 3, testPinDigest, prefix+old+suffix)
	if err != nil {
		t.Fatal(err)
	}
	if updated != prefix+pinned+suffix || diff != header+"-"+old+"+"+pinned {
		t.Fatalf("unexpected edit or context: %q, %q", updated, diff)
	}
	before, err := Review(header + "-" + pinned + "+" + old)
	if err != nil || len(before) != 1 || before[0].ID != "IMG001" || before[0].File != path || before[0].Line != 3 {
		t.Fatalf("original finding: %+v, %v", before, err)
	}
	if after, err := Review(diff); err != nil || len(after) != 0 {
		t.Fatalf("review after pin: %+v, %v", after, err)
	}
	if _, _, err := PinImage(path, 3, testPinDigest, updated); err == nil {
		t.Fatal("accepted a second pin on the same line")
	}
}

func TestPinImageEndings(t *testing.T) {
	const marker = "\n\\ No newline at end of file\n"
	const header = "diff --git a/Dockerfile b/Dockerfile\n--- a/Dockerfile\n+++ b/Dockerfile\n@@ -1 +1 @@\n"
	for _, tc := range []struct{ old, pinned, ending, patchEnding string }{
		{"FROM alpine:latest", "FROM alpine@" + testPinDigest, "\n", "\n"},
		{"from app:latest as base", "from app@" + testPinDigest + " as base", "\r\n", "\r\n"},
		{"FROM --platform=linux/amd64 ghcr.io/team/app:latest", "FROM --platform=linux/amd64 ghcr.io/team/app@" + testPinDigest, "", marker},
	} {
		updated, diff, err := PinImage("Dockerfile", 1, testPinDigest, tc.old+tc.ending)
		want := header + "-" + tc.old + tc.patchEnding + "+" + tc.pinned + tc.patchEnding
		if err != nil || updated != tc.pinned+tc.ending || diff != want {
			t.Errorf("ending %q: %q, %q, %v", tc.ending, updated, diff, err)
		}
	}
}

func TestPinImageRejectsAmbiguousInstructions(t *testing.T) {
	reject := func(original string, line int) {
		t.Helper()
		updated, diff, err := PinImage("api.Dockerfile", line, testPinDigest, original)
		if err == nil || updated != "" || diff != "" || strings.Contains(err.Error(), "hidden-value") {
			t.Errorf("line %d of %q: %q, %q, %v", line, original, updated, diff, err)
		}
	}
	for _, text := range []string{
		"", "# FROM a:latest", "image: a:latest", "RUN echo FROM a:latest", "FROM a",
		"FROM a:Latest", "FROM a:1", "FROM a:latest@" + testPinDigest, "FROM a:b:latest",
		"FROM --platform=linux/amd64 --platform=linux/arm64 a:latest", "FROM --platform= a:latest",
		"FROM --platform=linux/amd64/.. a:latest", "FROM --platform=linux/_ a:latest",
		"FROM --platform=$TARGETPLATFORM a:latest", "FROM --foo=x a:latest", `FROM "a:latest"`,
		"FROM ${IMAGE}:latest", "FROM $IMAGE:latest", "FROM app:latest # hidden-value",
		"FROM a:latest AS", "FROM a:latest AS 2", "FROM a:latest AS $name", "FROM a:latest AS x AS y",
		"FROM a:latest b:latest", "FROM a:latest; echo hidden-value", "FROM a:latest\rRUN echo hidden-value",
		"FROM user:hidden-value@host/app:latest", "FROM https://host/app:latest", "FROM host:0/app:latest",
		"FROM host:65536/app:latest", "FROM host:abc/app:latest", "FROM host:123:4/app:latest",
		"FROM host//app:latest", "FROM host/../app:latest", "FROM /app:latest", "FROM -app:latest",
		"FROM Foo:latest", "FROM a:latest \\\n AS b", "FROM a:latest `\n AS b",
		"FROM a:latest\n\x00", "FROM a:latest\n\xff", "FROM a:latest\x1b[0m",
	} {
		reject(text, 1)
	}
	reject("FROM a:latest\n", 2)
	reject("FROM a:latest", 1000000)
	reject("RUN echo \\\r\nFROM a:latest", 2)
	reject("RUN echo \\ \t\n# comment\n\nFROM a:latest", 4)
	reject("# escape=`\nRUN echo `\nFROM a:latest", 3)
	reject("RUN <<'EOF'\nFROM a:latest\nEOF\n", 2)
	reject("COPY <<-EOF /file\nhidden-value\nFROM a:latest\nEOF\n", 3)
	reject("RUN <\\\n<EOF\nFROM a:latest\nEOF", 3)
}
