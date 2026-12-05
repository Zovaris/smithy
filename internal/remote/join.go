package remote

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Invite is what smithy remote on prints for another machine: the URLs that reach the daemon
// (best first), a one-time pairing code, the daemon's id and a name to save it under.
type Invite struct {
	Routes []string
	Code   string
	ID     string
	Name   string
}

// String is the join string: smithy://pair/<code>/<id>/<name>/<url>,<url>. It holds only
// letters, digits and - . : / , so a shell takes it pasted bare (no ? or & to quote).
func (i Invite) String() string {
	return "smithy://pair/" + i.Code + "/" + i.ID + "/" + i.Name + "/" + strings.Join(i.Routes, ",")
}

// ErrNeedsCode is a daemon that answers but does not let this machine in without pairing.
var ErrNeedsCode = errors.New("this daemon needs a pairing code: run smithy remote on there and paste the join string it prints")

// ParseInvite reads a join string, or a daemon URL with the code as a second argument.
func ParseInvite(s, code string) (Invite, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "ssh://") {
		return Invite{}, errors.New("ssh joins are not available yet; use the join string smithy remote on prints")
	}
	var inv Invite
	if rest, ok := strings.CutPrefix(s, "smithy://"); ok {
		parts := strings.SplitN(strings.TrimPrefix(rest, "pair/"), "/", 4)
		if !strings.HasPrefix(rest, "pair/") || len(parts) != 4 {
			return Invite{}, fmt.Errorf("bad join string %q: smithy://pair/<code>/<id>/<name>/<url>", s)
		}
		inv.Code, inv.ID, inv.Name = parts[0], parts[1], parts[2]
		for _, r := range strings.Split(parts[3], ",") {
			c, err := CleanURL(r)
			if err != nil {
				return Invite{}, err
			}
			inv.Routes = append(inv.Routes, c)
		}
	} else {
		c, err := CleanURL(s)
		if err != nil {
			return Invite{}, fmt.Errorf("bad join string %q: paste what smithy remote on printed, or a daemon url", s)
		}
		inv.Routes = []string{c}
	}
	if len(inv.Routes) == 0 {
		return Invite{}, fmt.Errorf("bad join string %q: it names no url", s)
	}
	if code != "" {
		inv.Code = code
	}
	if inv.Code != "" {
		inv.Code = NormalizeCode(inv.Code)
	}
	if inv.Name == "" {
		inv.Name = nameFor(inv.Routes[0])
	}
	return inv, nil
}

// nameFor is a server name from a URL: the first DNS label, or the IP with dashes.
func nameFor(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "server"
	}
	h := u.Hostname()
	if net.ParseIP(h) != nil {
		return strings.NewReplacer(".", "-", ":", "-").Replace(h)
	}
	h, _, _ = strings.Cut(h, ".")
	return h
}

func cleanName(n string) string {
	n = strings.ToLower(strings.TrimSpace(n))
	var b strings.Builder
	for _, r := range n {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	n = strings.Trim(b.String(), "-._")
	if len(n) > 36 {
		n = n[:36]
	}
	if n == "" || n == Local {
		n = "server"
	}
	return n
}

// Join reaches the daemon an invite names on its first route that answers (and carries the
// invite's id), pairs with the code (or checks this machine is let in without one), saves it
// with every route and, with makeDefault, makes it the default. host names this machine there.
func Join(ctx context.Context, path string, inv Invite, host string, makeDefault bool) (Server, error) {
	var picked string
	var h Hello
	var tried []string
	for _, r := range inv.Routes {
		got, err := hello(ctx, nil, r, 4*time.Second)
		if err != nil {
			tried = append(tried, r+": "+err.Error())
			continue
		}
		if inv.ID != "" && got.ID != "" && got.ID != inv.ID {
			return Server{}, fmt.Errorf("%s answers as another smithy daemon (id %s, the join string says %s); not sending the code", r, got.ID, inv.ID)
		}
		picked, h = r, got
		break
	}
	if picked == "" {
		return Server{}, fmt.Errorf("no route answers: %s", strings.Join(tried, "; "))
	}
	s := Server{Name: cleanName(inv.Name), URL: picked, Routes: inv.Routes, ID: h.ID}
	if len(s.Routes) == 1 {
		s.Routes = nil
	}
	if inv.Code != "" {
		tok, err := Pair(ctx, picked, inv.Code, host)
		for n := 2; err != nil && strings.Contains(err.Error(), "already paired") && n <= 9; n++ {
			tok, err = Pair(ctx, picked, inv.Code, host+"-"+strconv.Itoa(n))
		}
		if err != nil {
			return Server{}, err
		}
		s.Token = tok
	} else {
		var v struct{}
		if err := getJSON(ctx, nil, picked, "/v1/setup", "", 4*time.Second, &v); err != nil {
			if strings.Contains(err.Error(), "401") {
				return Server{}, ErrNeedsCode
			}
			return Server{}, err
		}
	}
	err := edit(path, func(l *List) error {
		base, n := s.Name, 2
		for {
			i := slices.IndexFunc(l.Servers, func(x Server) bool { return x.Name == s.Name })
			if i < 0 {
				l.Servers = append(l.Servers, s)
				break
			}
			old := l.Servers[i]
			if old.URL == s.URL || (s.ID != "" && old.ID == s.ID) {
				l.Servers[i] = s
				break
			}
			s.Name = base + "-" + strconv.Itoa(n)
			n++
		}
		if makeDefault {
			l.Default = s.Name
		}
		return nil
	})
	return s, err
}

// FirstRoute is the first of s's URLs that answers hello within timeout, or s.URL when none does.
func FirstRoute(ctx context.Context, s Server, timeout time.Duration) string {
	if len(s.Routes) == 0 {
		return s.URL
	}
	for _, u := range append([]string{s.URL}, s.Routes...) {
		if _, err := hello(ctx, nil, u, timeout); err == nil {
			return u
		}
	}
	return s.URL
}
