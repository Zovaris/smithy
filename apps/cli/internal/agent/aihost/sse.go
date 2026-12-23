package aihost

import (
	"bufio"
	"bytes"
	"errors"
	"io"
)

// maxLine caps one line of a stream. smithy reads at most 16 MB per event from the helper anyway.
const maxLine = 32 << 20

// sseReader reads the data of server-sent events. Comments (keep-alives) and the event, id and retry
// fields are skipped: every provider repeats the event's kind inside its JSON. It ends at "[DONE]".
type sseReader struct {
	sc   *bufio.Scanner
	done bool // "[DONE]" was read
	// plain says the last event was a bare JSON object with no "data:" before it, which is how some
	// servers answer HTTP 200 with an error.
	plain bool
	err   error
}

func newSSEReader(r io.Reader) *sseReader {
	sc := bufio.NewScanner(r) // ScanLines takes both LF and CRLF
	sc.Buffer(nil, maxLine)
	return &sseReader{sc: sc}
}

// next returns the next event's data, or false at the end of the stream; then err says whether the
// stream broke. A last event without its blank line still counts: cut JSON fails to parse anyway.
func (s *sseReader) next() ([]byte, bool) {
	if s.done || s.err != nil {
		return nil, false
	}
	var data, plain []byte
	seen := false
	emit := func() ([]byte, bool) {
		if s.plain = !seen; s.plain {
			return plain, true
		}
		if bytes.HasPrefix(data, []byte("[DONE]")) {
			s.done = true
			return nil, false
		}
		return data, true
	}
	for s.sc.Scan() {
		line := s.sc.Bytes()
		if len(line) == 0 {
			if seen || plain != nil {
				return emit()
			}
			continue
		}
		field, value, _ := bytes.Cut(line, []byte(":"))
		switch {
		case string(field) == "data":
			if seen {
				data = append(data, '\n')
			}
			data = append(data, bytes.TrimPrefix(value, []byte(" "))...)
			seen = true
		case plain != nil || line[0] == '{':
			plain = append(append(plain, line...), '\n')
		}
		if len(data)+len(plain) > maxLine {
			s.err = errors.New("the stream sent an event over 32 MB")
			return nil, false
		}
	}
	if s.err = s.sc.Err(); s.err != nil || (!seen && plain == nil) {
		return nil, false
	}
	return emit()
}
