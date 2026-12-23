package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestChannelAndBotCalls(t *testing.T) {
	t.Parallel()
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var q struct {
			Rev, Token string
			Channel    struct{ Name string }
		}
		_ = json.Unmarshal(b, &q)
		got = append(got, r.Method+" "+r.URL.EscapedPath()+" "+q.Rev+q.Token+q.Channel.Name)
		if q.Channel.Name == "bad" {
			w.WriteHeader(400)
			w.Write([]byte(`{"field":"name","error":"taken"}`))
			return
		}
		w.Write([]byte(`{"key":"k","restart":true}`))
	}))
	defer srv.Close()
	c, ctx := &Client{Base: srv.URL}, context.Background()
	for _, call := range []func() (ChannelsSaved, error){
		func() (ChannelsSaved, error) {
			return c.SaveChannel(ctx, ChannelEdit{Rev: "r", Channel: Channel{Name: "a"}})
		},
		func() (ChannelsSaved, error) { return c.RemoveChannel(ctx, ChannelEdit{Rev: "r"}) },
		func() (ChannelsSaved, error) { return c.SaveBot(ctx, "slack", "a/b", BotTokens{Token: "t"}) },
		func() (ChannelsSaved, error) { return c.RemoveBot(ctx, "slack", "b") },
	} {
		if s, err := call(); err != nil || s.Key != "k" || !s.Restart {
			t.Errorf("answer %+v %v", s, err)
		}
	}
	want := []string{"POST /v1/connect/channels ra", "DELETE /v1/connect/channels r", "PUT /v1/connect/bots/slack/a%2Fb t", "DELETE /v1/connect/bots/slack/b "}
	if !slices.Equal(got, want) {
		t.Errorf("requests %q", got)
	}
	_, err := c.SaveChannel(ctx, ChannelEdit{Channel: Channel{Name: "bad"}})
	var fe *FieldError
	if !errors.As(err, &fe) || fe.Field != "name" || fe.Error() != "taken" {
		t.Errorf("refused change: %v", err)
	}
}
