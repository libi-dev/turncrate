// Browser entry point. The only input archive is the synthetic demo fixture.
package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"strings"
	"syscall/js"
)

//go:embed web/codex-demo.zip
var sampleZIP []byte

func main() {
	zr, err := zip.NewReader(bytes.NewReader(sampleZIP), int64(len(sampleZIP)))
	if err != nil {
		panic(err)
	}
	a := &archive{blocks: make(map[string]*zip.File)}
	if err := a.validate(zr.File); err != nil {
		panic(err)
	}
	var verified bool
	js.Global().Set("turncrateFind", js.FuncOf(func(_ js.Value, args []js.Value) any {
		var paths strings.Builder
		verified = false
		a.observe = func(v verification) {
			args[2].Invoke(v.Files, v.TotalFiles, v.Bytes, v.TotalBytes)
		}
		defer func() { a.observe = nil }()
		if err := a.find(args[0].String(), args[1].String(), &paths); err != nil {
			return map[string]any{"error": err.Error()}
		}
		verified = true
		return map[string]any{"paths": paths.String()}
	}))
	js.Global().Set("turncrateExtract", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if !verified {
			return map[string]any{"error": "Verify the archive first"}
		}
		for _, file := range a.m.Files {
			if file.Path != args[0].String() {
				continue
			}
			var out bytes.Buffer
			if err := a.copyFile(file, &out, new(bytes.Buffer)); err != nil {
				return map[string]any{"error": err.Error()}
			}
			return map[string]any{"text": out.String(), "sha": file.SHA, "size": len(out.Bytes())}
		}
		return map[string]any{"error": "No such session"}
	}))
	select {}
}
