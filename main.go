//go:build !js || !wasm

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const version = "0.2.0"
const usage = `TurnCrate ` + version + `   •   Local archives for AI coding sessions

  turncrate scan    [-all] [-json] [-report FILE.html] FOLDER
  turncrate pack    [-progress] [-all] [-json] [-report FILE.html] -out FILE.zip FOLDER
  turncrate verify  [-progress] [-against FOLDER] FILE.zip
  turncrate list    [-json] FILE.zip
  turncrate projects [-progress] FILE.zip
  turncrate find    [-progress] [-project DIR|unknown] -text LITERAL FILE.zip
  turncrate restore [-progress] [-file RELATIVE/PATH] -to NEW_FOLDER FILE.zip
  turncrate demo    -report FILE.html

Scan measures a real compression pass without writing an archive.
Pack writes a new TurnCrate ZIP and verifies its contents before success.
The default selection is *.jsonl under FOLDER. Use -all only for a
dedicated session folder. Archives are private, unencrypted copies.
Use -progress for file and byte counters on stderr during verification.
Place flags before the source. Existing destinations are refused.`

func human(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	for _, u := range []string{"KiB", "MiB", "GiB", "TiB"} {
		v /= 1024
		if v < 1024 {
			return fmt.Sprintf("%.2f %s", v, u)
		}
	}
	return fmt.Sprintf("%d B", n)
}

func show(w io.Writer, m *manifest, size int64, pack bool) {
	t := m.totals(size)
	verb := "Projected archive"
	if pack {
		verb = "Verified archive"
	}
	fmt.Fprintf(w, "%d selected files   %s\n%s   %s\n", t.Files, human(t.Source), verb, human(t.Packed))
	fmt.Fprintf(w, "Repeated blocks    %s\nLong encoded runs  %s\nOther files        %s (%d)\nSkipped entries    %d\n", human(t.Repeated), human(t.Large), human(t.Other), t.OtherFiles, t.Skipped)
	files := append([]entry(nil), m.Files...)
	sort.SliceStable(files, func(i, j int) bool { return files[i].Bytes > files[j].Bytes })
	for _, e := range files[:min(len(files), 5)] {
		fmt.Fprintf(w, "  %13s  %s\n", human(e.Bytes), e.Path)
	}
	if len(files) == 0 {
		fmt.Fprintln(w, "No matching files. Check the folder and selection.")
	}
	fmt.Fprintln(w, "Source files are unchanged. No space has been freed.")
}

func progress(done, total int) {
	if done == 1 || done%250 == 0 || done == total {
		fmt.Fprintf(os.Stderr, "\rPacking %d / %d files", done, total)
		if done == total {
			fmt.Fprintln(os.Stderr, ". Checking archived bytes...")
		}
	}
}

func verificationPrinter(w io.Writer) observer {
	var last time.Time
	return func(v verification) {
		if v.Files < v.TotalFiles && time.Since(last) < 150*time.Millisecond {
			return
		}
		last = time.Now()
		fmt.Fprintf(w, "Verified %d/%d files  %d/%d bytes\n", v.Files, v.TotalFiles, v.Bytes, v.TotalBytes)
	}
}

func run(args []string, w io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(w, usage)
		return nil
	}
	if args[0] == "--version" || args[0] == "version" {
		fmt.Fprintln(w, version)
		return nil
	}
	op := args[0]
	set := flag.NewFlagSet(op, flag.ContinueOnError)
	set.SetOutput(w)
	var all, machine, monitor bool
	var project string
	switch op {
	case "pack", "find", "verify", "restore", "projects":
		set.BoolVar(&monitor, "progress", false, "report verification progress on stderr")
	}
	var report, out, against, to, only, query string
	switch op {
	case "scan", "pack", "demo":
		set.StringVar(&report, "report", "", "new private .html report")
		if op != "demo" {
			set.BoolVar(&all, "all", false, "include non-JSONL regular files in the chosen folder")
			set.BoolVar(&machine, "json", false, "print totals as JSON without paths")
		}
		if op == "pack" {
			set.StringVar(&out, "out", "", "new .zip archive outside the source")
		}
	case "list":
		set.BoolVar(&machine, "json", false, "print files as JSON")
	case "projects":
	case "find":
		set.Func("project", "exact recorded working directory or unknown", func(s string) error {
			if strings.TrimSpace(s) == "" {
				return errors.New("project cannot be empty")
			}
			project = s
			return nil
		})
		set.StringVar(&query, "text", "", "exact, case-sensitive string in an archived path or its contents")
	case "restore":
		set.StringVar(&to, "to", "", "new output directory")
		set.StringVar(&only, "file", "", "only restore this archived path")
	case "verify":
		set.StringVar(&against, "against", "", "compare every selected file with this folder")
	default:
		return fmt.Errorf("unknown command %q. See turncrate help", op)
	}
	if err := set.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if op == "demo" {
		if report == "" || set.NArg() != 0 {
			return errors.New("expected: demo -report example.html")
		}
		return writeReport("", report, "demo", sample(), demoSize)
	}
	if set.NArg() != 1 {
		return errors.New("expected one source path after all flags. See turncrate help")
	}
	src := set.Arg(0)
	var observe observer
	if monitor {
		observe = verificationPrinter(os.Stderr)
	}
	if op == "scan" || op == "pack" {
		if report != "" {
			if !strings.HasSuffix(strings.ToLower(report), ".html") {
				return errors.New("report must end in .html")
			}
			if _, err := outputPath(src, report); err != nil {
				return err
			}
		}
		if op == "pack" && out == "" {
			return errors.New("supply -out NEW.zip")
		}
		var cb func(int, int)
		if op == "pack" && !machine {
			cb = progress
		}
		m, n, err := createWithProgress(src, out, all, cb, observe)
		if err != nil {
			return err
		}
		if report != "" {
			if err := writeReport(src, report, op, m, n); err != nil {
				return fmt.Errorf("report failed after %s: %w", op, err)
			}
		}
		if machine {
			return json.NewEncoder(w).Encode(m.totals(n))
		}
		show(w, m, n, op == "pack")
		return nil
	}
	a, err := openArchive(src)
	if err != nil {
		return err
	}
	defer a.close()
	a.observe = observe
	switch op {
	case "projects":
		return a.projects(w)
	case "find":
		return a.find(query, project, w)
	case "list":
		if machine {
			files := append([]entry(nil), a.m.Files...)
			for i := range files {
				files[i].Blocks = nil
			}
			return json.NewEncoder(w).Encode(files)
		}
		for _, e := range a.m.Files {
			fmt.Fprintf(w, "%13s  %s\n", human(e.Bytes), e.Path)
		}
	case "verify":
		if err := a.verify(); err != nil {
			return err
		}
		fmt.Fprintf(w, "Verified all %d archived files.\n", len(a.m.Files))
		if against != "" {
			if err := a.compare(against); err != nil {
				return err
			}
			fmt.Fprintln(w, "Selected source paths and contents match.")
		}
	case "restore":
		if to == "" {
			return errors.New("supply -to NEW_FOLDER")
		}
		if err := a.restore(to, only); err != nil {
			return err
		}
		fmt.Fprintf(w, "Restored and checked files in %s\n", filepath.Clean(to))
	}
	return nil
}

func main() {
	started := time.Now()
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "turncrate:", err)
		os.Exit(1)
	}
	if time.Since(started) > 10*time.Second {
		fmt.Fprintf(os.Stderr, "Completed in %s\n", time.Since(started).Round(time.Second))
	}
}
