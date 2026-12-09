package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// ShellLine and ShellRun are the wire types of a `!cmd` run.
type (
	ShellLine = api.ShellLine
	ShellRun  = api.ShellRun
)

// RunShell runs line with the user's shell in dir, stdout and stderr kept apart line by line,
// escapes stripped, the head and tail of at most api.ShellMaxLines lines and api.ShellMaxBytes, and
// at most shellTimeout.
func RunShell(ctx context.Context, dir, line string) ShellRun {
	ctx, cancel := context.WithTimeout(ctx, shellTimeout)
	defer cancel()
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/sh"
	}
	cmd := exec.CommandContext(ctx, sh, "-c", line)
	cmd.Dir = dir
	o := &shellOut{}
	start := time.Now()
	err := o.run(cmd)
	run := ShellRun{Cmd: line, Dir: dir, TookMS: time.Since(start).Milliseconds(), Lines: o.done()}
	run.Cut = o.cut
	var ee *exec.ExitError
	switch {
	case ctx.Err() != nil:
		run.Code, run.Err = -1, "killed after "+shellTimeout.String()
	case errors.As(err, &ee):
		run.Code = ee.ExitCode()
	case err != nil:
		run.Code, run.Err = -1, text.Clean(err.Error())
	}
	return run
}

// shellOut gathers both streams into lines, each line tagged with the stream that ended it. It
// keeps the first and the last half of api.ShellMaxLines and api.ShellMaxBytes; done puts one
// "… N lines cut …" line between them.
type shellOut struct {
	mu       sync.Mutex
	head     []ShellLine
	tail     []ShellLine
	headB    int
	tailB    int
	headDone bool
	dropped  int
	part     [2][]byte
	over     [2]bool
	cut      bool
	onLines  func([]ShellLine) // when set, gets the lines each write ended, outside mu
	fresh    []ShellLine
}

const (
	shellHalfLines = api.ShellMaxLines / 2
	shellHalfBytes = api.ShellMaxBytes / 2
)

type shellStream struct {
	o   *shellOut
	err bool
}

func (o *shellOut) stream(err bool) *shellStream { return &shellStream{o: o, err: err} }

func (s *shellStream) Write(p []byte) (int, error) {
	o := s.o
	o.mu.Lock()
	n := len(p)
	defer func() {
		fresh := o.fresh
		o.fresh = nil
		o.mu.Unlock()
		if len(fresh) > 0 {
			o.onLines(fresh)
		}
	}()
	i := 0
	if s.err {
		i = 1
	}
	for len(p) > 0 {
		j := bytes.IndexByte(p, '\n')
		k := j
		if j < 0 {
			k = len(p)
		}
		room := max(shellHalfBytes-len(o.part[i]), 0)
		o.part[i] = append(o.part[i], p[:min(room, k)]...)
		o.over[i] = o.over[i] || k > room
		if j < 0 {
			break
		}
		o.flush(i)
		p = p[j+1:]
	}
	return n, nil
}

// add keeps one line, cleaned of terminal escapes: in the head while it has room, else in the
// tail, which drops its oldest lines past its half.
func (o *shellOut) add(s string, err bool) {
	s = strings.TrimRight(text.StripEscapes(strings.TrimRight(s, "\r"), true), " ")
	l := ShellLine{Text: s, Err: err}
	if o.onLines != nil {
		o.fresh = append(o.fresh, l)
	}
	if !o.headDone && len(o.head) < shellHalfLines && o.headB+len(s) <= shellHalfBytes {
		o.head, o.headB = append(o.head, l), o.headB+len(s)
		return
	}
	o.headDone = true
	o.tail, o.tailB = append(o.tail, l), o.tailB+len(s)
	for len(o.tail) > shellHalfLines || o.tailB > shellHalfBytes {
		o.tailB -= len(o.tail[0].Text)
		o.tail = o.tail[1:]
		o.dropped++
	}
}

// flush ends stream i's line; one past the byte cap ends in "…" and marks the run cut.
func (o *shellOut) flush(i int) {
	t := string(o.part[i])
	if o.over[i] {
		t, o.cut = t+"…", true
	}
	o.add(t, i == 1)
	o.part[i], o.over[i] = nil, false
}

// view is the lines kept so far, a line still being printed left out.
func (o *shellOut) view() ([]ShellLine, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	lines := append([]ShellLine(nil), o.head...)
	if o.dropped > 0 {
		lines = append(lines, ShellLine{Text: fmt.Sprintf("… %d lines cut …", o.dropped)})
	}
	return append(lines, o.tail...), o.cut || o.dropped > 0
}

func (o *shellOut) done() []ShellLine {
	o.mu.Lock()
	defer func() {
		fresh := o.fresh
		o.fresh = nil
		o.mu.Unlock()
		if len(fresh) > 0 {
			o.onLines(fresh)
		}
	}()
	for i, p := range o.part {
		if len(p) > 0 || o.over[i] {
			o.flush(i)
		}
	}
	lines := o.head
	if o.dropped > 0 {
		o.cut = true
		lines = append(lines, ShellLine{Text: fmt.Sprintf("… %d lines cut …", o.dropped)})
	}
	return append(lines, o.tail...)
}

// outPoll is how long the stdout reader holds the order lock per read before letting the
// stderr reader in.
const outPoll = 20 * time.Millisecond

// run runs cmd with its stdout and stderr on two pipes, kept apart so stderr lines stay marked,
// in the order the command wrote them: before a stderr chunk is kept, the stdout bytes already
// in their pipe are drained under the same lock, so output written earlier never lands later.
// Where a pipe has no read deadline (Windows), the two streams are read independently.
func (o *shellOut) run(cmd *exec.Cmd) error {
	rOut, wOut, err := os.Pipe()
	if err != nil {
		return err
	}
	rErr, wErr, err := os.Pipe()
	if err != nil {
		rOut.Close()
		wOut.Close()
		return err
	}
	cmd.Stdout, cmd.Stderr = wOut, wErr
	err = cmd.Start()
	wOut.Close()
	wErr.Close()
	if err != nil {
		rOut.Close()
		rErr.Close()
		return err
	}
	ordered := rOut.SetReadDeadline(time.Time{}) == nil
	var order sync.Mutex
	out, errs := o.stream(false), o.stream(true)
	buf := make([]byte, 32<<10)
	readOut := func(deadline time.Time) (bool, error) {
		if ordered {
			_ = rOut.SetReadDeadline(deadline)
		}
		n, err := rOut.Read(buf)
		if n > 0 {
			_, _ = out.Write(buf[:n])
		}
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return false, nil
		}
		return n > 0, err
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for {
			order.Lock()
			deadline := time.Time{}
			if ordered {
				deadline = time.Now().Add(outPoll)
			}
			_, err := readOut(deadline)
			order.Unlock()
			if err != nil {
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		eb := make([]byte, 32<<10)
		for {
			n, err := rErr.Read(eb)
			if n > 0 {
				order.Lock()
				for ordered {
					if got, err := readOut(time.Now().Add(outDrain)); !got || err != nil {
						break
					}
				}
				_, _ = errs.Write(eb[:n])
				order.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	read := make(chan struct{})
	go func() { wg.Wait(); close(read) }()
	err = cmd.Wait()
	select {
	case <-read:
	case <-time.After(outLinger):
	}
	rOut.Close()
	rErr.Close()
	<-read
	return err
}

// outDrain is how long a drain read waits on an empty stdout pipe; an expired deadline would
// fail the read before it looks at the pipe.
const outDrain = 2 * time.Millisecond

// outLinger is how long the output is still read after the command exits, for children that
// keep its pipes open.
const outLinger = 2 * time.Second
