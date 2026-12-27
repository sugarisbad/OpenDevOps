// od-submit only forwards a local snapshot with an explicit one-use grant.
// No remote command channel, callbacks, config files or persistent credentials.
package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"golang.org/x/term"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func memory(raw string) string {
	var rows []string
	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(line, "MemTotal:") || strings.HasPrefix(line, "MemAvailable:") {
			rows = append(rows, line)
		}
	}
	if len(rows) != 2 {
		return ""
	}
	return strings.Join(rows, "\n")
}
func main() {
	if len(os.Args) < 2 || !term.IsTerminal(0) {
		fmt.Fprintln(os.Stderr, "od-submit memory | od-submit [ci|terraform|opentofu|compose|ansible|disk|service] SANITIZED_FILE")
		os.Exit(2)
	}
	kind := os.Args[1]
	var b []byte
	if kind == "memory" && len(os.Args) == 2 {
		data, _ := os.ReadFile("/proc/meminfo")
		b = []byte(memory(string(data)))
	} else if len(os.Args) == 3 {
		switch kind {
		case "service", "disk", "ci", "terraform", "opentofu", "compose", "ansible":
			st, e := os.Lstat(os.Args[2])
			if e == nil && st.Mode().IsRegular() && st.Size() <= 16384 {
				f, e := os.Open(os.Args[2])
				if e == nil {
					defer f.Close()
					b, e = io.ReadAll(io.LimitReader(f, 16385))
					if e != nil {
						b = nil
					}
				}
			}
		}
	}
	if len(b) == 0 || len(b) > 16384 {
		fmt.Fprintln(os.Stderr, "Unsupported or unavailable input")
		os.Exit(2)
	}
	fmt.Printf("Send %s, %d bytes, SHA256 %x to app.opsmith.ru. Entire snapshot is transmitted. Only use sanitized files. Enter one-time ticket to approve: ", kind, len(b), sha256.Sum256(b))
	key, e := term.ReadPassword(0)
	fmt.Println()
	if e != nil || len(key) != 64 {
		os.Exit(2)
	}
	if !send(&http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, "https://app.opsmith.ru", kind, string(b), string(key)) {
		fmt.Fprintln(os.Stderr, "Not confirmed. Check project activity before retrying.")
		os.Exit(1)
	}
	fmt.Println("Report accepted.")
}
func send(c *http.Client, origin, kind, raw, key string) bool {
	b, _ := json.Marshal(map[string]string{"op": "submit", "kind": kind, "snapshot": raw, "token": key})
	r, e := http.NewRequest("POST", origin+"/console/api", bytes.NewReader(b))
	if e != nil {
		return false
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", origin)
	r.Header.Set("X-Console", "1")
	resp, e := c.Do(r)
	if e != nil {
		return false
	}
	defer resp.Body.Close()
	result, e := io.ReadAll(io.LimitReader(resp.Body, 4))
	return e == nil && resp.StatusCode == 200 && string(result) == "{}"
}
