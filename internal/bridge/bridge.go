// Package bridge reaches a smithy daemon over the user's own ssh (ADR 0023): the client runs
// `ssh -T <host> smithy bridge`, waits for the Magic line, then speaks HTTP through the pipe.
package bridge

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Magic is the line `smithy bridge` writes before the daemon's bytes; anything before it (a
// login banner) is skipped.
const Magic = "SMITHY-BRIDGE/1"

// Base is the URL a request through the bridge carries: the daemon sees a loopback Host.
const Base = "http://localhost"

// Target is ssh://[user@]host[:port].
type Target struct {
	User, Host string
	Port       int
}

var (
	hostRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$|^[0-9A-Fa-f:.]+$`)
	userRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
)

// Is reports whether raw is an ssh:// URL.
func Is(raw string) bool { return strings.HasPrefix(strings.TrimSpace(raw), "ssh://") }

// Parse reads ssh://[user@]host[:port]. Host and user must not start with "-" (ssh would read
// them as options), and no path, query or password is allowed.
func Parse(raw string) (Target, error) {
	bad := fmt.Errorf("bad ssh url %q: ssh://[user@]host[:port]", raw)
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "ssh" || u.Host == "" || u.Opaque != "" || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return Target{}, bad
	}
	t := Target{Host: u.Hostname()}
	if !hostRe.MatchString(t.Host) {
		return Target{}, bad
	}
	if u.User != nil {
		if _, has := u.User.Password(); has || !userRe.MatchString(u.User.Username()) {
			return Target{}, bad
		}
		t.User = u.User.Username()
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return Target{}, bad
		}
		t.Port = n
	}
	return t, nil
}

// String is the canonical ssh:// URL.
func (t Target) String() string {
	h := t.Host
	if strings.Contains(h, ":") {
		h = "[" + h + "]"
	}
	if t.Port != 0 {
		h += ":" + strconv.Itoa(t.Port)
	}
	if t.User != "" {
		h = t.User + "@" + h
	}
	return "ssh://" + h
}

// Binary is the ssh to run: SMITHY_SSH, else ssh on PATH.
func Binary() string {
	if b := os.Getenv("SMITHY_SSH"); b != "" {
		return b
	}
	return "ssh"
}

// Args is ssh's argument list to run cmd on t. batch forbids prompts (no terminal to answer).
func (t Target) Args(batch bool, cmd ...string) []string {
	a := []string{"-T", "-o", "ServerAliveInterval=30"}
	if batch {
		a = append(a, "-o", "BatchMode=yes")
	}
	if t.Port != 0 {
		a = append(a, "-p", strconv.Itoa(t.Port))
	}
	if t.User != "" {
		a = append(a, "-l", t.User)
	}
	return append(append(a, "--", t.Host), cmd...)
}

// Hint turns ssh's failure into what to do: exit 127 is smithy missing from the host's PATH.
func Hint(err error, stderr string) error {
	stderr = strings.TrimSpace(stderr)
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 127 {
		return errors.New("smithy not found on the host: ssh runs commands without your login profile; put smithy in /usr/local/bin (or another directory on the non-interactive PATH)")
	}
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("ssh not found: install OpenSSH, or set SMITHY_SSH to its path")
	}
	if stderr != "" {
		if len(stderr) > 400 {
			stderr = stderr[len(stderr)-400:]
		}
		return fmt.Errorf("ssh: %s", stderr)
	}
	return fmt.Errorf("ssh: %w", err)
}

// tail keeps the last n bytes written.
type tail struct {
	mu sync.Mutex
	b  []byte
	n  int
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > t.n {
		t.b = t.b[len(t.b)-t.n:]
	}
	return len(p), nil
}

func (t *tail) String() string { t.mu.Lock(); defer t.mu.Unlock(); return string(t.b) }

// SkipToMagic reads r up to and including the Magic line, at most 64 KB of banner before it.
func SkipToMagic(r *bufio.Reader) error {
	read := 0
	for read < 64<<10 {
		l, err := r.ReadString('\n')
		read += len(l)
		if strings.TrimRight(l, "\r\n") == Magic {
			return nil
		}
		if err != nil {
			return err
		}
	}
	return errors.New("no " + Magic + " line from the host")
}

// Dial runs `ssh -T <t> smithy bridge` and returns the connection to the daemon behind it.
// Closing it ends the ssh process.
func Dial(ctx context.Context, t Target) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.Command(Binary(), t.Args(true, "smithy", "bridge")...)
	errb := &tail{n: 4 << 10}
	cmd.Stderr = errb
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, Hint(err, "")
	}
	br := bufio.NewReader(out)
	ready := make(chan error, 1)
	go func() { ready <- SkipToMagic(br) }()
	select {
	case err = <-ready:
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		_ = cmd.Process.Kill()
		werr := cmd.Wait()
		if werr == nil {
			werr = err
		}
		return nil, Hint(werr, errb.String())
	}
	a, b := net.Pipe()
	go func() { _, _ = io.Copy(in, b); in.Close() }()
	go func() { _, _ = io.Copy(b, br); b.Close() }()
	return &conn{Conn: a, cmd: cmd}, nil
}

type conn struct {
	net.Conn
	cmd  *exec.Cmd
	once sync.Once
}

func (c *conn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		_ = c.cmd.Process.Kill()
		go func() { _ = c.cmd.Wait() }()
	})
	return err
}

// Dialer is Dial for t in net.Dialer's shape; network and addr are ignored.
func Dialer(t Target) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, _, _ string) (net.Conn, error) { return Dial(ctx, t) }
}

var clients sync.Map

// HTTPClient is the shared client for t (one ssh process per open connection, closed when idle).
func HTTPClient(t Target, timeout time.Duration) *http.Client {
	k := t.String() + "|" + timeout.String()
	if c, ok := clients.Load(k); ok {
		return c.(*http.Client)
	}
	tr := &http.Transport{DialContext: Dialer(t), MaxIdleConnsPerHost: 2, IdleConnTimeout: 60 * time.Second, DisableCompression: true}
	c, _ := clients.LoadOrStore(k, &http.Client{Timeout: timeout, Transport: tr})
	return c.(*http.Client)
}

// Run runs `smithy <args>` on t once and returns its output after the Magic line. With a
// terminal, ssh may ask (host key, passphrase) on it; stderr goes to errw too.
func Run(ctx context.Context, t Target, interactive bool, errw io.Writer, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, Binary(), t.Args(!interactive, append([]string{"smithy"}, args...)...)...)
	errb := &tail{n: 4 << 10}
	cmd.Stderr = errb
	if errw != nil {
		cmd.Stderr = io.MultiWriter(errw, errb)
	}
	if interactive {
		cmd.Stdin = os.Stdin
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, Hint(err, errb.String())
	}
	br := bufio.NewReader(&out)
	if err := SkipToMagic(br); err != nil {
		return nil, fmt.Errorf("%w (is smithy on the host older than this one?)", err)
	}
	return io.ReadAll(br)
}
