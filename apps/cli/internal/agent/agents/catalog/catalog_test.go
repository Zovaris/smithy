package catalog

import "testing"

func TestEveryAgentHasARungItsFieldsBack(t *testing.T) {
	t.Parallel()
	for _, a := range Known {
		switch a.Rung {
		case RungACP:
			if len(a.ACP) == 0 {
				t.Errorf("%s: rung acp without an ACP command", a.Name)
			}
		case RungHeadless:
		case RungPTY:
			if len(a.ACP) > 0 {
				t.Errorf("%s: rung pty but it speaks ACP", a.Name)
			}
		default:
			t.Errorf("%s: rung %q", a.Name, a.Rung)
		}
	}
}

func TestQwenAndFreeHandAreHarnesses(t *testing.T) {
	t.Parallel()
	q, ok := Lookup("qwen")
	if !ok || q.Bin != "qwen" || q.Rung != RungACP || len(q.ACP) != 2 || q.ACP[1] != "--acp" || q.Headless[len(q.Headless)-1] != "-p" {
		t.Errorf("qwen = %+v", q)
	}
	f, ok := Lookup("freehand")
	if !ok || f.Rung != RungACP || f.ACP[1] != "acp" || f.Headless[len(f.Headless)-1] != "-p" || f.JSONFlag[0] != "--json" {
		t.Errorf("freehand = %+v", f)
	}
}

func TestOnlyTheFieldsThatDiffer(t *testing.T) {
	t.Parallel()
	c, _ := Lookup("claude")
	if c.Hooks != HookClaude || c.ResumeFlag == "" || len(c.JSONFlag) == 0 {
		t.Errorf("claude = %+v", c)
	}
	if g, _ := Lookup("grok"); g.Hooks != "" || len(g.JSONFlag) != 0 {
		t.Errorf("grok sets fields it does not have: %+v", g)
	}
}
