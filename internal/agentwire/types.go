// Package agentwire defines the entire public device protocol. There are no free-form arguments.
package agentwire

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type Plan struct {
	Alias                                      string   `json:",omitempty"`
	Rules                                      []string `json:",omitempty"`
	Input                                      string   `json:",omitempty"`
	ID, Project, Owner, Reviewer, Device, Kind string
	Until                                      int64
}

func (p Plan) Digest() string {
	b, _ := json.Marshal(p)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

type Job struct {
	Targets               []Target `json:",omitempty"`
	Advertised            int64    `json:",omitempty"`
	Plan                  Plan
	Digest, State, Result string
	Deadline              int64
}
type Packet struct {
	Op, Device, Digest, Result string
	Stamp                      int64
}

func (p Packet) Bytes() []byte {
	b, _ := json.Marshal(p)
	return append([]byte("OpenDevOps/od-runner/v1/"), b...)
}

type Request struct {
	Packet
	Token, Signature string
}
type Response struct {
	Project string
	Job     *Job
}
