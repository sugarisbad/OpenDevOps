// Package mcp serves a fixed set of checks over newline-delimited JSON-RPC.
package mcp

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"unicode/utf8"
)

type Tool struct {
	Name, Description string
	Checks            []string
}

// Handler enforces the caller's scopes and budgets and returns JSON text.
type Handler func(context.Context, string, []string) (string, error)

const (
	fresh = iota
	negotiated
	ready
)

type server struct {
	ctx     context.Context
	out     io.Writer
	version string
	tools   []Tool
	call    Handler
	state   int
	used    map[any]bool

	// Only the dispatcher mutates these fields or writes to out. A nil done
	// disables the completion case; a nil ID discards a cancelled result.
	done   <-chan object
	id     any
	cancel context.CancelFunc
}

// Serve runs one stdio session. EOF drains an active call. Early shutdown
// starts closing a closable input to unblock the reader.
func Serve(ctx context.Context, in io.Reader, out io.Writer, version string, tools []Tool, call Handler) error {
	ctx, stop := context.WithCancel(ctx)
	s := server{ctx: ctx, out: out, version: version, tools: tools, call: call, used: map[any]bool{}}
	frames := make(chan frame)
	defer func() {
		stop()
		if closer, ok := in.(io.Closer); ok && frames != nil {
			// Console Close can itself wait for a pending read on Windows.
			go closer.Close()
		}
	}()
	go readFrames(ctx, in, frames)
	for frames != nil || s.done != nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case f := <-frames:
			if f.err == io.EOF {
				frames = nil
				continue
			}
			if f.err != nil {
				return f.err
			}
			if err := s.dispatch(f.line); err != nil {
				return err
			}
		case result := <-s.done:
			s.cancel()
			s.done = nil
			if s.id != nil {
				if err := s.write(s.id, "result", result); err != nil {
					return err
				}
			}
			s.id = nil
		}
	}
	return nil
}

func (s *server) notify(method string, p object) {
	switch method {
	case "notifications/initialized":
		if s.state == negotiated && len(p) == 0 {
			s.state = ready
		}
	case "notifications/cancelled":
		if _, present := p["reason"]; present {
			if _, ok := p["reason"].(string); !ok {
				return
			}
		}
		if s.id != nil && only(p, "requestId", "reason") && requestID(p["requestId"]) == s.id {
			s.cancel()
			s.id = nil
		}
	}
}

func (s *server) request(id any, method string, p object) error {
	switch method {
	case "ping":
		if len(p) != 0 {
			return s.invalidParams(id)
		}
		return s.write(id, "result", object{})
	case "initialize":
		if s.state != fresh {
			return s.fail(id, -32600, "Already initialized")
		}
		protocol, _ := p["protocolVersion"].(string)
		if protocol == "" || !only(p, "protocolVersion", "clientInfo", "capabilities") {
			return s.invalidParams(id)
		}
		for _, k := range []string{"clientInfo", "capabilities"} {
			if v, present := p[k]; present {
				if _, ok := v.(object); !ok {
					return s.invalidParams(id)
				}
			}
		}
		switch protocol {
		case "2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05":
		default:
			protocol = "2025-11-25"
		}
		s.state = negotiated
		return s.write(id, "result", object{
			"protocolVersion": protocol,
			"capabilities":    object{"tools": object{}},
			"serverInfo":      object{"name": "opendevops", "version": s.version},
		})
	case "tools/list", "tools/call":
		if s.state != ready {
			return s.fail(id, -32002, "Server not initialized")
		}
		if method == "tools/list" {
			if !only(p, "cursor") || (len(p) != 0 && p["cursor"] != "") {
				return s.invalidParams(id)
			}
			list := make([]object, 0, len(s.tools))
			for _, t := range s.tools {
				list = append(list, t.definition())
			}
			return s.write(id, "result", object{"tools": list})
		}
		return s.start(id, p)
	default:
		return s.fail(id, -32601, "Method not found")
	}
}

func (t Tool) definition() object {
	return object{
		"name": t.Name, "description": t.Description,
		"inputSchema": object{
			"type": "object", "additionalProperties": false, "required": []string{"checks"},
			"properties": object{
				"checks": object{
					"type": "array", "uniqueItems": true, "minItems": 1, "maxItems": len(t.Checks),
					"items": object{"type": "string", "enum": t.Checks},
				},
			},
		},
	}
}

func (s *server) start(id any, p object) error {
	name, _ := p["name"].(string)
	args, _ := p["arguments"].(object)
	items, _ := args["checks"].([]any)
	i := slices.IndexFunc(s.tools, func(t Tool) bool { return t.Name == name })
	if name == "" || i < 0 || !only(p, "name", "arguments") || len(args) != 1 ||
		len(items) == 0 || len(items) > len(s.tools[i].Checks) {
		return s.invalidParams(id)
	}
	checks := make([]string, 0, len(items))
	for _, item := range items {
		check, ok := item.(string)
		if !ok || !slices.Contains(s.tools[i].Checks, check) || slices.Contains(checks, check) {
			return s.invalidParams(id)
		}
		checks = append(checks, check)
	}
	if s.done != nil {
		return s.fail(id, -32000, "Tool call in progress")
	}
	if s.call == nil {
		return s.fail(id, -32603, "Tool unavailable")
	}
	ctx, cancel := context.WithCancel(s.ctx)
	done := make(chan object, 1)
	s.id, s.cancel, s.done = id, cancel, done
	go func() {
		text, err := s.call(ctx, name, checks)
		failed := err != nil || len(text) > maxBytes || !utf8.ValidString(text) || !json.Valid([]byte(text))
		if failed {
			text = `{"error":"Tool call failed"}`
		}
		done <- object{
			"content": []object{{"type": "text", "text": text}},
			"isError": failed,
		}
	}()
	return nil
}
