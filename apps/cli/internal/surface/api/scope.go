package api

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

type scopeKey struct{}

// AllProjects is the Tasks dir that reads every known project's task lists.
const AllProjects = "*"

// InProject narrows the project-scoped reads made with ctx (Stats, Plans, Workflows, Schedules,
// Usage, Tasks) to the project at dir; "" leaves them over every project.
func InProject(ctx context.Context, dir string) context.Context {
	return context.WithValue(ctx, scopeKey{}, dir)
}

// ProjectOf is the project InProject set on ctx, "" for every project.
func ProjectOf(ctx context.Context) string {
	d, _ := ctx.Value(scopeKey{}).(string)
	return d
}

// scoped adds ?dir=<project> to path when ctx names one.
func scoped(ctx context.Context, path string) string {
	d := ProjectOf(ctx)
	if d == "" {
		return path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "dir=" + url.QueryEscape(d)
}

// zoned adds ?tz=<this machine's zone> to path, so a daemon elsewhere counts days as they are here.
func zoned(path string) string {
	return path + "&tz=" + url.QueryEscape(text.ZoneName(time.Now()))
}
