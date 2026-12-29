// Command pkgjson checks a package's package.cue against #Package and writes
// package.json beside it, with the sha256 of every .wasm it names. The phone
// reads only package.json, so Terminal needs no CUE reader to start a command.
//
//	go run ./term/wasm/cmd/pkgjson <package folder>...
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/casaide/boldly/term/wasm"
)

func main() {
	for _, dir := range os.Args[1:] {
		if err := pack(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func pack(dir string) error {
	src, err := os.ReadFile(filepath.Join(dir, "package.cue"))
	if err != nil {
		return err
	}
	ctx := cuecontext.New()
	def := ctx.CompileString(wasm.Schema).LookupPath(cue.ParsePath("#Package"))
	v := def.Unify(ctx.CompileBytes(src, cue.Filename(filepath.Join(dir, "package.cue"))))
	if err := v.Validate(cue.Concrete(true)); err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	var p wasm.Package
	if err := v.Decode(&p); err != nil {
		return err
	}
	p.Hashes, p.Sizes = map[string]string{}, map[string]int64{}
	for _, f := range p.Commands {
		h, err := wasm.Hash(filepath.Join(dir, f))
		if err != nil {
			return err
		}
		st, _ := os.Stat(filepath.Join(dir, f))
		p.Hashes[f], p.Sizes[f] = h, st.Size()
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	return os.WriteFile(filepath.Join(dir, "package.json"), append(b, '\n'), 0o644)
}
