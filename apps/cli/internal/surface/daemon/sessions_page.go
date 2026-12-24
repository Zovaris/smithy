package daemon

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/tasktree"
)

// maxSessionPage caps one page of GET /v1/sessions?limit=.
const maxSessionPage = 500

// pageSessions is one page of all (newest first, ties by id) for GET /v1/sessions?limit=&cursor=&
// status=&agent=&project=&q=&background=: archived ones only with status=archived, background
// runs only with background=1 and none of them with background=0; the cursor is the last
// row's update time and id, so paging holds while sessions start or change.
func pageSessions(all []*Session, q url.Values) (page []Session, next string, total int) {
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > maxSessionPage {
		limit = maxSessionPage
	}
	status, agent, project := q.Get("status"), q.Get("agent"), q.Get("project")
	background := q.Get("background")
	needle := strings.ToLower(strings.TrimSpace(q.Get("q")))
	var at time.Time
	var atID string
	if c := q.Get("cursor"); c != "" {
		if ns, id, ok := strings.Cut(c, "_"); ok {
			if n, err := strconv.ParseInt(ns, 10, 64); err == nil {
				at, atID = time.Unix(0, n), id
			}
		}
	}
	for _, s := range all {
		if (status == "archived") != s.Archived || (status != "" && status != "archived" && s.Status != status) ||
			(agent != "" && s.Agent != agent) || (project != "" && !InProject(s.Dir, project)) {
			continue
		}
		if background != "" && (background == "1") != strings.HasPrefix(s.ID, tasktree.RunPrefix) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(s.ID+"\x00"+s.Title+"\x00"+s.Agent+"\x00"+s.Model+"\x00"+s.Dir), needle) {
			continue
		}
		total++
		if atID != "" && !pastCursor(s, at, atID) {
			continue
		}
		if len(page) < limit {
			page = append(page, *s)
		} else if next == "" {
			l := page[len(page)-1]
			next = strconv.FormatInt(l.Updated.UnixNano(), 10) + "_" + l.ID
		}
	}
	return page, next, total
}

// pastCursor reports whether s sorts after the cursor row (updated at, id) newest first.
func pastCursor(s *Session, at time.Time, id string) bool {
	if c := s.Updated.Compare(at); c != 0 {
		return c < 0
	}
	return s.ID > id
}
