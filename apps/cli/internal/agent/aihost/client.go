package aihost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
)

// httpClient makes every call to OpenAI-style endpoints and Gemini. It takes proxies from the
// environment, as http.DefaultTransport does, and never retries: apiloop does that.
var httpClient = newHTTPClient()

func newHTTPClient() *http.Client {
	c := &http.Client{CheckRedirect: sameOrigin}
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t = t.Clone()
		t.ResponseHeaderTimeout = 10 * time.Minute // a server that never answers; streams may run longer
		c.Transport = t
	}
	return c
}

// sameOrigin refuses a redirect to another scheme, host or port. net/http drops Authorization on
// some of those but keeps headers it doesn't know, such as x-goog-api-key.
func sameOrigin(r *http.Request, via []*http.Request) error {
	a, b := r.URL, via[0].URL
	if !strings.EqualFold(a.Scheme, b.Scheme) || !strings.EqualFold(a.Hostname(), b.Hostname()) || port(a) != port(b) {
		return errors.New("refused a redirect to another host: it would send it the API key")
	}
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	return nil
}

func port(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	return map[string]string{"http": "80", "https": "443"}[strings.ToLower(u.Scheme)]
}

// post sends body as JSON and returns the answer to stream from. An answer that isn't 2xx is
// returned as the error statusErr builds from its status and body.
func post(ctx context.Context, u *url.URL, h http.Header, body any, statusErr func(*http.Response, []byte) error) (io.ReadCloser, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(body); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), &b)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "smithy-ai")
	for k, v := range h {
		req.Header[k] = v
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer resp.Body.Close()
		msg, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return nil, err
		}
		return nil, statusErr(resp, msg)
	}
	return resp.Body, nil
}

// unmarshal decodes one event into v. A field of an unexpected type is left at its zero value, so
// one odd field from an OpenAI-compatible server doesn't lose the reply; a broken or non-object
// event is an error.
func unmarshal(b []byte, v any) error {
	err := json.Unmarshal(b, v)
	var te *json.UnmarshalTypeError
	if !errors.As(err, &te) {
		return err
	}
	if t := bytes.TrimSpace(b); len(t) == 0 || t[0] != '{' {
		return fmt.Errorf("the stream sent a JSON %s instead of an object", te.Value)
	}
	return nil
}

// looseString takes any JSON value as text: a string as it is, null as "", the rest as written.
type looseString string

func (s *looseString) UnmarshalJSON(b []byte) error {
	switch {
	case string(b) == "null":
		*s = ""
	case b[0] == '"':
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = looseString(v)
	default:
		*s = looseString(b)
	}
	return nil
}

// looseInt takes a number, also as a string or with a fraction. known is false when the field is
// absent, null or no number.
type looseInt struct {
	n     int64
	known bool
}

func (i *looseInt) UnmarshalJSON(b []byte) error {
	*i = looseInt{}
	var s looseString
	if err := s.UnmarshalJSON(b); err != nil {
		return err
	}
	switch s {
	case "true":
		*i = looseInt{1, true}
	case "false":
		*i = looseInt{0, true}
	default:
		if n, err := strconv.ParseInt(string(s), 10, 64); err == nil {
			*i = looseInt{n, true}
		} else if f, err := strconv.ParseFloat(string(s), 64); err == nil && f > -1<<63 && f < 1<<63 {
			*i = looseInt{int64(f), true}
		}
	}
	return nil
}

// safeP keeps the key out of error texts: a provider or proxy may echo it back.
type safeP struct {
	apiloop.Provider
	key string
}

func (p safeP) Stream(ctx context.Context, r apiloop.Request, onText func(string)) (apiloop.Reply, error) {
	rep, err := p.Provider.Stream(ctx, r, onText)
	// a placeholder key for a local server ("x", "ollama") is no secret and may be any word
	if err == nil || len(p.key) < 8 || !strings.Contains(err.Error(), p.key) {
		return rep, err
	}
	hide := func(e error) error { return errors.New(strings.ReplaceAll(e.Error(), p.key, "[key]")) }
	var se *apiloop.StatusError
	if errors.As(err, &se) && se.Err != nil {
		return rep, &apiloop.StatusError{Code: se.Code, RetryAfter: se.RetryAfter, Err: hide(se.Err)}
	}
	return rep, hide(err)
}
