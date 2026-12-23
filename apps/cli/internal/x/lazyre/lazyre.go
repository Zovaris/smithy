// Package lazyre holds regular expressions that compile on first use. A package-level
// regexp.MustCompile runs at program start, in every command, even one that never matches
// anything; across the packages that define them that was about 2 ms of startup and 0.5 MB of
// heap for `smithy --version`.
package lazyre

import (
	"regexp"
	"sync"
)

// Regexp is a pattern compiled on its first method call. It is safe for concurrent use.
type Regexp struct {
	pat  string
	once sync.Once
	re   *regexp.Regexp
}

// Lazy returns the pattern pat, compiled when first used. It panics on a bad pattern at that
// point, as regexp.MustCompile does, so a bad pattern still fails the first test that runs it.
func Lazy(pat string) *Regexp { return &Regexp{pat: pat} }

func (r *Regexp) get() *regexp.Regexp {
	r.once.Do(func() { r.re = regexp.MustCompile(r.pat) })
	return r.re
}

// FindStringIndex returns the start and end of the first match in s, or nil.
func (r *Regexp) FindStringIndex(s string) []int { return r.get().FindStringIndex(s) }

// FindStringSubmatchIndex returns the start and end of the first match in s and of its groups, or nil.
func (r *Regexp) FindStringSubmatchIndex(s string) []int { return r.get().FindStringSubmatchIndex(s) }

// MatchString reports whether s contains a match.
func (r *Regexp) MatchString(s string) bool { return r.get().MatchString(s) }

// FindStringSubmatch returns the leftmost match and its submatches, or nil.
func (r *Regexp) FindStringSubmatch(s string) []string { return r.get().FindStringSubmatch(s) }

// ReplaceAllString replaces every match of r in src with repl, expanding $ references.
func (r *Regexp) ReplaceAllString(src, repl string) string {
	return r.get().ReplaceAllString(src, repl)
}

// FindAllStringSubmatch returns the first n matches (all for -1) with their submatches.
func (r *Regexp) FindAllStringSubmatch(s string, n int) [][]string {
	return r.get().FindAllStringSubmatch(s, n)
}
