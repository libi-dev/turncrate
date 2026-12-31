package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Carry only the bytes needed to find a literal spanning two blocks.
type matcher struct {
	pattern []byte
	tail    []byte
	found   bool
}

func (s *matcher) Write(p []byte) (int, error) {
	if !s.found {
		overlap := len(s.pattern) - 1
		combined := append(s.tail, p[:min(overlap, len(p))]...)
		s.found = bytes.Contains(combined, s.pattern) || bytes.Contains(p, s.pattern)
		if len(p) >= overlap {
			s.tail = append(s.tail[:0], p[len(p)-overlap:]...)
		} else {
			s.tail = append(combined[:0], combined[max(0, len(combined)-overlap):]...)
		}
	}
	return len(p), nil
}

func (a *archive) find(text, project string, w io.Writer) error {
	if len(text) == 0 || len(text) > 8192 {
		return errors.New("supply -text with 1 to 8192 bytes")
	}
	var hits []string
	check := a.verifier()
	var reader projectReader
	for _, e := range a.m.Files {
		m := matcher{pattern: []byte(text), found: strings.Contains(e.Path, text)}
		var dst io.Writer = &m
		if project != "" {
			reader.cwd = ""
			dst = io.MultiWriter(&m, &reader)
		}
		if err := check(e, dst); err != nil {
			return err
		}
		if project != "" && reader.project() != project {
			continue
		}
		if m.found {
			hits = append(hits, e.Path)
		}
	}
	// Do not report matches from partially verified archives.
	for _, p := range hits {
		if _, err := fmt.Fprintln(w, p); err != nil {
			return err
		}
	}
	return nil
}
