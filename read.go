package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type archive struct {
	observe observer
	reader  *zip.ReadCloser
	size    int64
	m       manifest
	blocks  map[string]*zip.File
}

func (a *archive) close() { a.reader.Close() }

func hashID(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, b := range s {
		if !(b >= 'a' && b <= 'f' || b >= '0' && b <= '9') {
			return false
		}
	}
	return true
}

func openArchive(name string) (*archive, error) {
	st, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		if zr != nil {
			zr.Close()
		}
		return nil, err
	}
	a := &archive{reader: zr, blocks: map[string]*zip.File{}, size: st.Size()}
	if err := a.validate(zr.File); err != nil {
		a.close()
		return nil, err
	}
	return a, nil
}

func (a *archive) validate(files []*zip.File) error {
	var index *zip.File
	for _, f := range files {
		if !f.Mode().IsRegular() {
			return fmt.Errorf("invalid member %q", f.Name)
		}
		if f.Name == manifestName {
			if index != nil || f.UncompressedSize64 > maxManifest {
				return errors.New("invalid manifest")
			}
			index = f
			continue
		}
		id, ok := strings.CutPrefix(f.Name, "blocks/")
		if !ok || !hashID(id) || f.UncompressedSize64 > blockSize || f.UncompressedSize64 == 0 || a.blocks[id] != nil {
			return fmt.Errorf("invalid block %q", f.Name)
		}
		a.blocks[id] = f
	}
	if index == nil {
		return errors.New("missing turncrate.json")
	}
	stream, err := index.Open()
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(stream, maxManifest+1))
	stream.Close()
	if err != nil {
		return err
	}
	if len(data) > maxManifest {
		return errors.New("manifest size limit exceeded")
	}
	if err = json.Unmarshal(data, &a.m); err != nil {
		return err
	}
	if a.m.Format != format || len(a.m.Files) == 0 || len(a.m.Files) > maxFiles {
		return errors.New("invalid version or file count")
	}
	seen := map[string]bool{}
	needed := map[string]bool{}
	var total int64
	var refs int
	for _, e := range a.m.Files {
		norm := strings.ToLower(e.Path)
		if !validName(e.Path) || seen[norm] || !hashID(e.SHA) {
			return fmt.Errorf("invalid path or digest: %q", e.Path)
		}
		seen[norm] = true
		if e.Bytes < 0 || e.Bytes > maxBytes-total || e.Large < 0 || e.Large > e.Bytes || e.Repeated < 0 || e.Repeated > e.Bytes {
			return errors.New("invalid file size")
		}
		total += e.Bytes
		refs += len(e.Blocks)
		if refs > maxRefs {
			return errors.New("too many references")
		}
		var size int64
		for _, id := range e.Blocks {
			b, ok := a.blocks[id]
			if !ok {
				return fmt.Errorf("missing block for %q", e.Path)
			}
			size += int64(b.UncompressedSize64)
			needed[id] = true
		}
		if size != e.Bytes {
			return fmt.Errorf("wrong length for %q", e.Path)
		}
	}
	for name := range seen {
		for i := range name {
			if name[i] == '/' && seen[name[:i]] {
				return errors.New("overlapping file and folder paths")
			}
		}
	}
	if len(needed) != len(a.blocks) {
		return errors.New("unreferenced block")
	}
	return nil
}

// Reuse a bounded buffer. Check every block before emitting it and compare
// the file digest after the last block, catching changed or reordered blocks.
func (a *archive) copyFile(e entry, dst io.Writer, buf *bytes.Buffer) error {
	whole := sha256.New()
	for _, id := range e.Blocks {
		z := a.blocks[id]
		src, err := z.Open()
		if err != nil {
			return err
		}
		buf.Reset()
		_, err = io.Copy(buf, io.LimitReader(src, blockSize+1))
		src.Close()
		if err != nil {
			return err
		}
		sum := sha256.Sum256(buf.Bytes())
		if uint64(buf.Len()) != z.UncompressedSize64 || hex.EncodeToString(sum[:]) != id {
			return fmt.Errorf("block mismatch in %q", e.Path)
		}
		whole.Write(buf.Bytes())
		if _, err = dst.Write(buf.Bytes()); err != nil {
			return err
		}
	}
	if hex.EncodeToString(whole.Sum(nil)) != e.SHA {
		return fmt.Errorf("file mismatch in %q", e.Path)
	}
	return nil
}

func (a *archive) verify() error {
	check := a.verifier()
	for _, e := range a.m.Files {
		if err := check(e, io.Discard); err != nil {
			return err
		}
	}
	return nil
}

func (a *archive) compare(source string) error {
	root, err := os.OpenRoot(source)
	if err != nil {
		return err
	}
	defer root.Close()
	inv, err := inspect(root, a.m.All)
	if err != nil {
		return err
	}
	known := make(map[string]entry)
	for _, e := range a.m.Files {
		known[e.Path] = e
	}
	for _, f := range inv.files {
		e, ok := known[f.name]
		if !ok {
			return fmt.Errorf("additional source file: %q", f.name)
		}
		sum := sha256.New()
		if err := f.read(root, func(file *os.File) error {
			_, err := io.Copy(sum, io.LimitReader(file, f.info.Size()))
			return err
		}); err != nil {
			return err
		}
		if e.Bytes != f.info.Size() || hex.EncodeToString(sum.Sum(nil)) != e.SHA {
			return fmt.Errorf("changed source file: %q", e.Path)
		}
		delete(known, e.Path)
	}
	for name := range known {
		return fmt.Errorf("missing source file: %q", name)
	}
	return inv.check(root, a.m.All)
}

func (a *archive) restore(dest, only string) error {
	path, err := outputPath("", dest)
	if err != nil {
		return err
	}
	selected := a.m.Files
	if only != "" {
		selected = nil
		for _, e := range a.m.Files {
			if e.Path == only {
				selected = []entry{e}
				break
			}
		}
		if selected == nil {
			return errors.New("file not in archive. Use list for exact paths")
		}
	}
	// Fail before creating any output for corrupt data.
	if err = a.verify(); err != nil {
		return err
	}
	if err = os.Mkdir(path, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	buf := new(bytes.Buffer)
	for _, e := range selected {
		name := filepath.FromSlash(e.Path)
		if err := root.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return err
		}
		f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		err = a.copyFile(e, f, buf)
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
