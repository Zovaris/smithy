package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/board"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
)

// chatSession is the session that holds key, when a person started it in a chat: its child sessions have no
// instructions and get none of the chat tools.
func (sv *Server) chatSession(key string) (Session, error) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	l, err := sv.senderLocked(key)
	if err != nil {
		return Session{}, err
	}
	if l.s.Instructions == "" {
		return Session{}, fmt.Errorf("%w: only the session of a chat thread does this", errBusDenied)
	}
	return l.s, nil
}

// busTool is a tool of a chat session over the bus: do runs it for the session whose key the request holds.
func busTool[Q any](do func(ctx context.Context, key string, q Q) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var q Q
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&q); err != nil {
			writeJSON(w, 400, map[string]string{"error": "the body is not what this tool takes"})
			return
		}
		said, err := do(r.Context(), r.Header.Get(api.BusKeyHeader), q)
		if err != nil {
			busErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]string{"text": said})
	}
}

// Model, Merge, Issue, Routine, Wake, Bot and Person are the chat tools for an API session in the daemon itself.
func (l localTasker) Model(ctx context.Context, q api.ModelReq) (string, error) {
	return l.sv.NameModel(ctx, l.key, q)
}

func (l localTasker) Merge(ctx context.Context, q api.MergeReq) (string, error) {
	return l.sv.MergePR(ctx, l.key, q)
}

func (l localTasker) Issue(ctx context.Context, q api.IssueReq) (string, error) {
	return l.sv.MakeIssue(ctx, l.key, q)
}

func (l localTasker) Routine(ctx context.Context, q api.RoutineReq) (string, error) {
	return l.sv.Routine(ctx, l.key, q)
}

func (l localTasker) Wake(ctx context.Context, q api.WakeReq) (string, error) {
	return l.sv.Wake(ctx, l.key, q)
}

func (l localTasker) Bot(ctx context.Context, q api.BotReq) (string, error) {
	return l.sv.Bot(ctx, l.key, q)
}

func (l localTasker) Person(ctx context.Context, q api.PersonReq) (string, error) {
	return l.sv.Person(ctx, l.key, q)
}

// MakeIssue is the tool issue: it files an issue in the tracker of the session's project, where it waits
// for a person. The session never sees the tracker's key.
func (sv *Server) MakeIssue(_ context.Context, key string, q api.IssueReq) (string, error) {
	s, err := sv.chatSession(key)
	if err != nil {
		return "", err
	}
	q.Title, q.Body = line1(q.Title, 200), strings.TrimSpace(q.Body)
	if q.Title == "" {
		return "", fmt.Errorf("%w: an issue needs a title", errBadRequest)
	}
	if why := proof.Secret(q.Title + "\n" + q.Body); why != "" {
		return "", fmt.Errorf("%w: it looks like it carries a secret (%s); leave that out", errBadRequest, why)
	}
	team, err := linear.Team(s.Dir)
	if err != nil {
		return "", err
	}
	set, _ := auto.LoadSettings() // the names are read even when another setting is wrong
	if team == "" {
		n, err := board.New(sv.st).Add(board.Task{Title: q.Title, Body: q.Body, Labels: []string{board.IntakeLabel}})
		if err != nil {
			return "", err
		}
		return "Created B-" + strconv.FormatInt(n, 10) + " on smithy's board. It waits: smithy auto builds it once its label " + board.IntakeLabel + " is replaced with " + set.Label + ".", nil
	}
	var avoid []string
	for _, k := range []string{"auto.statuses", "auto.spec_statuses", "auto.spec_review_status"} {
		avoid = append(append(avoid, splitList(config.GetIn(s.Dir, k, ""))...), splitList(config.Get(k, ""))...)
	}
	id, link, err := linear.Create(linear.NewIssue{Team: team, Title: q.Title, Body: q.Body, Avoid: avoid, Projects: splitList(config.GetIn(s.Dir, "linear.project", ""))})
	if err != nil {
		return "", err
	}
	approve := "it gets the label " + set.Label
	if len(set.Statuses) > 0 {
		approve = "a person moves it to " + set.Statuses[0]
	}
	return "Created " + id + ": " + cmp.Or(link, "no link") + ". It waits: smithy auto builds it once " + approve + ".", nil
}
