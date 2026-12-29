package wasm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Fetch downloads the package's missing files from the addresses in its
// manifest. Each is written beside the package, checked against its pinned
// hash, and only then put in place; a file that doesn't match is thrown away.
// progress gets bytes done and total for the whole package.
func (p *Package) Fetch(ctx context.Context, progress func(done, total int64)) error {
	total, done := p.Missing(), int64(0)
	seen := map[string]bool{}
	for _, f := range p.Commands {
		dst := filepath.Join(p.Dir, f)
		if _, err := os.Stat(dst); err == nil || seen[f] {
			continue
		}
		seen[f] = true
		url := p.Download[f]
		if !strings.HasPrefix(url, "https://") {
			return fmt.Errorf("%s has no download address", f)
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			return fmt.Errorf("%s: %s", url, res.Status)
		}
		tmp, err := os.CreateTemp(p.Dir, f+".part-")
		if err != nil {
			res.Body.Close()
			return err
		}
		h := sha256.New()
		_, err = io.Copy(io.MultiWriter(tmp, h, counter(func(n int) {
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		})), io.LimitReader(res.Body, p.Sizes[f]+1))
		res.Body.Close()
		tmp.Close()
		got := "sha256:" + hex.EncodeToString(h.Sum(nil))
		if err == nil && got != p.Hashes[f] {
			err = fmt.Errorf("%s: downloaded file doesn't match its pinned hash, so it was thrown away", f)
		}
		if err != nil {
			os.Remove(tmp.Name())
			return err
		}
		if err := os.Rename(tmp.Name(), dst); err != nil {
			return err
		}
	}
	return nil
}

// Remove deletes the package's downloaded files; the manifest stays, so it
// can be fetched again.
func (p *Package) Remove() error {
	for _, f := range p.Commands {
		if p.Download[f] == "" {
			return fmt.Errorf("%s comes with Terminal and can't be removed", p.Name)
		}
	}
	for _, f := range p.Commands {
		if err := os.Remove(filepath.Join(p.Dir, f)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

type counter func(int)

func (c counter) Write(b []byte) (int, error) { c(len(b)); return len(b), nil }
