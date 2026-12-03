//go:build harness

package daemon

import (
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/internal/memory"
)

func memView(t *testing.T, u, query string) MemoryView {
	t.Helper()
	res := do(t, "GET", u+"/v1/memory"+query, "", auth)
	defer res.Body.Close()
	var v MemoryView
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil || res.StatusCode != 200 {
		t.Fatalf("memory: %d %v", res.StatusCode, err)
	}
	return v
}

func TestMemoryAPI(t *testing.T) {
	sv, u, _ := sessionTest(t, okRun)
	res := do(t, "POST", u+"/v1/memory", `{"scope":"project","project":"github.com/a/b","body":"Use Postgres for new services","tags":"database"}`, auth)
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("add %d %s", res.StatusCode, b)
	}
	if res := do(t, "POST", u+"/v1/memory", `{"scope":"user","body":"token ghp_`+strings.Repeat("a", 36)+`"}`, auth); res.StatusCode != 400 {
		t.Fatalf("secret stored: %d", res.StatusCode)
	}
	p, _, err := memory.New(sv.st).Add(memory.Memory{Scope: "user", Body: "Prefers tabs"}, memory.Source{Agent: "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	v := memView(t, u, "?project=github.com/a/b")
	if len(v.Memories) != 1 || len(v.Proposals) != 1 {
		t.Fatalf("%+v", v)
	}
	if v := memView(t, u, "?q=database&project=github.com/a/b"); len(v.Memories) != 1 {
		t.Fatalf("search %+v", v)
	}
	if res := do(t, "POST", u+"/v1/memory/"+itoa(p.ID)+"/approve", `{}`, auth); res.StatusCode != 200 {
		t.Fatalf("approve %d", res.StatusCode)
	}
	id := itoa(v.Memories[0].ID)
	if res := do(t, "POST", u+"/v1/memory/"+id+"/pin", `{}`, auth); res.StatusCode != 200 {
		t.Fatalf("pin %d", res.StatusCode)
	}
	if v := memView(t, u, "?project=github.com/a/b"); !v.Memories[0].Pinned || v.PinnedOver {
		t.Fatalf("pin not shown, or over half the block: %+v", v)
	}
	if res := do(t, "POST", u+"/v1/memory/"+id+"/unpin", `{}`, auth); res.StatusCode != 200 {
		t.Fatalf("unpin %d", res.StatusCode)
	}
	if res := do(t, "PUT", u+"/v1/memory/"+id, `{"body":"Use Postgres 17 for new services"}`, auth); res.StatusCode != 200 {
		t.Fatalf("edit %d", res.StatusCode)
	}
	res = do(t, "GET", u+"/v1/memory/export?scope=project", "", auth)
	md, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(md), "Postgres 17") {
		t.Fatalf("export %s", md)
	}
	if res := do(t, "DELETE", u+"/v1/memory/"+id, "", auth); res.StatusCode != 200 {
		t.Fatalf("forget %d", res.StatusCode)
	}
	body, _ := json.Marshal(map[string]string{"markdown": string(md)})
	res = do(t, "POST", u+"/v1/memory/import", string(body), auth)
	var got map[string]int
	json.NewDecoder(res.Body).Decode(&got)
	if got["added"] != 1 {
		t.Fatalf("import %+v", got)
	}
	if v := memView(t, u, ""); len(v.Memories) != 2 || len(v.Proposals) != 0 {
		t.Fatalf("%+v", v)
	}
	if res := do(t, "POST", u+"/v1/memory", `{"scope":"user","body":"x"}`, map[string]string{}); res.StatusCode != 401 {
		t.Fatalf("no auth %d", res.StatusCode)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }
