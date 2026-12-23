package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

type fileRef struct {
	name string
	info fs.FileInfo
}
type inventory struct {
	files               []fileRef
	Other               int64
	OtherFiles, Skipped int
}

func validName(name string) bool {
	if name == "." || !fs.ValidPath(name) || len(name) > 4096 || !utf8.ValidString(name) {
		return false
	}
	for _, p := range strings.Split(name, "/") {
		if len(p) > 255 || strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ") || strings.ContainsAny(p, "<>:\"/\\|?*") {
			return false
		}
		for _, r := range p {
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
				return false
			}
		}
		base, _, _ := strings.Cut(strings.ToUpper(p), ".")
		base = strings.TrimRight(base, " ")
		if base == "CON" || base == "NUL" || base == "AUX" || base == "PRN" || base == "CONIN$" || base == "CONOUT$" || strings.EqualFold(p, ".git") {
			return false
		}
		if len(base) >= 4 && (strings.HasPrefix(base, "LPT") || strings.HasPrefix(base, "COM")) && utf8.RuneCountInString(base) == 4 && strings.ContainsAny(base[3:], "0123456789¹²³") {
			return false
		}
	}
	return true
}

func inspect(root *os.Root, all bool) (inventory, error) {
	var inv inventory
	seen := map[string]bool{}
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if d.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 || strings.EqualFold(d.Name(), ".git") {
			inv.Skipped++
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			inv.Skipped++
			return nil
		}
		if !all && !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
			inv.Other += info.Size()
			inv.OtherFiles++
			return nil
		}
		if !validName(name) {
			return fmt.Errorf("unsupported portable path %q", name)
		}
		if seen[strings.ToLower(name)] {
			return fmt.Errorf("case-insensitive path collision at %q", name)
		}
		seen[strings.ToLower(name)] = true
		inv.files = append(inv.files, fileRef{name, info})
		return nil
	})
	return inv, err
}

func (item fileRef) unchanged(info fs.FileInfo) bool {
	return os.SameFile(item.info, info) && item.info.Size() == info.Size() && item.info.ModTime().Equal(info.ModTime()) && info.Mode().IsRegular()
}

func (item fileRef) read(root *os.Root, fn func(*os.File) error) error {
	f, err := root.Open(filepath.FromSlash(item.name))
	if err != nil {
		return err
	}
	defer f.Close()
	check := func() error {
		fi, e := f.Stat()
		if e != nil {
			return e
		}
		if !item.unchanged(fi) {
			return fmt.Errorf("file changed during scan: %q. Close the writer and retry", item.name)
		}
		return nil
	}
	if err := check(); err != nil {
		return err
	}
	if err := fn(f); err != nil {
		return err
	}
	return check()
}

func (inv inventory) check(root *os.Root, all bool) error {
	after, err := inspect(root, all)
	if err != nil {
		return err
	}
	if len(after.files) != len(inv.files) {
		return errors.New("source file list changed during scan")
	}
	for i, f := range after.files {
		if inv.files[i].name != f.name || !inv.files[i].unchanged(f.info) {
			return fmt.Errorf("source changed: %q", f.name)
		}
	}
	return nil
}

// Output paths have to be new and outside the source, including via a linked parent.
func outputPath(source, target string) (string, error) {
	if target == "" {
		return "", errors.New("a destination is required")
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	output := filepath.Join(parent, filepath.Base(abs))
	if source != "" {
		src, err := filepath.Abs(source)
		if err != nil {
			return "", err
		}
		src, err = filepath.EvalSymlinks(src)
		if err != nil {
			return "", err
		}
		info, err := os.Stat(src)
		if err != nil {
			return "", err
		}
		for dir := parent; ; dir = filepath.Dir(dir) {
			other, err := os.Stat(dir)
			if err != nil {
				return "", err
			}
			if os.SameFile(info, other) {
				return "", errors.New("choose a destination outside the source folder")
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		return "", fmt.Errorf("destination already exists or is inaccessible: %q", output)
	}
	return output, nil
}

func exclusive(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
}
