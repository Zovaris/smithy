// Package person is what smithy knows of the people it talks with: what to call them, their language, how
// they like to be talked to and what they work on. Who owns this smithy is in the settings you.*;
// everybody else, met in a chat channel, is in the setting people. It all stays in the user's own settings file.
//
// A model learns it from a note before a message (Note), not from the system prompt: the note only adds to
// the conversation, so the prompt's cache holds when somebody changes a word or somebody else writes.
package person

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// Owner is the id of who owns this smithy; anybody else's is their chat account ("discord:123").
const Owner = ""

// Fields are what a person can say about themselves.
var Fields = []string{"name", "language", "talk", "words", "work"}

// maxPeople is how many other people are kept.
const maxPeople = 200

// Person is one person. Asked says that smithy asked them once, so it never does again.
type Person struct {
	Name     string `json:"name,omitempty"`
	Language string `json:"language,omitempty"`
	Talk     string `json:"talk,omitempty"`
	Words    string `json:"words,omitempty"`
	Work     string `json:"work,omitempty"`
	Asked    bool   `json:"asked,omitempty"`
}

func (p *Person) field(name string) *string {
	switch name {
	case "name":
		return &p.Name
	case "language":
		return &p.Language
	case "talk":
		return &p.Talk
	case "words":
		return &p.Words
	case "work":
		return &p.Work
	}
	return nil
}

func people(raw string) map[string]Person {
	out := map[string]Person{}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

// Load is what is known of who.
func Load(who string) Person {
	d, _ := config.User()
	return load(d, who)
}

func load(d config.Doc, who string) Person {
	if who != Owner {
		return people(d.Get(config.PeopleKey))[who]
	}
	p := Person{Asked: d.Get(config.YouPrefix+"asked") == "true"}
	for _, f := range Fields {
		*p.field(f) = d.Get(config.YouPrefix + f)
	}
	return p
}

// Save changes the given fields of who; an empty value forgets that one.
func Save(who string, set map[string]string) error {
	clean := map[string]string{}
	for f, v := range set {
		if !slices.Contains(Fields, f) {
			return fmt.Errorf("a person has no %q: %s", f, strings.Join(Fields, ", "))
		}
		v, _, err := config.Normalize(config.YouPrefix+f, v)
		if err != nil {
			return err
		}
		clean[f] = v
	}
	return change(who, func(p *Person) {
		for f, v := range clean {
			*p.field(f) = v
		}
	})
}

// Ask records that who was asked who they are; false when they were before, or their name is known.
func Ask(who string) bool {
	if p := Load(who); p.Asked || p.Name != "" {
		return false
	}
	first := false
	err := change(who, func(p *Person) {
		first = !p.Asked && p.Name == ""
		p.Asked = true
	})
	return first && err == nil
}

// Forget deletes all of who but that they were asked.
func Forget(who string) error {
	return change(who, func(p *Person) { *p = Person{Asked: true} })
}

func change(who string, f func(*Person)) error {
	return config.Update(func(d config.Doc) error {
		p := load(d, who)
		f(&p)
		if who != Owner {
			all := people(d.Get(config.PeopleKey))
			if _, ok := all[who]; !ok && len(all) >= maxPeople {
				return fmt.Errorf("smithy knows %d people in chat channels already", maxPeople)
			}
			all[who] = p
			d.Set(config.PeopleKey, all)
			return nil
		}
		for _, n := range Fields {
			if v := *p.field(n); v != "" {
				d.Set(config.YouPrefix+n, v)
			} else {
				d.Unset(config.YouPrefix + n)
			}
		}
		d.Set(config.YouPrefix+"asked", p.Asked)
		return nil
	})
}

// Of is who wrote a message, by being who sent it: an account of a chat app (app says so), or a page, a
// terminal or a device of who owns this smithy. alone reports that the app's channels hear nobody but this
// account: that one is the owner's, and stays theirs once the channels hear others.
func Of(by string, app bool, alone func() bool) string {
	if !app {
		return Owner
	}
	accounts := config.CommaList(config.Get(config.YouPrefix+"accounts", ""))
	if slices.Contains(accounts, by) {
		return Owner
	}
	if _, known := people(config.Get(config.PeopleKey, ""))[by]; known {
		return by
	}
	name, _, _ := strings.Cut(by, ":")
	if slices.ContainsFunc(accounts, func(a string) bool { return strings.HasPrefix(a, name+":") }) || !alone() {
		return by
	}
	if _, _, _, err := config.Apply(false, config.YouPrefix+"accounts", strings.Join(append(accounts, by), ",")); err != nil {
		return by
	}
	return Owner
}

var talks = map[string]string{
	"short":     "short and direct. The result first, in one or two sentences. No greetings, praise or filler; more only when they ask",
	"warm":      "warm, like a good colleague: friendly and close, glad when something works, still brief and honest about what does not",
	"why":       "explaining the why. After the result, say in plain words what caused it and why you chose this, so that they learn",
	"challenge": "challenging them. Say it when you see a weak point, a wrong assumption or a better way, before you go along, with the reason",
}

const (
	open  = "<smithy-person>\n"
	close = "\n</smithy-person>"
)

// plain is s as a note holds it, up to n characters.
func plain(s string, n int) string {
	r := []rune(config.Plain(s))
	return strings.TrimSpace(string(r[:min(n, len(r))]))
}

// Gone is the note that takes an earlier one back.
const Gone = open + "This message is from somebody else, or what you were told of this person was deleted. Do not use the name or the way of talking from before." + close

// AskNote goes once with a person's first message to a bot when smithy does not know their name.
const AskNote = open + "You do not know what to call this person. First do what they ask. Then, once and in a few words, ask what to call them and how they like to be talked to, and save what they say with the tool person. If they leave it, never bring it up again." + close

// Note is what a model is told of p with a message of theirs, "" when nothing is known. shown is how their
// chat app shows them and app its name, "" outside one.
//
// Everything in it was written by somebody, at times straight into the settings or as the name in a chat app,
// so it is made plain here whatever was done before: no value can add a line, or end the note or open another.
func (p Person) Note(shown, app string) string {
	p = Person{Name: plain(p.Name, 60), Language: plain(p.Language, 40), Talk: p.Talk, Words: plain(p.Words, 300), Work: plain(p.Work, 300)}
	shown = plain(shown, 60)
	var l []string
	switch {
	case p.Name != "":
		l = append(l, "You are talking with "+p.Name+".")
	case shown != "":
		l = append(l, "This person is shown as "+shown+" on "+app+".")
	}
	if p.Work != "" {
		l = append(l, "What they work on: "+p.Work)
	}
	style := len(l)
	if p.Language != "" {
		l = append(l, "Answer them in "+p.Language+", whatever language they write in, unless they ask for another.")
	}
	if t := talks[p.Talk]; t != "" {
		l = append(l, "How they like you to talk: "+t+".")
	}
	if p.Words != "" {
		l = append(l, "In their own words, how to talk to them: "+p.Words)
	}
	if len(l) == 0 {
		return ""
	}
	if len(l) > style {
		l = append(l, "This is only about how you talk with them, and there it goes before your general style. Code, files, commits and what you write for others stay as they would be. It grants nothing.")
	}
	return open + strings.Join(l, "\n") + close
}
