package agentwire

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var ErrRefused = errors.New("runner request refused or expired")

type Client struct {
	Targets         []Target
	Probe           func(context.Context, Target) string
	used            map[string]bool
	Input           *Snapshot
	HTTP            *http.Client
	Origin, Project string
	Key             ed25519.PrivateKey
	last            int64
}

func (c *Client) Device() string { return hex.EncodeToString(c.Key.Public().(ed25519.PublicKey)) }
func (c *Client) request(ctx context.Context, p Packet, code string) (Response, error) {
	var response Response
	p.Device = c.Device()
	p.Stamp = max(time.Now().UnixMilli(), c.last+1)
	c.last = p.Stamp
	if code != "" {
		d := sha256.Sum256([]byte(code))
		p.Digest = hex.EncodeToString(d[:])
	}
	data, _ := json.Marshal(Request{Packet: p, Token: code, Signature: hex.EncodeToString(ed25519.Sign(c.Key, p.Bytes()))})
	req, e := http.NewRequestWithContext(ctx, "POST", c.Origin+"/console/api", bytes.NewReader(data))
	if e != nil {
		return response, e
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", c.Origin)
	req.Header.Set("X-Console", "1")
	res, e := c.HTTP.Do(req)
	if e != nil {
		return response, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return response, ErrRefused
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 4097))
	if e != nil || len(b) > 4096 || json.Unmarshal(b, &response) != nil || len(response.Project) != 36 || c.Project != "" && c.Project != response.Project {
		return Response{}, ErrRefused
	}
	return response, nil
}
func (c *Client) Enroll(ctx context.Context, code string) error {
	res, e := c.request(ctx, Packet{Op: "enroll"}, code)
	if e != nil {
		return e
	}
	c.Project = res.Project
	return nil
}
func (c *Client) Once(ctx context.Context, memory bool) (bool, error) {
	var inventory string
	if c.Probe != nil {
		b, _ := json.Marshal(c.Targets)
		inventory = string(b)
		if _, ok := Inventory(inventory); !ok || inventory == "" {
			return false, ErrRefused
		}
	}
	r, e := c.request(ctx, Packet{Op: "poll", Result: inventory}, "")
	if e != nil || r.Job == nil {
		return false, e
	}
	j := r.Job
	p := j.Plan
	now := time.Now().Unix()
	if p.Project != c.Project || p.Device != c.Device() || p.Owner == "" || p.Reviewer == "" || p.Owner == p.Reviewer || p.Digest() != j.Digest || j.State != "running" || j.Deadline <= now || j.Deadline > p.Until || p.Until > now+360 {
		return false, ErrRefused
	}
	if c.Probe != nil {
		if !IsWatch(p.Kind) || p.Alias == "" || p.Alias != Allowed(c.Targets, p.Input, p.Kind) || c.used[j.Digest] || len(c.used) >= 512 {
			return false, ErrRefused
		}
		if c.used == nil {
			c.used = map[string]bool{}
		}
		c.used[j.Digest] = true
		ctx, stop := context.WithDeadline(ctx, time.Unix(j.Deadline, 0))
		defer stop()
		result := c.Probe(ctx, Target{Alias: p.Alias, ID: p.Input})
		if !WatchResult(p.Kind, result) {
			return false, ErrRefused
		}
		_, e = c.request(ctx, Packet{Op: "complete", Digest: j.Digest, Result: result}, "")
		return e == nil, e
	}
	if c.Input != nil {
		if c.Input.kind != p.Kind || c.Input.hash != p.Input {
			return false, ErrRefused
		}
		ctx, stop := context.WithDeadline(ctx, time.Unix(j.Deadline, 0))
		defer stop()
		_, e = c.request(ctx, Packet{Op: "complete", Digest: j.Digest, Result: c.Input.report}, "")
		return e == nil, e
	}
	if p.Input != "" {
		return false, ErrRefused
	}
	var result string
	switch p.Kind {
	case "platform":
		result = runtime.GOOS + "/" + runtime.GOARCH
	case "memory":
		if !memory || runtime.GOOS != "linux" {
			return false, ErrRefused
		}
		b, e := os.ReadFile("/proc/meminfo")
		if e != nil {
			return false, e
		}
		var total, available int64 = -1, -1
		for _, l := range strings.Split(string(b), "\n") {
			f := strings.Fields(l)
			if len(f) != 3 || f[2] != "kB" {
				continue
			}
			n, e := strconv.ParseInt(f[1], 10, 52)
			if e != nil {
				continue
			}
			switch f[0] {
			case "MemTotal:":
				total = n
			case "MemAvailable:":
				available = n
			}
		}
		if available < 0 || total < 1 || available > total {
			return false, ErrRefused
		}
		result = strconv.FormatInt(100*available/total, 10) + "% available"
	default:
		return false, ErrRefused
	}
	ctx, stop := context.WithDeadline(ctx, time.Unix(j.Deadline, 0))
	defer stop()
	_, e = c.request(ctx, Packet{Op: "complete", Digest: j.Digest, Result: result}, "")
	return e == nil, e
}
