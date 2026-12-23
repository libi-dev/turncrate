package main

import (
	"io"
)

// Long base64-like spans start their own blocks, even if a timestamp, JSON
// prefix or surrounding message changes. Nothing is parsed, decoded or trimmed.
// Keeping the scan byte-oriented also handles partial lines and binary sidecars.
const blockSize = 1 << 20
const spanMinimum = 8 << 10

var alphabet = func() [256]bool {
	var ok [256]bool
	for _, c := range []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/=_-") {
		ok[c] = true
	}
	return ok
}()

type splitter struct {
	input [128 << 10]byte
	bytes [blockSize + spanMinimum]byte
}

func (s *splitter) split(r io.Reader, emit func([]byte, bool) error) error {
	used, run := 0, 0
	blob := false
	flush := func(n int) error {
		if n == 0 {
			return nil
		}
		if err := emit(s.bytes[:n], blob); err != nil {
			return err
		}
		copy(s.bytes[:], s.bytes[n:used])
		used -= n
		return nil
	}
	for {
		n, err := r.Read(s.input[:])
		for _, b := range s.input[:n] {
			if alphabet[b] {
				if !blob {
					run++
				}
			} else {
				if blob {
					if e := flush(used); e != nil {
						return e
					}
					blob = false
				}
				run = 0
			}
			s.bytes[used] = b
			used++
			if !blob && run == spanMinimum {
				if e := flush(used - run); e != nil {
					return e
				}
				blob = true
				run = 0
			}
			// Hold an unfinished candidate across a normal block boundary.
			if used >= blockSize {
				n := used - run
				if e := flush(n); e != nil {
					return e
				}
			}
		}
		if err == io.EOF {
			return flush(used)
		}
		if err != nil {
			return err
		}
	}
}
