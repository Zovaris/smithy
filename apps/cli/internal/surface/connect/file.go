package connect

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Attachment is a text file sent with a note.
type Attachment struct{ Name, Text string }

// rejected is an app's no to one call (a missing permission, a bad request), which trying again does
// not change.
type rejected struct{ error }

func isRejected(err error) bool {
	var r rejected
	return errors.As(err, &r)
}

// form is a multipart body with the fields and f under the field name file.
func form(fields map[string]string, file string, f Attachment) (contentType string, body []byte) {
	return forms(fields, []part{{file, f.Name, []byte(f.Text)}})
}

type part struct {
	field, name string
	data        []byte
}

func forms(fields map[string]string, files []part) (contentType string, body []byte) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	for _, f := range files {
		if p, err := w.CreateFormFile(f.field, f.name); err == nil {
			_, _ = p.Write(f.data)
		}
	}
	_ = w.Close()
	return w.FormDataContentType(), b.Bytes()
}

// MaxMedia is how many files go with one note, maxMediaBytes how large all of them may be together: the
// least an app takes (Discord, 10 MB a message).
const (
	MaxMedia      = 8
	maxMediaBytes = 9 << 20
)

// readMedia reads the files of a note. left says how many are gone or do not fit.
func readMedia(paths []string) (files []part, left int) {
	size := 0
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			left++
			continue
		}
		b, err := io.ReadAll(io.LimitReader(f, int64(maxMediaBytes-size)+1))
		_ = f.Close()
		if err != nil || len(b) == 0 || size+len(b) > maxMediaBytes || len(files) == MaxMedia {
			left++
			continue
		}
		size += len(b)
		files = append(files, part{name: filepath.Base(p), data: b})
	}
	return files, left
}

// notSent is the line a message ends with when left files did not go with it.
func notSent(s string, left int) string {
	switch left {
	case 0:
		return s
	case 1:
		return strings.TrimSpace(s + "\n1 file could not be attached.")
	}
	return strings.TrimSpace(s + "\n" + strconv.Itoa(left) + " files could not be attached.")
}

// sendPages sends f as text messages, for a place that takes no file: each page as long as fits
// allows.
func sendPages(ctx context.Context, f Attachment, fits func(Note) bool, send func(context.Context, Note) error) error {
	note := func(s string) Note { return Note{Kind: KindChat, Text: s} }
	var pages []string
	cur := ""
	for _, l := range strings.Split(f.Text, "\n") {
		for first := true; first || l != ""; first = false {
			part := text.Cut(l, 900)
			l = strings.TrimPrefix(l, part)
			if cur != "" && !fits(note(cur+part)) {
				pages, cur = append(pages, cur), ""
			}
			cur += part + "\n"
			if part == "" {
				break
			}
		}
	}
	for _, p := range append(pages, cur) {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if err := send(ctx, note(strings.Trim(p, "\n"))); err != nil {
			return err
		}
	}
	return nil
}
