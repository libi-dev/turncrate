package main

import (
	"bytes"
	"io"
)

// Bytes count logical file bytes, including repeated blocks. Files count
// only completed file digests. Hold the last block until its file passes.
type verification struct {
	Files, TotalFiles int
	Bytes, TotalBytes int64
}

type observer func(verification)

// Each pass owns its scratch buffer and counters. Extraction after a
// successful verification pass does not count the same bytes twice.
func (a *archive) verifier() func(entry, io.Writer) error {
	buf := new(bytes.Buffer)
	var v verification
	if a.observe != nil {
		v.TotalFiles = len(a.m.Files)
		v.TotalBytes = a.m.totals(a.size).Source
		a.observe(v)
	}
	return func(e entry, dst io.Writer) error {
		if a.observe == nil {
			return a.copyFile(e, dst, buf)
		}
		base := v.Bytes
		end := base + e.Bytes
		monitored := blockWriter(func(b []byte) (int, error) {
			n, err := dst.Write(b)
			if err == nil {
				v.Bytes += int64(n)
				if v.Bytes < end {
					a.observe(v)
				}
			}
			return n, err
		})
		if err := a.copyFile(e, monitored, buf); err != nil {
			return err
		}
		v.Files++
		a.observe(v)
		return nil
	}
}

type blockWriter func([]byte) (int, error)

func (f blockWriter) Write(p []byte) (int, error) { return f(p) }
