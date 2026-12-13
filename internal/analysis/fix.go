package analysis

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	pinPathPart = regexp.MustCompile(`^[a-zA-Z0-9_.][a-zA-Z0-9_.-]*$`)
	pinDevice   = regexp.MustCompile(`(?i)^(?:con|prn|aux|nul|com[0-9]|lpt[0-9])(?:\.|$)`)
	pinFilename = regexp.MustCompile(`(?i)^(?:dockerfile(?:\.[a-z0-9_][a-z0-9_.-]*)?|[a-z0-9_][a-z0-9_.-]*\.dockerfile)$`)
	pinDigest   = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// ValidatePin checks the literal repository path and pin inputs before any file access.
func ValidatePin(path string, line int, digest string) error {
	for part := range strings.SplitSeq(path, "/") {
		if !pinPathPart.MatchString(part) || strings.HasSuffix(part, ".") ||
			strings.Contains(part, "..") || strings.EqualFold(part, ".git") || pinDevice.MatchString(part) {
			return errors.New("expected a simple repository-relative Dockerfile path")
		}
	}
	if !pinFilename.MatchString(path[strings.LastIndexByte(path, '/')+1:]) {
		return errors.New("expected Dockerfile, Dockerfile.suffix or prefix.Dockerfile")
	}
	if line < 1 {
		return errors.New("expected a positive Dockerfile line number")
	}
	if !pinDigest.MatchString(digest) {
		return errors.New("expected sha256: followed by 64 lowercase hexadecimal digits")
	}
	return nil
}

// Only literal, single-line instructions are supported. Keep the tag case
// sensitive: Docker tags can differ by case even though IMG001 ignores case.
const (
	pinPlatform = `[a-z0-9]+/[a-z0-9]+(?:_[a-z0-9]+)*(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)?`
	pinNamePart = `[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*`
	pinHostPart = `[a-z0-9](?:[a-z0-9-]*[a-z0-9])?`
)

var (
	pinFrom = regexp.MustCompile(`^[ \t]*(?i:FROM)[ \t]+(?:--platform=` + pinPlatform + `[ \t]+)?` +
		`([a-z0-9._:/-]+):latest(?:[ \t]+[Aa][Ss][ \t]+[a-zA-Z][a-zA-Z0-9_.-]*)?[ \t]*$`)
	pinHost = regexp.MustCompile(`^` + pinHostPart + `(?:\.` + pinHostPart + `)*$`)
	pinName = regexp.MustCompile(`^` + pinNamePart + `(?:/` + pinNamePart + `)*$`)
)

func validPinImage(image string) bool {
	if len(image) > 255 {
		return false
	}
	first, rest, slash := strings.Cut(image, "/")
	if slash && strings.ContainsAny(first, ".:") {
		host, port, hasPort := strings.Cut(first, ":")
		if !pinHost.MatchString(host) {
			return false
		}
		if hasPort {
			n, err := strconv.ParseUint(port, 10, 16)
			if err != nil || n == 0 {
				return false
			}
		}
		image = rest
	}
	return pinName.MatchString(image)
}

// PinImage proposes a one-line replacement and a zero-context Git patch.
// The original bytes outside the selected tag never enter the patch as context.
func PinImage(path string, line int, digest, original string) (updated, diff string, err error) {
	if err := ValidatePin(path, line, digest); err != nil {
		return "", "", err
	}
	if !utf8.ValidString(original) || strings.ContainsRune(original, 0) {
		return "", "", errors.New("expected a UTF-8 Dockerfile without NUL bytes")
	}
	start, raw, err := pinLine(original, line)
	if err != nil {
		return "", "", err
	}
	text := strings.TrimSuffix(strings.TrimSuffix(raw, "\r\n"), "\n")
	m := pinFrom.FindStringSubmatchIndex(text)
	if m == nil || !validPinImage(text[m[2]:m[3]]) {
		return "", "", errors.New("expected a single literal FROM image:latest instruction")
	}
	tag := m[3]
	pinned := raw[:tag] + "@" + digest + raw[tag+len(":latest"):]

	// Review examines additions only. Reverse the hunk to check the
	// original at the same path and line, without exposing other lines.
	before, err := Review(pinDiff(path, line, pinned, raw))
	if err != nil || len(before) != 1 || before[0].ID != "IMG001" || before[0].File != path || before[0].Line != line {
		return "", "", errors.New("expected IMG001 at the selected Dockerfile line")
	}
	diff = pinDiff(path, line, raw, pinned)
	after, err := Review(diff)
	if err != nil || len(after) != 0 {
		return "", "", errors.New("image pin did not pass review")
	}
	return original[:start] + pinned + original[start+len(raw):], diff, nil
}

func pinLine(original string, line int) (int, string, error) {
	start, number := 0, 1
	for raw := range strings.SplitAfterSeq(original, "\n") {
		if number == line {
			return start, raw, nil
		}
		// A physical FROM may be data in a previous instruction. Fail closed
		// rather than interpreting either Docker escape mode or heredoc bodies.
		previous := strings.TrimSpace(raw)
		if !strings.HasPrefix(previous, "#") && (strings.Contains(previous, "<<") ||
			strings.HasSuffix(previous, `\`) || strings.HasSuffix(previous, "`")) {
			return 0, "", errors.New("cannot establish a standalone FROM after a continuation or heredoc")
		}
		start += len(raw)
		number++
	}
	return 0, "", errors.New("line is outside the Dockerfile")
}

func pinDiff(path string, line int, old, new string) string {
	if !strings.HasSuffix(old, "\n") {
		const marker = "\n\\ No newline at end of file\n"
		old += marker
		new += marker
	}
	return fmt.Sprintf("diff --git a/%[1]s b/%[1]s\n--- a/%[1]s\n+++ b/%[1]s\n@@ -%[2]d +%[2]d @@\n-%[3]s+%[4]s", path, line, old, new)
}
