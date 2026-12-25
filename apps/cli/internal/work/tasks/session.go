package tasks

import (
	"os"
	"path/filepath"
	"strings"
)

// sessionFile keeps, in a plan's folder outside git, the id of the session the plan was made in.
const sessionFile = ".session"

// NoteSession records that the plan in dir comes from the daemon session id. The first one stays: a
// session that comes back to the plan did not make it.
func NoteSession(dir, id string) error {
	if id == "" {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(dir, sessionFile), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if os.IsExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(id + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// SessionOf is the session NoteSession recorded for the plan in dir, or "".
func SessionOf(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, sessionFile))
	return strings.TrimSpace(string(b))
}
