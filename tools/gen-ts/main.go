// Command gen-ts writes apps/web/src/lib/api.gen.ts: TypeScript types for the Go structs the web app
// reads (the live channel envelope and method table, and REST payloads), so Go stays the one
// source of truth (ADR 0018). Standard library only: it reads the Go source with go/ast. With
// --check it exits 1 when the file is stale (CI).
//
//	go run ./tools/gen-ts [--check]
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

const module = "github.com/Zovaris/smithy/"

// Out is where the types go, relative to the repo root.
const Out = "apps/web/src/lib/api.gen.ts"

// roots are the types the web app uses; everything they reference comes along.
var roots = []struct{ pkg, name string }{
	{"apps/cli/internal/surface/live", "Msg"},
	{"apps/cli/internal/surface/live", "SubscribeParams"},
	{"apps/cli/internal/surface/live", "SubscribeResult"},
	{"apps/cli/internal/surface/live", "UnsubscribeParams"},
	{"apps/cli/internal/surface/api", "ProjectList"},
	{"apps/cli/internal/surface/api", "State"},
	{"apps/cli/internal/surface/api", "Services"},
	{"apps/cli/internal/surface/api", "SessionList"},
	{"apps/cli/internal/surface/api", "TaskBoard"},
	{"apps/cli/internal/surface/api", "PlanList"},
	{"apps/cli/internal/surface/api", "Plan"},
	{"apps/cli/internal/surface/api", "PlanFile"},
	{"apps/cli/internal/surface/api", "Setup"},
	{"apps/cli/internal/surface/api", "Job"},
	{"apps/cli/internal/surface/api", "JobOutput"},
	{"apps/cli/internal/surface/api", "BtwAnswer"},
	{"apps/cli/internal/surface/api", "BtwTurn"},
	{"apps/cli/internal/surface/api", "Handoff"},
	{"apps/cli/internal/surface/api", "ImportableSession"},
	{"apps/cli/internal/surface/api", "ImportedSession"},
	{"apps/cli/internal/surface/api", "PRView"},
	{"apps/cli/internal/surface/api", "PRDiffPage"},
	{"apps/cli/internal/surface/api", "PRList"},
	{"apps/cli/internal/surface/api", "CommitLog"},
	{"apps/cli/internal/surface/api", "CommitRefs"},
	{"apps/cli/internal/surface/api", "CommitDetail"},
	{"apps/cli/internal/surface/api", "FileSearch"},
	{"apps/cli/internal/surface/api", "ChannelList"},
	{"apps/cli/internal/surface/api", "ChannelEdit"},
	{"apps/cli/internal/surface/api", "BotList"},
	{"apps/cli/internal/surface/api", "BotEdit"},
	{"apps/cli/internal/surface/api", "BotTokens"},
	{"apps/cli/internal/surface/api", "ChannelsSaved"},
	{"apps/cli/internal/surface/api", "ConnectTestResult"},
	{"apps/cli/internal/surface/api", "ToolList"},
	{"apps/cli/internal/surface/api", "MCPState"},
	{"apps/cli/internal/surface/api", "MCPChange"},
	{"apps/cli/internal/surface/api", "SkillList"},
	{"apps/cli/internal/surface/api", "SkillText"},
	{"apps/cli/internal/surface/api", "SkillEdit"},
	{"apps/cli/internal/surface/api", "AppList"},
	{"apps/cli/internal/surface/api", "AppPage"},
	{"apps/cli/internal/surface/api", "AppLink"},
	{"apps/cli/internal/surface/api", "StorageReport"},
	{"apps/cli/internal/surface/api", "StorageFreed"},
	{"apps/cli/internal/surface/api", "StorageWorktrees"},
	{"apps/cli/internal/work/stats", "Report"},
}

// methods is the live method table: package and variable name.
var methods = struct{ pkg, name string }{"apps/cli/internal/surface/live", "Methods"}

// rename gives a type a different TypeScript name (to avoid shadowing a global).
var rename = map[string]string{"apps/cli/internal/surface/live.Error": "LiveError", "apps/cli/internal/surface/live.Msg": "LiveMsg",
	"apps/cli/internal/work/stats.Report": "StatsReport", "apps/cli/internal/work/stats.View": "StatsView", "apps/cli/internal/work/stats.Row": "StatsRow",
	"apps/cli/internal/work/workflow.Record": "RunRecord"}

// external types with a fixed TypeScript shape.
var external = map[string]string{
	"time.Time":                "string",
	"time.Duration":            "number",
	"encoding/json.RawMessage": "unknown",
}

type pkg struct {
	path    string
	types   map[string]*ast.TypeSpec
	imports map[*ast.TypeSpec]map[string]string // per spec: file's import name to path
	vars    map[string]*ast.ValueSpec
	varImp  map[*ast.ValueSpec]map[string]string
}

type gen struct {
	root  string
	pkgs  map[string]*pkg
	done  map[string]string // pkg.Name to TS name
	names map[string]string // TS name to pkg.Name (collisions)
	order []string
	out   map[string]string
	err   error
}

func main() {
	check := len(os.Args) > 1 && os.Args[1] == "--check"
	src, err := Generate(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen-ts:", err)
		os.Exit(2)
	}
	if check {
		cur, _ := os.ReadFile(Out)
		if !bytes.Equal(cur, src) {
			fmt.Println("stale:", Out, "(run go run ./tools/gen-ts)")
			os.Exit(1)
		}
		return
	}
	if err := os.WriteFile(Out, src, 0o644); err != nil { //nolint:gosec // a source file
		fmt.Fprintln(os.Stderr, "gen-ts:", err)
		os.Exit(2)
	}
}

// Generate returns the TypeScript for the repo at root.
func Generate(root string) ([]byte, error) {
	g := &gen{root: root, pkgs: map[string]*pkg{}, done: map[string]string{}, names: map[string]string{}, out: map[string]string{}}
	for _, r := range roots {
		g.named(r.pkg, r.name)
	}
	m := g.methodTable()
	v := g.verbs()
	if g.err != nil {
		return nil, g.err
	}
	var b bytes.Buffer
	b.WriteString("// Code generated by tools/gen-ts from the Go structs; DO NOT EDIT.\n// Run `go run ./tools/gen-ts` after changing them.\n\n")
	names := append([]string(nil), g.order...)
	sort.Strings(names)
	for _, n := range names {
		b.WriteString(g.out[n])
		b.WriteString("\n")
	}
	b.WriteString(m)
	b.WriteString(v)
	return b.Bytes(), nil
}

func (g *gen) fail(f string, a ...any) {
	if g.err == nil {
		g.err = fmt.Errorf(f, a...)
	}
}

func (g *gen) load(path string) *pkg {
	if p, ok := g.pkgs[path]; ok {
		return p
	}
	p := &pkg{path: path, types: map[string]*ast.TypeSpec{}, imports: map[*ast.TypeSpec]map[string]string{}, vars: map[string]*ast.ValueSpec{}, varImp: map[*ast.ValueSpec]map[string]string{}}
	g.pkgs[path] = p
	dir := filepath.Join(g.root, filepath.FromSlash(path))
	ents, err := os.ReadDir(dir)
	if err != nil {
		g.fail("%s: %v", path, err)
		return p
	}
	fset := token.NewFileSet()
	for _, e := range ents {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.SkipObjectResolution)
		if err != nil {
			g.fail("%v", err)
			continue
		}
		imp := map[string]string{}
		for _, s := range f.Imports {
			ip, _ := strconv.Unquote(s.Path.Value)
			name := ip[strings.LastIndex(ip, "/")+1:]
			if s.Name != nil {
				name = s.Name.Name
			}
			imp[name] = ip
		}
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, s := range gd.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					p.types[s.Name.Name] = s
					p.imports[s] = imp
				case *ast.ValueSpec:
					for _, n := range s.Names {
						p.vars[n.Name] = s
						p.varImp[s] = imp
					}
				}
			}
		}
	}
	return p
}

// named emits the type pkgPath.name once and returns its TypeScript name.
func (g *gen) named(path, name string) string {
	key := path + "." + name
	if ts, ok := g.done[key]; ok {
		return ts
	}
	p := g.load(path)
	spec := p.types[name]
	if spec == nil {
		g.fail("%s: no type %s", path, name)
		return "unknown"
	}
	ts := name
	if r, ok := rename[key]; ok {
		ts = r
	}
	if other, ok := g.names[ts]; ok && other != key {
		ts = filepath.Base(path) + "_" + name
		ts = strings.ToUpper(ts[:1]) + ts[1:]
	}
	g.done[key] = ts
	g.names[ts] = key
	body := g.typ(p, p.imports[spec], spec.Type)
	decl := "export type " + ts + " = " + body + ";\n"
	g.order = append(g.order, ts)
	g.out[ts] = decl
	return ts
}

func (g *gen) typ(p *pkg, imp map[string]string, e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		switch t.Name {
		case "string":
			return "string"
		case "bool":
			return "boolean"
		case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64", "byte", "rune":
			return "number"
		case "any", "error":
			return "unknown"
		}
		return g.named(p.path, t.Name)
	case *ast.SelectorExpr:
		x, _ := t.X.(*ast.Ident)
		if x == nil {
			return "unknown"
		}
		ip := imp[x.Name]
		if ts, ok := external[ip+"."+t.Sel.Name]; ok {
			return ts
		}
		if !strings.HasPrefix(ip, module) {
			return "unknown"
		}
		return g.named(strings.TrimPrefix(ip, module), t.Sel.Name)
	case *ast.StarExpr:
		return g.typ(p, imp, t.X)
	case *ast.ArrayType:
		if id, ok := t.Elt.(*ast.Ident); ok && id.Name == "byte" && t.Len == nil {
			return "string"
		}
		if t.Len != nil {
			return "unknown[]"
		}
		return wrap(g.typ(p, imp, t.Elt)) + "[]"
	case *ast.MapType:
		return "Record<string, " + g.typ(p, imp, t.Value) + ">"
	case *ast.InterfaceType:
		return "unknown"
	case *ast.StructType:
		return g.fields(p, imp, t)
	}
	return "unknown"
}

func wrap(s string) string {
	if strings.ContainsAny(s, "|&") {
		return "(" + s + ")"
	}
	return s
}

func (g *gen) fields(p *pkg, imp map[string]string, st *ast.StructType) string {
	var parts []string
	var lines []string
	for _, f := range st.Fields.List {
		tag := ""
		if f.Tag != nil {
			s, _ := strconv.Unquote(f.Tag.Value)
			tag = reflect.StructTag(s).Get("json")
		}
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		optional := strings.Contains(","+opts+",", ",omitempty,") || strings.Contains(","+opts+",", ",omitzero,")
		_, ptr := f.Type.(*ast.StarExpr)
		ts := g.typ(p, imp, f.Type)
		if strings.Contains(","+opts+",", ",string,") {
			ts = "string"
		}
		if len(f.Names) == 0 {
			if name == "" {
				parts = append(parts, ts)
				continue
			}
			f.Names = []*ast.Ident{ast.NewIdent(name)}
		}
		for _, n := range f.Names {
			if !n.IsExported() {
				continue
			}
			key := name
			if key == "" {
				key = n.Name
			}
			t := ts
			if ptr && !optional {
				t = wrap(ts) + " | null"
			}
			q := ""
			if optional {
				q = "?"
			}
			lines = append(lines, "  "+key+q+": "+t+";")
		}
	}
	obj := "{\n" + strings.Join(lines, "\n") + "\n}"
	if len(lines) == 0 {
		obj = "Record<string, never>"
	}
	if len(parts) == 0 {
		return obj
	}
	if len(lines) == 0 {
		return strings.Join(parts, " & ")
	}
	return strings.Join(parts, " & ") + " & " + obj
}

// methodTable turns `var Methods = map[string][2]any{"m": {P{}, R{}}}` into a TS type map.
func (g *gen) methodTable() string {
	p := g.load(methods.pkg)
	spec := p.vars[methods.name]
	if spec == nil || len(spec.Values) != 1 {
		g.fail("%s: no var %s", methods.pkg, methods.name)
		return ""
	}
	lit, _ := spec.Values[0].(*ast.CompositeLit)
	if lit == nil {
		g.fail("%s.%s is not a map literal", methods.pkg, methods.name)
		return ""
	}
	type row struct{ name, params, result string }
	var rows []row
	for _, e := range lit.Elts {
		kv, _ := e.(*ast.KeyValueExpr)
		k, _ := kv.Key.(*ast.BasicLit)
		v, _ := kv.Value.(*ast.CompositeLit)
		if kv == nil || k == nil || v == nil || len(v.Elts) != 2 {
			g.fail("%s.%s: each entry is \"name\": {Params{}, Result{}}", methods.pkg, methods.name)
			return ""
		}
		name, _ := strconv.Unquote(k.Value)
		var ts [2]string
		for i, x := range v.Elts {
			c, _ := x.(*ast.CompositeLit)
			if c == nil {
				g.fail("%s.%s[%s]: want a composite literal", methods.pkg, methods.name, name)
				return ""
			}
			ts[i] = g.typ(p, p.varImp[spec], c.Type)
		}
		rows = append(rows, row{name, ts[0], ts[1]})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].name < rows[j].name })
	var b strings.Builder
	b.WriteString("// Methods is the live channel's method table: params and result of each call.\nexport type Methods = {\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "  %s: { params: %s; result: %s };\n", r.name, r.params, r.result)
	}
	b.WriteString("};\n")
	return b.String()
}

// verbs copies kit.ForgeVerbs, the working row's per-turn words, so TUI and web share one list.
func (g *gen) verbs() string {
	const path, name = "apps/cli/internal/surface/tui/kit", "ForgeVerbs"
	spec := g.load(path).vars[name]
	var lit *ast.CompositeLit
	if spec != nil && len(spec.Values) == 1 {
		lit, _ = spec.Values[0].(*ast.CompositeLit)
	}
	if lit == nil {
		g.fail("%s: no []string literal %s", path, name)
		return ""
	}
	var b strings.Builder
	b.WriteString("\n// FORGE_VERBS stand for \"working\" while a turn runs, one per turn (kit.ForgeVerbs).\nexport const FORGE_VERBS = [\n")
	for _, e := range lit.Elts {
		s, _ := e.(*ast.BasicLit)
		if s == nil || s.Kind != token.STRING {
			g.fail("%s.%s: want string literals", path, name)
			return ""
		}
		fmt.Fprintf(&b, "  %s,\n", s.Value)
	}
	b.WriteString("] as const;\n")
	return b.String()
}
