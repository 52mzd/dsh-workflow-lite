//go:build windows || (darwin && !ios) || (linux && !android)

// Package receipts reads SpecRune's public workflow.read protocol for a
// selected worktree. It never opens the private event store for its contents.
package receipts

import "time"

// Window contains the ordered, retained events for one worktree and epoch.
type Window struct {
	Schema   int     `json:"schema"`
	Epoch    string  `json:"epoch"`
	Repo     string  `json:"repo"`
	Worktree string  `json:"worktree"`
	Seq      uint64  `json:"seq"`
	First    uint64  `json:"first"`
	Reset    bool    `json:"reset"`
	Events   []Event `json:"events"`
}

// Event holds only the v1 metadata. A tool completion references the precise
// request by sequence number, even when that request has since expired.
type Event struct {
	Seq        uint64    `json:"seq"`
	BeginSeq   uint64    `json:"beginSeq,omitempty"`
	At         time.Time `json:"at"`
	ExpiresAt  time.Time `json:"expiresAt,omitzero"`
	Source     string    `json:"source"`
	Kind       string    `json:"kind"`
	Host       string    `json:"host,omitempty"`
	Session    string    `json:"session,omitempty"`
	Run        string    `json:"run,omitempty"`
	TaskRef    string    `json:"taskRef,omitempty"`
	Generation string    `json:"generation,omitempty"`
	Operation  string    `json:"operation,omitempty"`
	Attempt    int       `json:"attempt,omitempty"`
	Action     string    `json:"action,omitempty"`
	Step       string    `json:"step,omitempty"`
	Outcome    string    `json:"outcome,omitempty"`
	Round      int       `json:"round,omitempty"`
	Verdict    string    `json:"verdict,omitempty"`
}
