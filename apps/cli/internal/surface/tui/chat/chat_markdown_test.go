package chat

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mdrender"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// fakeMD swaps the renderer for one that counts batches and documents and marks each render.
func fakeMD(t *testing.T) (calls, docs *int) {
	t.Helper()
	calls, docs = new(int), new(int)
	old := mdRender
	mdRender = func(_ kit.Theme, srcs []string, _ int) ([]string, bool) {
		*calls++
		*docs += len(srcs)
		out := make([]string, len(srcs))
		for i, s := range srcs {
			out[i] = "\n  MD " + s + "\n\n"
		}
		return out, true
	}
	t.Cleanup(func() { mdRender = old })
	return calls, docs
}

// mdApply runs the render cmd the scan returned and feeds its result back.
func mdApply(m chatView, cmd tea.Cmd) chatView {
	if cmd == nil {
		return m
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			m = mdApply(m, c)
		}
	case mdSettleMsg:
	default:
		m = chatStep(m, msg)
	}
	return m
}

// mdStep is chatStep with the renders it asked for run: Update's own cmd is dropped, so the
// renders it marked as on their way are asked for again.
func mdStep(m chatView, msg tea.Msg) chatView {
	m = chatStep(m, msg)
	clear(m.mdc.busy)
	return mdApply(m, m.mdScan())
}

func longChat(n int) chatView {
	m := newChatView(nil, "http://127.0.0.1:7477", kit.NewTheme(true, colorprofile.TrueColor, true))
	m.width, m.height = 100, 30
	for i := range n {
		m.push(chatMsg{who: "you", text: fmt.Sprintf("question %d", i)})
		m.push(chatMsg{who: "agent", text: fmt.Sprintf("answer **%d**", i)})
	}
	return m
}

func TestMarkdownLongChatOpensInOneBatch(t *testing.T) {
	calls, docs := fakeMD(t)
	m := longChat(500)
	m = mdApply(m, m.mdScan())
	if *calls != 1 || *docs != 500 {
		t.Fatalf("open took %d batches for %d docs, want 1 for 500", *calls, *docs)
	}
	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "MD answer **499**") {
		t.Fatalf("last reply not drawn as markdown:\n%s", v)
	}
}

func TestMarkdownScrollRendersNothing(t *testing.T) {
	calls, _ := fakeMD(t)
	m := longChat(500)
	m = mdApply(m, m.mdScan())
	before := *calls
	for range 200 {
		m = chatStep(m, tea.MouseWheelMsg{Button: tea.MouseWheelUp})
		_ = m.View()
		if cmd := m.mdScan(); cmd != nil {
			t.Fatal("a scroll asked for a render")
		}
	}
	if *calls != before {
		t.Fatalf("scrolling rendered %d batches", *calls-before)
	}
}

func TestMarkdownStreamingIsPlainThenRendersOnce(t *testing.T) {
	calls, docs := fakeMD(t)
	m := newChatView(nil, "http://127.0.0.1:7477", kit.NewTheme(true, colorprofile.TrueColor, true))
	m.width, m.height = 100, 30
	m.current = "s1"
	m.push(chatMsg{who: "you", text: "hi"})
	m = mdApply(m, m.mdScan())
	m = mdStep(m, sev(1, daemon.KindSessionText, "s1", map[string]string{"text": "Here is **bold**"}))
	m = mdApply(m, m.mdScan())
	if *calls != 0 || !strings.Contains(ansi.Strip(m.View().Content), "Here is **bold**") {
		t.Fatalf("streaming text rendered (%d calls) or missing", *calls)
	}
	m = mdStep(m, sev(2, daemon.KindSessionMessage, "s1", map[string]string{"role": "assistant", "text": "Here is **bold**"}))
	m = mdApply(m, m.mdScan())
	for range 20 {
		m = chatStep(m, tea.MouseWheelMsg{Button: tea.MouseWheelUp})
		_ = m.View()
		m = mdApply(m, m.mdScan())
	}
	if *calls != 1 || *docs != 1 {
		t.Fatalf("finished reply: %d batches, %d docs; want 1 and 1", *calls, *docs)
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "MD Here is **bold**") {
		t.Fatalf("finished reply not swapped to markdown:\n%s", ansi.Strip(m.View().Content))
	}
}

func TestMarkdownResizeRendersVisibleFirst(t *testing.T) {
	_, docs := fakeMD(t)
	m := longChat(500)
	m = mdApply(m, m.mdScan())
	*docs = 0
	m.width = 90
	m = mdApply(m, m.mdScan())
	if *docs == 0 || *docs > 30 {
		t.Fatalf("resize rendered %d docs, want only the visible ones", *docs)
	}
	if cmd := m.mdScan(); cmd != nil {
		t.Fatal("the rest rendered before the resize settled")
	}
	m = mdStep(m, mdSettleMsg{seq: m.mdc.seq})
	if *docs != 500 {
		t.Fatalf("after settling %d docs rendered, want 500", *docs)
	}
}

func TestMarkdownMissingHelperKeepsPlainAndStopsAsking(t *testing.T) {
	calls := 0
	old := mdRender
	mdRender = func(kit.Theme, []string, int) ([]string, bool) { calls++; return nil, false }
	t.Cleanup(func() { mdRender = old })
	m := longChat(3)
	m = mdApply(m, m.mdScan())
	if cmd := m.mdScan(); cmd != nil || calls != 1 {
		t.Fatalf("retried a failed render (%d calls)", calls)
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "answer **2**") {
		t.Fatalf("plain fallback missing:\n%s", ansi.Strip(m.View().Content))
	}
}

// BenchmarkChatMarkdown measures the real helper: opening a 500-reply chat, a scrolled frame and
// one finished reply. Run: go test ./internal/tui/chat -run x -bench ChatMarkdown -benchtime 3x
func BenchmarkChatMarkdown(b *testing.B) {
	dir := b.TempDir()
	bin := filepath.Join(dir, mdrender.Name)
	if out, err := exec.Command("go", "build", "-o", bin, "../../../../cmd/smithy-md").CombinedOutput(); err != nil {
		b.Skipf("build smithy-md: %v %s", err, out)
	}
	b.Setenv("SMITHY_MD", bin)
	reply := "## Plan\n\nRun `go test` then **ship**:\n\n- one\n- two\n\n```go\nfmt.Println(1)\n```\n"
	b.Run("open500", func(b *testing.B) {
		for b.Loop() {
			m := longChat(0)
			for i := range 500 {
				m.push(chatMsg{who: "agent", text: fmt.Sprintf("%s\n%d", reply, i)})
			}
			start := mdrender.Runs()
			m = mdApply(m, m.mdScan())
			if mdrender.Runs()-start != 1 {
				b.Fatalf("%d helper runs", mdrender.Runs()-start)
			}
		}
	})
	b.Run("scrollFrame", func(b *testing.B) {
		m := longChat(0)
		for i := range 500 {
			m.push(chatMsg{who: "agent", text: fmt.Sprintf("%s\n%d", reply, i)})
		}
		m = mdApply(m, m.mdScan())
		start := mdrender.Runs()
		for b.Loop() {
			m = chatStep(m, tea.MouseWheelMsg{Button: tea.MouseWheelUp})
			_ = m.View()
			if m.mdScan() != nil {
				b.Fatal("scroll asked for a render")
			}
		}
		if mdrender.Runs() != start {
			b.Fatal("scrolling ran the helper")
		}
	})
	b.Run("oneReply", func(b *testing.B) {
		m := longChat(0)
		m = mdApply(m, m.mdScan())
		for i := 0; b.Loop(); i++ {
			m.push(chatMsg{who: "agent", text: fmt.Sprintf("%s\n%d", reply, i)})
			m = mdApply(m, m.mdScan())
		}
	})
}

func TestMarkdownRowsDropGlamourMargin(t *testing.T) {
	got := mdLines("\n  \x1b[1mHi\x1b[0m  \n    - x\n\n")
	if len(got) != 2 || ansi.Strip(got[0]) != "Hi  " || ansi.Strip(got[1]) != "  - x" {
		t.Fatalf("got %q", got)
	}
}

// A smithy-md that never answers: the chat keeps drawing the plain replies at once, and the
// render it asked for gives up at mdrender.Timeout and leaves them plain.
func TestMarkdownHangingHelperNeverFreezesTheChat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell stand-in")
	}
	hang := filepath.Join(t.TempDir(), "smithy-md")
	if err := testkit.Exe(hang, "#!/bin/sh\nexec sleep 30\n"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMITHY_MD", hang)
	old := mdrender.Timeout
	mdrender.Timeout = 200 * time.Millisecond
	t.Cleanup(func() { mdrender.Timeout = old })
	m := longChat(5)
	runs := mdrender.Runs()
	cmd := m.mdScan()
	m = chatStep(m, ckey("up"))
	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "answer **4**") || mdrender.Runs() != runs {
		t.Fatalf("the UI loop ran the helper (%d runs) or lost the plain replies:\n%s", mdrender.Runs()-runs, v)
	}
	done := make(chan chatView, 1)
	go func() { done <- mdApply(m, cmd) }()
	select {
	case m = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the render did not give up on a hanging helper")
	}
	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "answer **4**") {
		t.Fatalf("a failed render loses the plain reply:\n%s", v)
	}
}
