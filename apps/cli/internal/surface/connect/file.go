package connect

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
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
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	if p, err := w.CreateFormFile(file, f.Name); err == nil {
		_, _ = p.Write([]byte(f.Text))
	}
	_ = w.Close()
	return w.FormDataContentType(), b.Bytes()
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
