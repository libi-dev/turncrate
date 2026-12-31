package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"
)

// Project metadata is optional. Never use the archive path as a substitute.
// Keep parsing bounded even when transcripts contain very large image records.
const maxMetadataLine = 1 << 20
const unknownProject = "unknown"

type projectReader struct {
	line     []byte
	skipping bool
	cwd      string
}

func (r *projectReader) Write(b []byte) (int, error) {
	n := len(b)
	for len(b) > 0 {
		part, rest, end := bytes.Cut(b, []byte{'\n'})
		b = rest
		if len(part) > maxMetadataLine-len(r.line) {
			r.skipping = true
		}
		if !r.skipping {
			r.line = append(r.line, part...)
		}
		if end {
			r.finishLine()
		}
	}
	return n, nil
}

func (r *projectReader) finishLine() {
	line, skip := r.line, r.skipping
	r.line, r.skipping = r.line[:0], false
	if skip || len(line) == 0 || r.cwd == unknownProject {
		return
	}
	var event struct {
		Type    string `json:"type"`
		CWD     string `json:"cwd"`
		Payload struct {
			CWD string `json:"cwd"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &event) != nil {
		return
	}
	var cwd string
	switch event.Type {
	case "session_meta":
		cwd = event.Payload.CWD
	case "user", "assistant", "system", "progress":
		cwd = event.CWD
	}
	if strings.TrimSpace(cwd) == "" || strings.IndexFunc(cwd, unicode.IsControl) >= 0 || len(cwd) > 4096 {
		return
	}
	if r.cwd != "" && r.cwd != cwd {
		r.cwd = unknownProject
		return
	}
	r.cwd = cwd
}

func (r *projectReader) project() string {
	r.finishLine() // JSONL files need not end in a newline.
	if r.cwd == "" {
		return unknownProject
	}
	return r.cwd
}

func (a *archive) projects(w io.Writer) error {
	counts := map[string]int{}
	check := a.verifier()
	var reader projectReader
	for _, e := range a.m.Files {
		reader.cwd = ""
		if err := check(e, &reader); err != nil {
			return err
		}
		counts[reader.project()]++
	}
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, err := fmt.Fprintf(w, "%d\t%s\n", counts[key], key); err != nil {
			return err
		}
	}
	return nil
}
