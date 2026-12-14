package gitx

import (
	"fmt"
	"os"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

// SigCommit is one commit with its signature state as `git log %G?` reports it.
type SigCommit struct {
	SHA, Code, Signer, Subject string
}

// State maps git's %G? letter to signed (G, U), unsigned (N), bad (B) or unknown (X, Y, R, E:
// expired, revoked, or not checkable, such as no allowed signers file).
func (c SigCommit) State() string {
	switch c.Code {
	case "G", "U":
		return "signed"
	case "N":
		return "unsigned"
	case "B":
		return "bad"
	}
	return "unknown"
}

// Signatures lists the commits of a rev range (git log arguments) with their signature state.
func Signatures(dir string, rng ...string) ([]SigCommit, error) {
	args := append([]string{"-C", dir, "log", "--format=%H%x00%G?%x00%GS%x00%s%x1e"}, rng...)
	out, err := ghx.Run("git", args...)
	if err != nil {
		return nil, err
	}
	var cs []SigCommit
	for _, rec := range strings.Split(out, "\x1e") {
		f := strings.Split(strings.TrimLeft(rec, "\n"), "\x00")
		if len(f) != 4 {
			continue
		}
		// git says N (none) when it can't run the signing program (no gpg installed), so a
		// signed commit git could not check is unknown, never unsigned.
		if f[1] == "N" && hasSigHeader(dir, f[0]) {
			f[1] = "E"
		}
		cs = append(cs, SigCommit{f[0], f[1], f[2], f[3]})
	}
	return cs, nil
}

func hasSigHeader(dir, sha string) bool {
	raw, err := ghx.Run("git", "-C", dir, "cat-file", "commit", sha)
	head, _, _ := strings.Cut(raw, "\n\n")
	return err == nil && (strings.Contains(head, "\ngpgsig ") || strings.Contains(head, "\ngpgsig-sha256 "))
}

// SigSummary is the one-line count, e.g. "3 commits: 2 signed, 1 unsigned".
func SigSummary(cs []SigCommit) string {
	n := map[string]int{}
	for _, c := range cs {
		n[c.State()]++
	}
	parts := []string{}
	for _, s := range []string{"signed", "unsigned", "bad", "unknown"} {
		if n[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n[s], s))
		}
	}
	if len(parts) == 0 {
		return "0 commits"
	}
	return fmt.Sprintf("%d commits: %s", len(cs), strings.Join(parts, ", "))
}

func sigLine(c SigCommit) string {
	l := fmt.Sprintf("%-8s %s %s", c.State(), shortSHA(c.SHA), c.Subject)
	if c.Signer != "" {
		l += "  (" + c.Signer + ")"
	}
	return l
}

func notSigned(cs []SigCommit) []SigCommit {
	var bad []SigCommit
	for _, c := range cs {
		if c.State() != "signed" {
			bad = append(bad, c)
		}
	}
	return bad
}

func signaturesMain(args []string) int {
	const p = "smithy commit signatures"
	require, rng := false, []string{}
	for _, a := range args {
		if a == "--require" {
			require = true
		} else {
			rng = append(rng, a)
		}
	}
	if len(rng) == 0 {
		rng = []string{"-n", "20", "HEAD"}
	}
	cs, err := Signatures(".", rng...)
	if err != nil {
		return die(p, "%s", err)
	}
	for _, c := range cs {
		fmt.Println(sigLine(c))
	}
	fmt.Println(SigSummary(cs))
	if require && len(notSigned(cs)) > 0 {
		return 1
	}
	return 0
}

// pullSignaturesOK checks the commits a fast-forward brings in (rng) against
// git.verify_signatures: off passes, warn prints the commits not validly signed and passes,
// require prints them and fails so the caller leaves the branch where it was.
func pullSignaturesOK(rng string) bool {
	mode := config.Get("git.verify_signatures", "off")
	if mode != "warn" && mode != "require" {
		return true
	}
	cs, err := Signatures(".", rng)
	if err != nil {
		fmt.Fprintf(os.Stderr, "smithy: could not check signatures of %s: %v\n", rng, err)
		return mode != "require"
	}
	bad := notSigned(cs)
	if len(bad) == 0 {
		return true
	}
	verb := "warning"
	if mode == "require" {
		verb = "not fast-forwarding"
	}
	fmt.Fprintf(os.Stderr, "smithy: %s: %d of %d new commits in %s are not validly signed (git.verify_signatures %s):\n", verb, len(bad), len(cs), rng, mode)
	for _, c := range bad {
		fmt.Fprintln(os.Stderr, "  "+sigLine(c))
	}
	return mode != "require"
}
