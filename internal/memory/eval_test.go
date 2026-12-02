//go:build harness

package memory

import (
	"fmt"
	"strings"
	"testing"
)

// recall is the memory recall eval (TK-115): realistic memories, each with the tags an agent
// would write, and a later query that paraphrases it, plus the 2 extra phrasings the
// memory_search description asks the agent to try. Every memory is a distractor for the others.
type pair struct{ body, tags, query, alt1, alt2 string }

var recall = []pair{
	{"Use Postgres for new services.", "database db sql storage", "which database should I pick?", "postgres or mysql", "db choice for a new service"},
	{"The user wants replies short and plain, no filler.", "style tone verbosity concise", "how verbose should my answers be?", "reply style", "tone preference"},
	{"Never push branches named claude/...; branch names come from smithy names branch.", "git branch naming", "what should I call the git branch?", "branch name convention", "naming branches"},
	{"main is protected: changes land only through PRs with green CI.", "git merge protected ci", "can I commit straight to main?", "push to main", "protected branch rules"},
	{"Run bash tests/run.sh before pushing.", "tests ci check verify", "how do I run the test suite?", "run tests", "check before push"},
	{"Go code uses the standard library only, except internal/tui.", "dependencies go stdlib packages", "can I add a third-party Go module?", "go dependency policy", "allowed libraries"},
	{"Skill text and outputs are always in English.", "language localization i18n", "should I translate the output to Spanish?", "language of skill text", "localize output"},
	{"Do not put model names in commits or PR descriptions.", "git commit pr hygiene", "what goes in a commit message?", "commit message rules", "pr description"},
	{"Deploys go through staging first, then production after a smoke test.", "release deploy rollout", "how do we ship to prod?", "deployment process", "release steps"},
	{"The web UI is Preact built with Vite; bun runs the type check.", "frontend web react ui", "what frontend framework do we use?", "web ui stack", "react or preact"},
	{"The user is on macOS with zsh.", "os shell machine environment", "what operating system is this?", "user platform", "which shell"},
	{"Prefer table-driven tests in Go.", "testing style go", "how should I structure unit tests?", "test layout", "go test style"},
	{"Secrets live in the OS keychain via smithy auth, never in .env files.", "credentials api keys tokens", "where do I store the API key?", "secret storage", "credentials location"},
	{"Linear workspace keys start with TK.", "issues tickets tracker", "what's the issue tracker prefix?", "ticket ids", "linear project key"},
	{"Big work merges into a release/* branch the maintainer reviews, never straight to main.", "git merge review release", "where should a large feature PR target?", "pr base branch", "release branch workflow"},
	{"Use slog for structured logging.", "logs logger observability", "which logger should I use?", "logging library", "how to log"},
	{"The CHANGELOG gets an entry under Unreleased for every change.", "changelog release notes docs", "do I need to update release notes?", "changelog rules", "unreleased section"},
	{"Dependencies are always bumped to their latest release.", "deps versions upgrade", "should I pin an older version of a library?", "dependency versions", "upgrade policy"},
	{"The user dislikes emojis in output.", "style formatting", "can I add emoji to the summary?", "emoji usage", "output decoration"},
	{"API handlers return JSON errors as {\"error\": msg}.", "http api errors response", "what error format do endpoints use?", "error response shape", "json error"},
	{"Timeouts for external HTTP calls are 30 seconds.", "http network client", "how long before a request gives up?", "request timeout", "http client deadline"},
	{"The daemon listens on port 7477 on loopback only.", "server network address", "what port does the server use?", "daemon port", "listen address"},
	{"Screenshots of UI changes go in the PR before calling it done.", "ui review evidence verify", "how do I prove a UI change works?", "ui verification", "pr screenshots"},
	{"Use haiku at low effort for live agent tests to save cost.", "cheap model testing cost", "which model for integration tests?", "test model", "cheap agent runs"},
	{"Indent with tabs; gofmt decides formatting.", "format style lint", "spaces or tabs?", "code formatting", "indentation"},
	{"Every ADR gets a number and lives in docs/adr.", "architecture decision docs", "where do I record a design decision?", "adr location", "decision record"},
	{"Prefer SQLite FTS5 over a vector database for local search.", "search retrieval embeddings", "do we need a vector DB?", "semantic search", "search engine choice"},
	{"Billing runs nightly at 02:00 UTC via cron.", "schedule jobs batch", "when does the invoice job run?", "billing schedule", "nightly cron"},
	{"The user's name for the project is smithy.", "project naming", "what is this project called?", "project name", "repo name"},
	{"Feature flags are read from config, not env vars.", "settings configuration toggles", "how do I turn a feature on?", "feature flag", "config toggle"},
}

var distractors = []string{
	"Postgres connection pool size is 20.", "The TUI uses Bubble Tea v2.", "Workers run as background subagents.",
	"Archive merged workers after the batch.", "The release asset is one binary per platform.", "Windows uses smithy.cmd.",
	"Avoid feature creep; few concepts.", "Keep AGENTS.md light.", "Ripgrep is bundled with releases.", "The demo runs in CI on main only.",
}

func hitAt5(t *testing.T, tags bool, queries func(i int) []string) int {
	return hitAt5Of(t, recall, tags, queries)
}

func hitAt5Of(t *testing.T, recall []pair, tags bool, queries func(i int) []string) int {
	s, _ := open(t)
	ids := make([]int64, len(recall))
	for i, r := range recall {
		m := Memory{Scope: Project, Project: "p", Body: r.body}
		if tags {
			m.Tags = r.tags
		}
		got, _, err := s.Add(m, me)
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = got.ID
	}
	for _, d := range distractors {
		if _, _, err := s.Add(Memory{Scope: Project, Project: "p", Body: d}, me); err != nil {
			t.Fatal(err)
		}
	}
	hits := 0
	for i := range recall {
		found := false
		for _, q := range queries(i) {
			got, err := s.Search(Query{Text: q, Project: "p", Limit: 5, NoUse: true}, me)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range got {
				found = found || m.ID == ids[i]
			}
		}
		if found {
			hits++
		} else if testing.Verbose() {
			t.Logf("miss (tags=%v): %q", tags, recall[i].query)
		}
	}
	return hits
}

// TestRecallEval prints hit@5 per arm: plain FTS5, with agent-written tags, and tags plus the
// two extra phrasings. It fails only if the shipped arm (tags + phrasings) drops under 80%.
func TestRecallEval(t *testing.T) {
	t.Parallel()
	n := len(recall)
	one := func(i int) []string { return []string{recall[i].query} }
	three := func(i int) []string { return []string{recall[i].query, recall[i].alt1, recall[i].alt2} }
	plain, tagged, expanded := hitAt5(t, false, one), hitAt5(t, true, one), hitAt5(t, true, three)
	pct := func(h int) string { return fmt.Sprintf("%d/%d (%.0f%%)", h, n, 100*float64(h)/float64(n)) }
	t.Logf("recall hit@5 over %d memories + %d distractors: fts5 %s; + tags %s; + tags and 3 phrasings %s",
		n, len(distractors), pct(plain), pct(tagged), pct(expanded))
	if expanded*5 < n*4 {
		t.Fatalf("shipped arm recall %s is under 80%%", pct(expanded))
	}
}

// cross is the cross-language eval: an English memory, the English-only tags agents wrote before
// (tags), the bilingual tags plus synonyms the memory_add description now asks for (alt2), a
// Spanish query (query) and the English rephrasing memory_search asks for after a miss (alt1).
var cross = []pair{
	{"Skill text and outputs are always in English.", "language spanish english", "idioma de las respuestas", "output language", "language idioma spanish español english inglés localization traducción"},
	{"The user wants replies short and plain, no filler.", "style tone verbosity", "respuestas cortas", "reply length", "style estilo tone tono concise breve corto short"},
	{"Use Postgres for new services.", "database db sql", "qué base de datos uso", "which database", "database base datos db sql postgres"},
	{"Run bash tests/run.sh before pushing.", "tests ci check", "cómo corro las pruebas", "run the tests", "tests pruebas ci check verificar run correr"},
	{"Secrets live in the OS keychain via smithy auth, never in .env files.", "credentials api keys tokens", "dónde guardo la clave de la API", "where to store the api key", "credentials credenciales contraseñas keys claves tokens"},
	{"Never push branches named claude/...; branch names come from smithy names branch.", "git branch naming", "nombre de la rama", "branch name", "git branch rama naming nombre"},
	{"Deploys go through staging first, then production after a smoke test.", "release deploy rollout", "cómo despliego a producción", "deploy to production", "deploy despliegue release producción production rollout"},
	{"The CHANGELOG gets an entry under Unreleased for every change.", "changelog release notes", "notas de versión", "release notes", "changelog notas versión release notes cambios"},
	{"The user is on macOS with zsh.", "os shell machine", "qué sistema operativo usa", "operating system", "os sistema operativo shell machine máquina"},
	{"Configuration lives in settings.json; feature flags are read from it.", "settings config toggles", "configuración de las funciones", "feature configuration", "settings configuración config toggles funciones"},
	{"Timeouts for external HTTP calls are 30 seconds.", "http network client", "tiempo de espera de las peticiones", "request timeout", "http timeout tiempo espera peticiones network red"},
	{"The user dislikes emojis in output.", "style formatting", "puedo usar emojis", "emoji in output", "style emoji emojis estilo formato formatting"},
}

// TestCrossLanguageRecall prints hit@5 for Spanish queries on English memories: English-only tags
// and one query (before), then bilingual tags plus an English rephrasing (the shipped guidance).
func TestCrossLanguageRecall(t *testing.T) {
	t.Parallel()
	n := len(cross)
	bi := make([]pair, n)
	for i, c := range cross {
		bi[i] = c
		bi[i].tags = c.alt2
	}
	one := func(i int) []string { return []string{cross[i].query} }
	two := func(i int) []string { return []string{cross[i].query, cross[i].alt1} }
	pct := func(h int) string { return fmt.Sprintf("%d/%d (%.0f%%)", h, n, 100*float64(h)/float64(n)) }
	en, en2, b, b2 := hitAt5Of(t, cross, true, one), hitAt5Of(t, cross, true, two), hitAt5Of(t, bi, true, one), hitAt5Of(t, bi, true, two)
	t.Logf("cross-language hit@5 (es query, en memory): en tags %s; en tags + en rephrasing %s; bilingual tags %s; bilingual tags + rephrasing %s",
		pct(en), pct(en2), pct(b), pct(b2))
	if b2*5 < n*4 {
		t.Fatalf("shipped cross-language recall %s is under 80%%", pct(b2))
	}
}

// usageBlock is the block's selection before relevance and pins: most used, then most recently
// used or updated (the query it shipped with), cut to the budget.
func usageBlock(t *testing.T, s *Store, project string) string {
	t.Helper()
	rows, err := s.db.Query(`SELECT `+cols+` FROM memories WHERE status = 'active' AND (scope = 'user' OR project = ?)
		ORDER BY use_count DESC, COALESCE(NULLIF(last_used_at, ''), updated_at) DESC, id DESC LIMIT 200`, project)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	size := len(Open) + len(preamble) + len(Close) + 64
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			t.Fatal(err)
		}
		if l := Line(m); size+len(l)+1 <= Budget {
			size += len(l) + 1
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

// TestBlockEval prints how often the memory a session needs is in its injected block, for 20
// scripted session starts (the first message is the recall query) over a store of 30 tagged
// memories and 150 busy project notes of different ages and uses: usage-ranked (before) and
// scored with the session's relevance (after).
func TestBlockEval(t *testing.T) {
	s, _ := open(t)
	ids := make([]int64, len(recall))
	for i, r := range recall {
		at(t, 20+i*12, func() {
			m, _, err := s.Add(Memory{Scope: Project, Project: "p", Body: r.body, Tags: r.tags}, me)
			if err != nil {
				t.Fatal(err)
			}
			ids[i] = m.ID
			used(t, s, m.ID, i%4)
		})
	}
	for i := 0; i < 150; i++ {
		at(t, i%60, func() {
			m, _, err := s.Add(Memory{Scope: Project, Project: "p", Body: fmt.Sprintf("Project note %d: the module %d keeps its fixtures next to the code and its README lists the owners.", i, i)}, me)
			if err != nil {
				t.Fatal(err)
			}
			used(t, s, m.ID, 2+i%9)
		})
	}
	before, after := 0, 0
	for i := 0; i < 20; i++ {
		want := fmt.Sprintf("#%d]", ids[i])
		if strings.Contains(usageBlock(t, s, "p"), want) {
			before++
		}
		b, err := s.Block("p", SessionHint(t.TempDir(), recall[i].query), Budget)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(b, want) {
			after++
		}
	}
	t.Logf("needed memory in the injected block, 20 session starts: usage-ranked %d/20 (%d%%); scored with relevance %d/20 (%d%%)", before, before*5, after, after*5)
	if after < 16 {
		t.Fatalf("scored block has the needed memory in %d/20 sessions, want at least 16", after)
	}
}
