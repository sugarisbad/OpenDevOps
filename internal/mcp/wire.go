package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxBytes    = 16 << 10
	maxMessages = 256
)

type object = map[string]any

type frame struct {
	line []byte
	err  error
}

// Keep at most one line ahead of the dispatcher, even during a long tool call.
func readFrames(ctx context.Context, in io.Reader, frames chan<- frame) {
	r := bufio.NewReaderSize(in, maxBytes+2) // allow CRLF
	for n := 0; ctx.Err() == nil; n++ {
		line, err := r.ReadSlice('\n')
		if err == io.EOF && len(line) > 0 {
			err = nil // final unterminated line
		} else if err == nil {
			line = bytes.TrimSuffix(line[:len(line)-1], []byte("\r"))
		}
		switch {
		case err == bufio.ErrBufferFull || len(line) > maxBytes:
			err = errors.New("MCP message exceeds 16 KiB")
		case err != nil && err != io.EOF:
			err = errors.New("cannot read MCP input")
		case err == nil && n >= maxMessages:
			err = errors.New("MCP message limit exceeded")
		}
		select {
		case frames <- frame{bytes.Clone(line), err}:
		case <-ctx.Done():
			return
		}
		if err != nil {
			return
		}
	}
}

// Decode token by token: unmarshaling into a struct or map would silently
// accept repeated keys, including escaped spellings and nested duplicates.
func value(d *json.Decoder, depth int) (any, bool) {
	if depth > 64 {
		return nil, false
	}
	t, err := d.Token()
	if err != nil {
		return nil, false
	}
	switch t {
	case json.Delim('{'):
		m := object{}
		for d.More() {
			key, err := d.Token()
			k, ok := key.(string)
			if _, exists := m[k]; err != nil || !ok || exists {
				return nil, false
			}
			v, ok := value(d, depth+1)
			if !ok {
				return nil, false
			}
			m[k] = v
		}
		end, err := d.Token()
		return m, err == nil && end == json.Delim('}')
	case json.Delim('['):
		var a []any
		for d.More() {
			v, ok := value(d, depth+1)
			if !ok {
				return nil, false
			}
			a = append(a, v)
		}
		end, err := d.Token()
		return a, err == nil && end == json.Delim(']')
	default:
		return t, true
	}
}

func only(m object, fields ...string) bool {
	for key := range m {
		if !slices.Contains(fields, key) {
			return false
		}
	}
	return true
}

func requestID(v any) any {
	switch id := v.(type) {
	case json.Number:
		if n, err := id.Int64(); err == nil {
			return n
		}
	case string:
		if len(id) <= 256 && strings.TrimSpace(id) != "" && !strings.ContainsFunc(id, unicode.IsControl) {
			return id
		}
	}
	return nil
}

func (s *server) dispatch(line []byte) error {
	if !utf8.Valid(line) || !json.Valid(line) {
		return s.fail(nil, -32700, "Parse error")
	}
	d := json.NewDecoder(bytes.NewReader(line))
	d.UseNumber()
	v, ok := value(d, 0)
	req, _ := v.(object)
	method, _ := req["method"].(string)
	if !ok || req["jsonrpc"] != "2.0" || method == "" || !only(req, "jsonrpc", "id", "method", "params") {
		return s.fail(nil, -32600, "Invalid request")
	}
	raw, hasID := req["id"]
	id := requestID(raw)
	if hasID {
		if id == nil || s.used[id] {
			return s.fail(nil, -32600, "Invalid request ID")
		}
		s.used[id] = true
	}
	p, _ := req["params"].(object)
	_, hasParams := req["params"]
	_, hasMeta := p["_meta"]
	_, metaOK := p["_meta"].(object)
	if (hasParams && p == nil) || (hasMeta && !metaOK) {
		if !hasID {
			return nil
		}
		return s.invalidParams(id)
	}
	delete(p, "_meta")
	if !hasID {
		s.notify(method, p)
		return nil
	}
	return s.request(id, method, p)
}

func (s *server) fail(id any, code int, message string) error {
	return s.write(id, "error", object{"code": code, "message": message})
}

func (s *server) invalidParams(id any) error {
	return s.fail(id, -32602, "Invalid parameters")
}

func (s *server) write(id any, field string, payload object) error {
	b, err := json.Marshal(object{"jsonrpc": "2.0", "id": id, field: payload})
	if err != nil || len(b)+1 > maxBytes {
		if field == "result" {
			return s.fail(id, -32603, "Response too large")
		}
		return errors.New("cannot encode MCP response")
	}
	b = append(b, '\n')
	// A client that stops draining stdout must not keep the server alive
	// beyond its deadline. There is only one outstanding write at a time.
	written := make(chan bool, 1)
	go func() {
		n, err := s.out.Write(b)
		written <- err == nil && n == len(b)
	}()
	select {
	case <-s.ctx.Done():
		return s.ctx.Err()
	case ok := <-written:
		if !ok {
			return errors.New("cannot write MCP response")
		}
		return nil
	}
}
