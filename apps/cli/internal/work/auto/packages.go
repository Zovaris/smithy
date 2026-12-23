package auto

import (
	"errors"
	"slices"

	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
)

// MaxPackages is how many new packages a plan may name.
const MaxPackages = 30

// A package as its registry names it, with an optional version: left-pad, @types/bun, zod@4,
// github.com/a/b/v2@v2.1.0. No flag, path, URL or git reference.
var packageRe = lazyre.Lazy(`^@?[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9][A-Za-z0-9._-]*)*(@[A-Za-z0-9][A-Za-z0-9._-]*)?$`)

// PackageName reports whether s can name a package for a package manager and nothing else.
func PackageName(s string) bool {
	if len(s) > 120 || !packageRe.MatchString(s) {
		return false
	}
	// npm and bun read owner/repo as a GitHub repository: only @scope/name and module paths have a slash.
	first, rest, slash := cutSlash(s)
	return !slash || first[0] == '@' && !slices.Contains([]byte(rest), '/') || first[0] != '@' && slices.Contains([]byte(first), '.')
}

func cutSlash(s string) (first, rest string, ok bool) {
	for i := range len(s) {
		if s[i] == '/' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

var errNoIdea = errors.New("this issue does not come from an approved plan, so it can't add packages; ask a person to add them")

// ideaItem runs f on the idea that item of batch builds and saves it.
func ideaItem(batch, item string, f func(*Idea)) error {
	return update(func(st *State) error {
		for _, ls := range st.Launched {
			for _, l := range ls {
				if !l.item(batch, item) {
					continue
				}
				if i, _ := st.ideaOf(l.Source, l.Key, l.URL); i != nil {
					f(i)
					return nil
				}
			}
		}
		return errNoIdea
	})
}

// Packages lists what a person approved for the idea that item of batch builds.
func Packages(batch, item string) (ok []string, err error) {
	err = ideaItem(batch, item, func(i *Idea) { ok = slices.Clone(i.Packages) })
	return ok, err
}

// WantPackages notes the packages a worker asked for that nobody approved.
func WantPackages(batch, item string, names []string) error {
	return ideaItem(batch, item, func(i *Idea) {
		for _, n := range names {
			if PackageName(n) && !slices.Contains(i.Wanted, n) && len(i.Wanted) < MaxPackages {
				i.Wanted = append(i.Wanted, n)
			}
		}
	})
}

// WantedBy are the packages the workers of idea id asked for that nobody allowed yet.
func WantedBy(id string) []string {
	st, err := Load()
	if err != nil || st.Ideas[id] == nil {
		return nil
	}
	return st.Ideas[id].Wanted
}

// AllowWanted approves the packages names of idea id that its workers asked for. Only a person's answer
// to a question that showed them may call it.
func AllowWanted(id string, names []string) error {
	return update(func(st *State) error {
		i := st.Ideas[id]
		if i == nil {
			return nil
		}
		for _, n := range names {
			if k := slices.Index(i.Wanted, n); k >= 0 {
				i.Wanted = slices.Delete(i.Wanted, k, k+1)
				i.Packages = append(i.Packages, n)
			}
		}
		return nil
	})
}
