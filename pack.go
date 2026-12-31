package main

import (
	"archive/zip"
	"compress/flate"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const format = "turncrate/1"
const manifestName = "turncrate.json"
const maxManifest = 64 << 20
const maxRefs = 720000
const maxFiles = 100000
const maxBytes int64 = 512 << 30

type entry struct {
	Path     string   `json:"path"`
	Bytes    int64    `json:"bytes"`
	SHA      string   `json:"sha256"`
	Blocks   []string `json:"blocks"`
	Large    int64    `json:"large"`
	Repeated int64    `json:"repeated"`
}
type manifest struct {
	Format     string  `json:"format"`
	All        bool    `json:"all_files"`
	Files      []entry `json:"files"`
	Other      int64   `json:"excluded_bytes"`
	OtherFiles int     `json:"excluded_files"`
	Skipped    int     `json:"skipped"`
}

type summary struct {
	Files      int   `json:"files"`
	Source     int64 `json:"source_bytes"`
	Packed     int64 `json:"archive_bytes"`
	Repeated   int64 `json:"repeated_block_bytes"`
	Large      int64 `json:"long_span_bytes"`
	Other      int64 `json:"excluded_bytes"`
	OtherFiles int   `json:"excluded_files"`
	Skipped    int   `json:"skipped"`
}

func (m *manifest) totals(size int64) summary {
	s := summary{Files: len(m.Files), Packed: size, Other: m.Other, OtherFiles: m.OtherFiles, Skipped: m.Skipped}
	for _, e := range m.Files {
		s.Source += e.Bytes
		s.Repeated += e.Repeated
		s.Large += e.Large
	}
	return s
}

type counter struct {
	w io.Writer
	n int64
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func build(root *os.Root, all bool, out io.Writer, progress func(int, int)) (*manifest, int64, error) {
	inv, err := inspect(root, all)
	if err != nil {
		return nil, 0, err
	}
	if len(inv.files) > maxFiles {
		return nil, 0, errors.New("over 100,000 files. Choose a smaller folder")
	}
	m := &manifest{Format: format, All: all, Other: inv.Other, OtherFiles: inv.OtherFiles, Skipped: inv.Skipped}
	if len(inv.files) == 0 {
		return m, 0, nil
	}
	sink := &counter{w: out}
	zw := zip.NewWriter(sink)
	// Level 3 retains short-range matches between nearby tool output fields
	// that are too small to be isolated as separate long spans.
	compressor, err := flate.NewWriter(io.Discard, 3)
	if err != nil {
		return nil, 0, err
	}
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		compressor.Reset(w)
		return compressor, nil
	})
	seen := make(map[[32]byte]string)
	chunks := new(splitter)
	var refs int
	var total int64
	for idx, item := range inv.files {
		if item.info.Size() > maxBytes-total {
			return nil, 0, errors.New("over 512 GiB. Choose a smaller folder")
		}
		total += item.info.Size()
		e := entry{Path: item.name, Blocks: []string{}}
		digest := sha256.New()
		err = item.read(root, func(f *os.File) error {
			return chunks.split(io.LimitReader(f, item.info.Size()), func(block []byte, long bool) error {
				refs++
				if refs > maxRefs {
					return errors.New("too many block references. Choose a smaller folder")
				}
				n := int64(len(block))
				digest.Write(block)
				e.Bytes += n
				if long {
					e.Large += n
				}
				key := sha256.Sum256(block)
				id, found := seen[key]
				if found {
					e.Repeated += n
				} else {
					id = hex.EncodeToString(key[:])
					seen[key] = id
					part, err := zw.Create("blocks/" + id)
					if err != nil {
						return err
					}
					if _, err = part.Write(block); err != nil {
						return err
					}
				}
				e.Blocks = append(e.Blocks, id)
				return nil
			})
		})
		if err != nil {
			return nil, 0, fmt.Errorf("%q: %w", item.name, err)
		}
		if e.Bytes != item.info.Size() {
			return nil, 0, fmt.Errorf("short read: %q", item.name)
		}
		e.SHA = hex.EncodeToString(digest.Sum(nil))
		m.Files = append(m.Files, e)
		if progress != nil {
			progress(idx+1, len(inv.files))
		}
	}
	if err = inv.check(root, all); err != nil {
		return nil, 0, err
	}
	data, err := json.Marshal(m)
	if err != nil {
		return nil, 0, err
	}
	if len(data) > maxManifest {
		return nil, 0, errors.New("manifest too large. Choose a smaller folder")
	}
	index, err := zw.Create(manifestName)
	if err != nil {
		return nil, 0, err
	}
	if _, err = index.Write(data); err != nil {
		return nil, 0, err
	}
	if err = zw.Close(); err != nil {
		return nil, 0, err
	}
	return m, sink.n, nil
}

func create(source, output string, all bool, progress func(int, int)) (*manifest, int64, error) {
	return createWithProgress(source, output, all, progress, nil)
}

func createWithProgress(source, output string, all bool, progress func(int, int), observe observer) (*manifest, int64, error) {
	st, err := os.Lstat(source)
	if err != nil {
		return nil, 0, err
	}
	if !st.IsDir() || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, 0, errors.New("choose a real source directory, not a symlink or file")
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return nil, 0, err
	}
	defer root.Close()
	if output == "" {
		return build(root, all, io.Discard, progress)
	}
	if !strings.HasSuffix(strings.ToLower(output), ".zip") {
		return nil, 0, errors.New("choose a .zip destination")
	}
	path, err := outputPath(source, output)
	if err != nil {
		return nil, 0, err
	}
	out, err := exclusive(path)
	if err != nil {
		return nil, 0, err
	}
	// This descriptor belongs to us. Never remove or replace pre-existing data.
	created, err := out.Stat()
	if err != nil {
		out.Close()
		return nil, 0, err
	}
	complete := false
	defer func() {
		out.Close()
		if !complete {
			if now, e := os.Lstat(path); e == nil && os.SameFile(created, now) {
				_ = os.Remove(path)
			}
		}
	}()
	m, n, err := build(root, all, out, progress)
	if err != nil {
		return nil, 0, err
	}
	if len(m.Files) == 0 {
		return nil, 0, errors.New("no matching files. No archive created")
	}
	if err = out.Sync(); err != nil {
		return nil, 0, err
	}
	if err = out.Close(); err != nil {
		return nil, 0, err
	}
	a, err := openArchive(path)
	if err != nil {
		return nil, 0, err
	}
	defer a.close()
	if len(a.m.Files) != len(m.Files) || a.size != n {
		return nil, 0, errors.New("archive size or file count mismatch")
	}
	for i, item := range a.m.Files {
		if item.SHA != m.Files[i].SHA || item.Path != m.Files[i].Path {
			return nil, 0, errors.New("manifest differs from input")
		}
	}
	a.observe = observe
	if err = a.verify(); err != nil {
		return nil, 0, err
	}
	complete = true
	return m, n, nil
}
