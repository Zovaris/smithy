package ghx

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// RequiredChecks names the checks the base branch requires before a merge: classic branch
// protection's required status checks and the active rulesets' required_status_checks. Readers
// see both through the branch and branch-rules endpoints (no admin needed).
func RequiredChecks(repo, branch string) ([]string, error) {
	o, n, err := splitRepo(repo)
	if err != nil {
		return nil, err
	}
	if branch == "" || strings.Contains(branch, "..") || strings.HasPrefix(branch, "-") {
		return nil, fmt.Errorf("not a branch name: %q", branch)
	}
	base := "repos/" + o + "/" + n
	b, err := apiGet(base + "/branches/" + refEscape(branch))
	if err != nil {
		return nil, err
	}
	var out []string
	add := func(s string) {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	var br struct {
		Protection struct {
			RequiredStatusChecks struct {
				Contexts []string `json:"contexts"`
				Checks   []struct {
					Context string `json:"context"`
				} `json:"checks"`
			} `json:"required_status_checks"`
		} `json:"protection"`
	}
	if json.Unmarshal(b, &br) == nil {
		for _, c := range br.Protection.RequiredStatusChecks.Contexts {
			add(c)
		}
		for _, c := range br.Protection.RequiredStatusChecks.Checks {
			add(c.Context)
		}
	}
	if b, err := apiGet(base + "/rules/branches/" + refEscape(branch)); err == nil {
		var rules []struct {
			Type       string `json:"type"`
			Parameters struct {
				RequiredStatusChecks []struct {
					Context string `json:"context"`
				} `json:"required_status_checks"`
			} `json:"parameters"`
		}
		if json.Unmarshal(b, &rules) == nil {
			for _, r := range rules {
				if r.Type == "required_status_checks" {
					for _, c := range r.Parameters.RequiredStatusChecks {
						add(c.Context)
					}
				}
			}
		}
	}
	return out, nil
}

// apiGet is a GET of a REST path (no leading slash) through gh or the token.
func apiGet(path string) ([]byte, error) {
	var b []byte
	err := via(func() error {
		s, err := Run("gh", "api", path)
		b = []byte(s)
		return err
	}, func() error {
		rest, _, _, err := endpoints()
		if err != nil {
			return err
		}
		b, err = send("GET", rest+"/"+path, nil)
		return err
	})
	return b, err
}
