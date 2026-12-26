package connect

import (
	"regexp"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// An agent answers in Markdown. Its answers (KindChat) keep it, in the form each app reads; every
// other note is plain text that may come from an issue, so its Markdown is escaped.

var (
	mdLink = regexp.MustCompile(`!?\[([^\]\n]*)\]\(<?([^)\s>]+)>?[^)\n]*\)`)
	mdBold = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	mdHead = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*#*$`)
)

// chatLines gives each line of an answer to code (inside a ``` block, fences too) or prose, cleaned
// but with its indent.
func chatLines(s string, code, prose func(string) string) string {
	var out []string
	fenced := false
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimRight(text.StripEscapes(strings.ReplaceAll(l, "\t", "    "), false), " ")
		fence := strings.HasPrefix(strings.TrimSpace(l), "```")
		if fenced || fence {
			l = code(l)
		} else {
			l = prose(l)
		}
		if fence {
			fenced = !fenced
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// outsideCode gives f the parts of line l that are not `code`, and code the others.
func outsideCode(l string, code, f func(string) string) string {
	parts := strings.Split(l, "`")
	if len(parts)%2 == 0 { // a lone backtick opens nothing
		return f(l)
	}
	for i, p := range parts {
		if i%2 == 0 {
			parts[i] = f(p)
		} else {
			parts[i] = code(p)
		}
	}
	return strings.Join(parts, "")
}

// showLinks writes every link with its address, so a text can't hide where it goes.
func showLinks(s string) string {
	return mdLink.ReplaceAllStringFunc(s, func(m string) string {
		p := mdLink.FindStringSubmatch(m)
		if p[1] == "" || p[1] == p[2] {
			return p[2]
		}
		return p[1] + " (" + p[2] + ")"
	})
}

func same(s string) string { return s }

func ticked(s string) string { return "`" + s + "`" }

// chatDiscord is an answer for Discord, which reads Markdown. No mention in it notifies anyone
// (allowed_mentions).
func chatDiscord(s string) string {
	return chatLines(s, same, func(l string) string { return outsideCode(l, ticked, showLinks) })
}

// chatSlack is an answer for a markdown block. A mention would notify, so it is broken up.
func chatSlack(s string) string {
	return strings.NewReplacer("<!", "<\u200b!", "<@", "<\u200b@", "<#", "<\u200b#").Replace(chatDiscord(s))
}

// chatTelegram is an answer as the HTML Telegram takes.
func chatTelegram(s string) string {
	var b strings.Builder
	open := false
	for i, l := range strings.Split(chatLines(s,
		func(l string) string { return "\x00" + l },
		func(l string) string {
			if m := mdHead.FindStringSubmatch(l); m != nil {
				l = "**" + strings.ReplaceAll(m[1], "**", "") + "**"
			}
			return outsideCode(l, func(c string) string { return "<code>" + tgEsc(c) + "</code>" }, func(p string) string {
				return mdBold.ReplaceAllString(tgEsc(showLinks(p)), "<b>$1</b>")
			})
		}), "\n") {
		if i > 0 {
			b.WriteByte('\n')
		}
		c, code := strings.CutPrefix(l, "\x00")
		switch {
		case !code:
			b.WriteString(l)
		case strings.HasPrefix(strings.TrimSpace(c), "```"):
			b.WriteString(map[bool]string{false: "<pre>", true: "</pre>"}[open])
			open = !open
		default:
			b.WriteString(tgEsc(c))
		}
	}
	if open {
		b.WriteString("</pre>")
	}
	return b.String()
}

// keepFence closes a code block that a chunk of an answer cuts, and opens it again in the rest.
func keepFence(chunk, rest string) (string, string) {
	open := ""
	for _, l := range strings.Split(chunk, "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "```") {
			if open == "" {
				open = t
			} else {
				open = ""
			}
		}
	}
	if open == "" || rest == "" {
		return chunk, rest
	}
	if len(open) > 30 { // not a language: repeating it could take the whole next chunk
		open = "```"
	}
	return chunk + "\n```", open + "\n" + rest
}
