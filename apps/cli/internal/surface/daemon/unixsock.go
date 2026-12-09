package daemon

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// ErrNoUnixSocket is ListenUnix on Windows, where daemon.socket is skipped.
var ErrNoUnixSocket = errors.New("daemon.socket: no Unix socket on Windows")

// SocketFile is <smithy home>/daemon.sock.
func SocketFile() string { return filepath.Join(layout.Home(), "daemon.sock") }

// SocketOn is daemon.socket: the daemon also listens on SocketFile.
func SocketOn() bool { return config.Get("daemon.socket", "false") == "true" }

// ListenUnix listens on path, mode 0600, for the same API and auth as the loopback port. A stale
// socket nobody answers on is replaced; a live one or any other file is left alone.
func ListenUnix(path string) (net.Listener, error) {
	if runtime.GOOS == "windows" {
		return nil, ErrNoUnixSocket
	}
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("%s exists and is not a socket", path)
		}
		if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
			c.Close()
			return nil, fmt.Errorf("%s: another daemon listens there", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return nil, err
	}
	return ln, nil
}
