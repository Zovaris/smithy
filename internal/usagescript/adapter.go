package usagescript

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
)

//go:embed codexbar.mjs
var codexBar []byte

// Adapter writes the CodexBar adapter into dir (smithy's cache), when it is not already there as
// this build has it, and gives its path.
func Adapter(dir string) (string, error) {
	p := filepath.Join(dir, "usage-codexbar.mjs")
	if b, err := os.ReadFile(p); err == nil && bytes.Equal(b, codexBar) {
		return p, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return p, os.WriteFile(p, codexBar, 0o600)
}
