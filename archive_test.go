package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, name string, data []byte) {
	t.Helper()
	check(t, os.MkdirAll(filepath.Dir(name), 0700))
	check(t, os.WriteFile(name, data, 0600))
}

func paths(t *testing.T) (string, string, string) {
	t.Helper()
	d := t.TempDir()
	src := filepath.Join(d, "input")
	check(t, os.Mkdir(src, 0700))
	return src, filepath.Join(d, "output.zip"), filepath.Join(d, "restored")
}

func TestRoundTrip(t *testing.T) {
	src, zipPath, dest := paths(t)
	blob := bytes.Repeat([]byte("A19z+/"), 1900000)
	first := append([]byte("{\"image\":\"data:image/png;base64,"), blob...)
	first = append(first, []byte("\"}\r\n")...)
	second := append([]byte("incomplete\x00\xfe:\n"), blob...)
	write(t, filepath.Join(src, "01.jsonl"), first)
	write(t, filepath.Join(src, "directory", "café.JSONL"), second)
	write(t, filepath.Join(src, "empty.jsonl"), nil)
	write(t, filepath.Join(src, ".git", "ignored.jsonl"), []byte("git"))
	write(t, filepath.Join(src, "tool.bin"), []byte{1, 2, 3})
	m, expected, err := create(src, "", false, nil)
	check(t, err)
	got, size, err := create(src, zipPath, false, nil)
	check(t, err)
	t1, t2 := m.totals(expected), got.totals(size)
	if t1 != t2 || t1.Files != 3 || t1.Other != 3 || t1.Skipped != 1 || t1.Large != int64(2*len(blob)) || t1.Repeated < int64(len(blob)) {
		t.Fatalf("%+v / %+v", t1, t2)
	}
	a, err := openArchive(zipPath)
	check(t, err)
	defer a.close()
	check(t, a.compare(src))
	check(t, a.restore(dest, ""))
	check(t, a.compare(dest))
	if _, err := os.Stat(filepath.Join(dest, "tool.bin")); !os.IsNotExist(err) {
		t.Fatal("sidecar restored by default")
	}
	for _, name := range []string{"01.jsonl", "directory/café.JSONL", "empty.jsonl"} {
		content, e := os.ReadFile(filepath.Join(dest, name))
		check(t, e)
		original, e := os.ReadFile(filepath.Join(src, name))
		check(t, e)
		if !bytes.Equal(content, original) {
			t.Fatal("restore differs")
		}
	}
	if a.restore(dest, "") == nil || a.restore(dest+"b", "missing") == nil {
		t.Fatal("unsafe restore accepted")
	}
	check(t, a.restore(dest+"b", "01.jsonl"))
	files, err := os.ReadDir(dest + "b")
	check(t, err)
	if len(files) != 1 {
		t.Fatal("unexpected selective restore")
	}
}

func TestPairedToolOutputs(t *testing.T) {
	src, path, _ := paths(t)
	rng := rand.New(rand.NewSource(300))
	data := make([]byte, 3072)
	var lines bytes.Buffer
	for i := 0; i < 128; i++ {
		_, err := rng.Read(data)
		check(t, err)
		field := base64.StdEncoding.EncodeToString(data)
		fmt.Fprintf(&lines, "{\"content\":\"%s\",\"result\":\"%s\"}\n", field, field)
	}
	write(t, filepath.Join(src, "paired.jsonl"), lines.Bytes())
	m, size, err := create(src, path, false, nil)
	check(t, err)
	// All runs are below 8 KiB. This saving must come from Deflate.
	if m.Files[0].Large != 0 || m.Files[0].Repeated != 0 || size >= int64(lines.Len()/2) {
		t.Fatalf("paired output compression regressed: %+v", m.totals(size))
	}
}

func TestBoundarySpans(t *testing.T) {
	for _, length := range []int{1, spanMinimum - 1, spanMinimum, blockSize - 3, blockSize, blockSize + 1} {
		prefix := bytes.Repeat([]byte("."), blockSize-150)
		original := append(prefix, bytes.Repeat([]byte("Q"), length)...)
		original = append(original, '!', '\n')
		var rebuilt bytes.Buffer
		n := 0
		check(t, new(splitter).split(bytes.NewReader(original), func(p []byte, long bool) error {
			if len(p) > blockSize || len(p) == 0 {
				t.Fatal("unexpected block size")
			}
			if long {
				n += len(p)
			}
			_, err := rebuilt.Write(p)
			return err
		}))
		want := length
		if want < spanMinimum {
			want = 0
		}
		if n != want || !bytes.Equal(rebuilt.Bytes(), original) {
			t.Fatalf("span length %d miscounted as %d", length, n)
		}
	}
}

func TestCompareAndSelectAll(t *testing.T) {
	src, zipPath, out := paths(t)
	file := filepath.Join(src, "result.bin")
	write(t, file, []byte("abcd"))
	if _, _, err := create(src, zipPath, false, nil); err == nil {
		t.Fatal("empty archive created")
	}
	_, _, err := create(src, zipPath, true, nil)
	check(t, err)
	a, err := openArchive(zipPath)
	check(t, err)
	defer a.close()
	check(t, a.restore(out, ""))
	check(t, a.compare(out))
	write(t, file, []byte("efgh"))
	if a.compare(src) == nil {
		t.Fatal("changed content undetected")
	}
	check(t, os.Remove(file))
	if a.compare(src) == nil {
		t.Fatal("missing file undetected")
	}
	write(t, file, []byte("abcd"))
	write(t, file+".new", nil)
	if a.compare(src) == nil {
		t.Fatal("extra file undetected")
	}
}

func TestChangingSourceAndOverwrite(t *testing.T) {
	src, path, _ := paths(t)
	file := filepath.Join(src, "log.jsonl")
	write(t, file, []byte("test"))
	_, _, err := create(src, path, false, func(i, n int) { write(t, file, []byte("different")) })
	if err == nil {
		t.Fatal("source changed while packing")
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("failed pack left an archive")
	}
	write(t, path, []byte("keep"))
	for _, target := range []string{path, filepath.Join(src, "file.zip"), path + ".txt"} {
		if _, _, err = create(src, target, false, nil); err == nil {
			t.Fatal("unsafe output allowed")
		}
	}
	old, err := os.ReadFile(path)
	check(t, err)
	if string(old) != "keep" {
		t.Fatal("overwrote an existing file")
	}
}

func TestLinks(t *testing.T) {
	src, _, _ := paths(t)
	target := filepath.Join(filepath.Dir(src), "outside.jsonl")
	write(t, target, []byte("private"))
	if err := os.Symlink(target, filepath.Join(src, "linked.jsonl")); err != nil {
		t.Skip(err)
	}
	m, _, err := create(src, "", true, nil)
	check(t, err)
	if len(m.Files) != 0 || m.Skipped != 1 {
		t.Fatal("followed symlink")
	}
}

func TestUntrustedArchive(t *testing.T) {
	for _, name := range []string{"../escaped", "a/../../escape", "C:/file", "/file", "dir\\file", ".git/config", "con.txt", "a:b", "a/./b", "valid.jsonl"} {
		t.Run(name, func(t *testing.T) {
			_, path, dest := paths(t)
			f, err := os.Create(path)
			check(t, err)
			zw := zip.NewWriter(f)
			hash := fmt.Sprintf("%x", sha256.Sum256([]byte("abc")))
			part, err := zw.Create("blocks/" + hash)
			check(t, err)
			_, err = io.WriteString(part, "bad")
			check(t, err)
			index, err := zw.Create(manifestName)
			check(t, err)
			check(t, json.NewEncoder(index).Encode(manifest{Format: format, Files: []entry{{Path: name, Bytes: 3, SHA: hash, Blocks: []string{hash}}}}))
			check(t, zw.Close())
			check(t, f.Close())
			a, err := openArchive(path)
			if err == nil {
				defer a.close()
				if name != "valid.jsonl" {
					t.Fatal("accepted unsafe path")
				}
				if a.restore(dest, "") == nil || a.verify() == nil {
					t.Fatal("bad block hash accepted")
				}
				if _, err = os.Stat(dest); !os.IsNotExist(err) {
					t.Fatal("created unverified output")
				}
			} else if name == "valid.jsonl" {
				t.Fatal(err)
			}
		})
	}
}

func TestCommandsAndPrivacy(t *testing.T) {
	src, path, dest := paths(t)
	report := dest + ".html"
	write(t, filepath.Join(src, "a&b.jsonl"), []byte("PRIVATE_CONTENT"))
	var b bytes.Buffer
	check(t, run([]string{"pack", "-json", "-out", path, "-report", report, src}, &b))
	if !json.Valid(b.Bytes()) || strings.Contains(b.String(), "a&b") {
		t.Fatal("unexpected pack JSON")
	}
	html, err := os.ReadFile(report)
	check(t, err)
	if strings.Contains(string(html), "PRIVATE_CONTENT") || strings.Contains(string(html), src) || !strings.Contains(string(html), "a\\u0026b.jsonl") {
		t.Fatal("report data mismatch")
	}
	b.Reset()
	check(t, run([]string{"list", "-json", path}, &b))
	if !json.Valid(b.Bytes()) {
		t.Fatal("invalid list JSON")
	}
	for _, query := range []string{"PRIVATE", "a&b", "missing"} {
		b.Reset()
		check(t, run([]string{"find", "-text", query, path}, &b))
		if (query == "missing" && b.Len() != 0) || (query != "missing" && b.String() != "a&b.jsonl\n") {
			t.Fatal("search failed")
		}
	}
	check(t, run([]string{"verify", "-against", src, path}, io.Discard))
	check(t, run([]string{"restore", "-to", dest, path}, io.Discard))
	for _, args := range [][]string{{"scan", "-report", report, src}, {"pack", src}, {"restore", path}, {"find", path}, {"what"}} {
		if run(args, io.Discard) == nil {
			t.Fatal("accepted invalid command", args)
		}
	}
}

func TestSearchAcrossChunks(t *testing.T) {
	for _, pattern := range []string{"q", "2345", "890a", "01234567890abc", "01234567890abcd", "89b", "90abcd"} {
		m := matcher{pattern: []byte(pattern)}
		for _, p := range []string{"012", "3", "45678", "90", "a", "bc"} {
			_, err := m.Write([]byte(p))
			check(t, err)
		}
		if m.found != strings.Contains("01234567890abc", pattern) {
			t.Fatal(pattern)
		}
	}
}
