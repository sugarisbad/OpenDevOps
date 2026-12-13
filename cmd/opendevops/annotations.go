package main

import (
	"fmt"
	"io"
	"io/fs"
	"strings"
	"unicode"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

// Actions decodes commas and colons only in command properties, not the message.
var annotationData = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
var annotationDelimiters = strings.NewReplacer(":", "%3A", ",", "%2C")

func annotationProperty(s string) string {
	return annotationDelimiters.Replace(annotationData.Replace(s))
}

func annotationPath(file string) string {
	file = strings.TrimPrefix(strings.ReplaceAll(file, `\`, "/"), "./")
	// Check both Unix and Windows paths regardless of the runner's OS.
	if !fs.ValidPath(file) || file == "." || strings.IndexFunc(file, unicode.IsControl) >= 0 {
		return ""
	}
	if len(file) >= 2 && file[1] == ':' && unicode.IsLetter(rune(file[0])) {
		return ""
	}
	return file
}

func writeAnnotations(out io.Writer, findings []analysis.Finding) error {
	for _, f := range findings {
		location := ""
		if file := annotationPath(f.File); file != "" {
			location = "file=" + annotationProperty(file) + ","
			if f.Line > 0 {
				location += fmt.Sprintf("line=%d,", f.Line)
			}
		}
		title := annotationProperty(f.ID + " " + f.Issue)
		if _, err := fmt.Fprintf(out, "::warning %stitle=%s::%s\n", location, title, annotationData.Replace(f.Action)); err != nil {
			return err
		}
	}
	return nil
}
