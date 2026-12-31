package main

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectReader(t *testing.T) {
	const meta = `{"type":"session_meta","payload":{"cwd":"/src/shop"}}`
	const claude = `{"type":"user","cwd":"C:\\Team Space\\café","message":{"cwd":"ignore"}}`
	for _, tc := range []struct{ input, want string }{
		{meta, "/src/shop"},
		{"garbage\r\n" + meta + "\r\n" + meta, "/src/shop"},
		{claude, `C:\Team Space\café`},
		{meta + "\n" + claude + "\n" + meta, "unknown"},
		{`{"type":"event_msg","payload":{"cwd":"/src/shop"}}`, "unknown"},
		{`{"type":"assistant","cwd":"bad\npath"}`, "unknown"},
		{`{"type":"session_meta","payload":{"cwd":false}}`, "unknown"},
		{"", "unknown"},
	} {
		for split := 0; split <= len(tc.input); split++ {
			var r projectReader
			io.WriteString(&r, tc.input[:split])
			io.WriteString(&r, tc.input[split:])
			if got := r.project(); got != tc.want {
				t.Fatalf("split %d: got %q, want %q", split, got, tc.want)
			}
		}
	}
	var r projectReader
	io.WriteString(&r, strings.Repeat(" ", maxMetadataLine))
	io.WriteString(&r, claude+"\n"+meta)
	if got := r.project(); got != "/src/shop" {
		t.Fatal(got)
	}
}

func TestProjectFilterAndProgress(t *testing.T) {
	src, path, dest := paths(t)
	var total int64
	for i, dir := range []string{"/work/api", "/work/api-old", ""} {
		body := []byte("HTTP 429\n")
		if dir != "" {
			body = append(body, []byte(fmt.Sprintf(`{"type":"session_meta","payload":{"cwd":%q}}`, dir))...)
		}
		write(t, filepath.Join(src, fmt.Sprintf("%d.jsonl", i)), body)
		total += int64(len(body))
	}
	_, _, err := create(src, path, false, nil)
	check(t, err)
	var out bytes.Buffer
	check(t, run([]string{"projects", path}, &out))
	if out.String() != "1\t/work/api\n1\t/work/api-old\n1\tunknown\n" {
		t.Fatal(out.String())
	}
	for _, tc := range []struct{ filter, want string }{
		{"", "0.jsonl\n1.jsonl\n2.jsonl\n"}, {"/work/api", "0.jsonl\n"}, {"/work/api-old", "1.jsonl\n"}, {"unknown", "2.jsonl\n"}, {"/WORK/api", ""},
	} {
		out.Reset()
		args := []string{"find", "-text", "HTTP 429"}
		if tc.filter != "" {
			args = append(args, "-project", tc.filter)
		}
		check(t, run(append(args, path), &out))
		if out.String() != tc.want {
			t.Fatalf("filter %q: %q", tc.filter, out.String())
		}
	}
	if run([]string{"find", "-project=", "-text", "HTTP 429", path}, io.Discard) == nil {
		t.Fatal("empty filter broadened search")
	}
	a, err := openArchive(path)
	check(t, err)
	defer a.close()
	out.Reset()
	var updates []verification
	a.observe = func(v verification) {
		if out.Len() != 0 {
			t.Fatal("path exposed before verification")
		}
		updates = append(updates, v)
	}
	check(t, a.find("HTTP 429", "/work/api", &out))
	if len(updates) != 4 || updates[0] != (verification{0, 3, 0, total}) || updates[3] != (verification{3, 3, total, total}) || out.String() != "0.jsonl\n" {
		t.Fatalf("%v %q", updates, out.String())
	}
	// A later, excluded file has valid blocks but a bad whole-file digest.
	a.m.Files[2].SHA = strings.Repeat("0", 64)
	out.Reset()
	for _, op := range []func() error{
		func() error { return a.find("HTTP 429", "/work/api", &out) },
		func() error { return a.projects(&out) }, a.verify, func() error { return a.restore(dest, "0.jsonl") },
	} {
		updates = nil
		if op() == nil || out.Len() != 0 || len(updates) != 3 || updates[2].Files != 2 || updates[2].Bytes >= total {
			t.Fatalf("unverified output %q or counts %v", out.String(), updates)
		}
	}
}

func TestBlockProgress(t *testing.T) {
	src, path, _ := paths(t)
	write(t, filepath.Join(src, "empty.jsonl"), nil)
	write(t, filepath.Join(src, "large.jsonl"), bytes.Repeat([]byte("x"), blockSize*2))
	var got []verification
	_, _, err := createWithProgress(src, path, false, nil, func(v verification) { got = append(got, v) })
	check(t, err)
	if len(got) != 4 || got[1].Files != 1 || got[1].Bytes != 0 || got[2].Files != 1 || got[2].Bytes != blockSize || got[3] != (verification{2, 2, 2 * blockSize, 2 * blockSize}) {
		t.Fatal(got)
	}
}
