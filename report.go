package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

//go:embed report.html
var page string

type row struct {
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`
	Repeated int64  `json:"repeated"`
	Large    int64  `json:"large"`
}

const demoSize = 461 * (1 << 20)

func sample() *manifest {
	m := &manifest{Other: 104 << 20, OtherFiles: 11}
	for _, r := range []struct {
		path             string
		total, rep, long int64
	}{
		{"2026/12/17/rollout-10-45-design.jsonl", 486, 372, 442},
		{"2026/12/17/rollout-09-20-checkout.jsonl", 318, 210, 230},
		{"2026/12/16/rollout-15-08-search.jsonl", 217, 144, 147},
		{"2026/12/16/rollout-14-15-render.jsonl", 192, 0, 152},
		{"2026/12/15/rollout-16-03-fixtures.jsonl", 88, 28, 30},
		{"2026/12/15/rollout-11-32-checks.jsonl", 64, 0, 0},
		{"2026/12/14/rollout-11-14-settings.jsonl", 48, 0, 2},
		{"2026/12/13/rollout-22-12-profile.jsonl", 33, 0, 0},
	} {
		m.Files = append(m.Files, entry{Path: r.path, Bytes: r.total << 20, Repeated: r.rep << 20, Large: r.long << 20})
	}
	return m
}

func writeReport(src, dest, mode string, m *manifest, n int64) error {
	if !strings.HasSuffix(strings.ToLower(dest), ".html") {
		return errors.New("expected an .html path")
	}
	name, err := outputPath(src, dest)
	if err != nil {
		return err
	}
	rows := make([]row, 0, len(m.Files))
	for _, e := range m.Files {
		rows = append(rows, row{e.Path, e.Bytes, e.Repeated, e.Large})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Bytes > rows[j].Bytes })
	data, err := json.Marshal(map[string]any{"mode": mode, "totals": m.totals(n), "rows": rows, "all": m.All})
	if err != nil {
		return err
	}
	// encoding/json escapes script-closing characters. No content, digest, or absolute path is exported.
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return err
	}
	html := strings.ReplaceAll(page, "@@NONCE@@", hex.EncodeToString(nonce[:]))
	html = strings.Replace(html, "@@REPORT@@", string(data), 1)
	f, err := exclusive(name)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(f, html)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
