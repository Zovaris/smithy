//go:build unix

package pty

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// Run starts argv in a pseudo-terminal and returns its exit code (124 on timeout).
func Run(argv []string, o Options) (int, error) {
	master, slave, err := open()
	if err != nil {
		return 1, err
	}
	defer master.Close()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = o.Dir, o.Env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		slave.Close()
		return 127, err
	}
	slave.Close()
	notify := func(string) {}
	if o.Notify != nil {
		var mu sync.Mutex
		last := ""
		notify = func(s string) {
			mu.Lock()
			defer mu.Unlock()
			if s != last {
				last = s
				o.Notify(s)
			}
		}
	}
	notify(Working)
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		copyOut(master, o, notify)
	}()
	if o.Prompt != "" {
		_, _ = io.WriteString(master, o.Prompt+"\r")
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	var werr error
	rc := 0
	if o.Timeout > 0 {
		select {
		case werr = <-waited:
		case <-time.After(o.Timeout):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			werr = <-waited
			rc = 124
		}
	} else {
		werr = <-waited
	}
	select {
	case <-copied:
	case <-time.After(2 * time.Second):
		master.Close()
		<-copied
	}
	if rc == 0 {
		var ee *exec.ExitError
		if errors.As(werr, &ee) {
			rc = ee.ExitCode()
		}
	}
	notify(Done)
	return rc, nil
}

func copyOut(master *os.File, o Options, notify func(string)) {
	buf := make([]byte, 4096)
	var tail []byte
	for {
		n, err := master.Read(buf)
		if n > 0 {
			if o.Out != nil {
				_, _ = o.Out.Write(buf[:n])
			}
			if o.Heuristic {
				tail = append(tail, buf[:n]...)
				if len(tail) > 512 {
					tail = tail[len(tail)-512:]
				}
				if asksPermission(string(tail)) {
					notify(Waiting)
					if o.Reply != nil {
						if r := o.Reply(string(tail)); r != "" {
							_, _ = io.WriteString(master, r)
							tail = nil
						}
					}
				} else {
					notify(Working)
				}
			}
		}
		if err != nil {
			return
		}
	}
}
