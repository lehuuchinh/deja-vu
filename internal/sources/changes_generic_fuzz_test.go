package sources

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vshulcz/deja-vu/internal/model"
)

// genericEditLine is a transcript line whose one tool call edits file.
func genericEditLine(file string) string {
	return `{"type":"tool","name":"edit","arguments":{"file_path":"` + strings.ReplaceAll(file, `\`, `\\`) + `","old_string":"a","new_string":"b"}}`
}

func writeGenericTranscript(tb testing.TB, name, body string) string {
	tb.Helper()
	p := filepath.Join(tb.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		tb.Fatal(err)
	}
	return p
}

func changePaths(cs []Change) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Path)
	}
	return out
}

// A byte order mark before a transcript hides nothing, in Amp's threads, which
// are one JSON document, nor in Gemini's JSONL.
func TestGenericChangesReadsPastAByteOrderMark(t *testing.T) {
	root := t.TempDir()
	t.Setenv("DEJA_AMP_ROOT", root)
	_, chats := geminiTree(t)
	amp := `{"v":7,"id":"T-1","created":1774950000000,"messages":[` +
		`{"role":"user","content":[{"type":"text","text":"edit pool.go"}],"meta":{"sentAt":1774950000000}},` + "\n" +
		`{"role":"assistant","content":[{"type":"tool_use","id":"c1","name":"edit_file","input":{"path":"/Users/x/gateway/pool.go","old_str":"a","new_str":"b"}}]}]}`
	gemini := `{"sessionId":"s1","projectHash":"abc","startTime":"2026-07-20T21:07:00.000Z","lastUpdated":"2026-07-20T21:08:00.000Z","kind":"main"}
{"id":"u1","timestamp":"2026-07-20T21:07:01.000Z","type":"user","content":[{"text":"edit pool.go"}]}
{"id":"g1","timestamp":"2026-07-20T21:07:02.000Z","type":"gemini","content":"Done.","model":"gemini-3","toolCalls":[{"id":"r1","name":"replace","args":{"file_path":"/Users/x/gateway/pool.go","old_string":"a","new_string":"b"},"status":"success"}]}
`
	for _, tc := range []struct{ harness, id, path, body string }{
		{"amp", "T-1", filepath.Join(root, "T-1.json"), amp},
		{"gemini", "s1", filepath.Join(chats, "session-2026-07-20T21-07-s1.jsonl"), gemini},
	} {
		for _, mark := range []string{"", string(utf8BOM)} {
			if err := os.WriteFile(tc.path, []byte(mark+tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			got := Changes(model.Session{Harness: tc.harness, ID: tc.id, Path: tc.path})
			if want := []Change{{Path: "pool.go", Old: "a", New: "b"}}; !slices.Equal(got, want) {
				t.Errorf("%s, mark %q: Changes = %+v, want %+v", tc.harness, mark, got, want)
			}
		}
	}
}

// A .jsonl file whose first value spans lines is read value by value, as a
// .json file is.
func TestGenericChangesWalksValuesAfterAByteOrderMark(t *testing.T) {
	body := "{\n\"type\": \"meta\",\n\"cwd\": \"/w/app\"\n}\n" + genericEditLine("/w/app/pkg/a.go") + "\nnot json\n" + genericEditLine("/w/app/pkg/b.go")
	for _, mark := range []string{"", string(utf8BOM)} {
		p := writeGenericTranscript(t, "wire.jsonl", mark+body)
		if walkGenericJSONL(p, &editWalker{seen: map[Change]bool{}}) {
			t.Errorf("mark %q: a value over several lines was taken for JSONL", mark)
		}
		w := &editWalker{seen: map[Change]bool{}}
		walkGenericJSON(p, w)
		if got := changePaths(w.out); w.cwd != "/w/app" || !slices.Equal(got, []string{"/w/app/pkg/a.go"}) {
			t.Errorf("mark %q: cwd %q, changes %q", mark, w.cwd, got)
		}
	}
	w := &editWalker{seen: map[Change]bool{}}
	walkGenericJSON(filepath.Join(t.TempDir(), "missing.json"), w)
	if len(w.out) != 0 {
		t.Errorf("a missing file gave %+v", w.out)
	}
}

func TestGenericChangesFindsTheDirectoryPastTheHeader(t *testing.T) {
	filler := strings.Repeat(`{"type":"message","text":"hello"}`+"\n", 9)
	edit, later := genericEditLine("/w/app/pkg/a.go"), genericEditLine("/w/app/pkg/b.go")
	for _, tc := range []struct {
		name  string
		lines []string
		cwd   string
		paths []string
	}{
		{"cwd", []string{edit, `{"type":"turn","cwd":"/w/app"}`}, "/w/app", []string{"/w/app/pkg/a.go"}},
		{"directories", []string{edit, `{"type":"turn","directories":["/w/app"]}`}, "/w/app", []string{"/w/app/pkg/a.go"}},
		{"nested", []string{`{"type":"turn","data":{"context":{"workspace_root":"/w/app"}}}`, edit}, "/w/app", []string{"/w/app/pkg/a.go"}},
		{"windows", []string{edit, `{"type":"turn","workingDirectory":"C:\\w\\app"}`}, `C:\w\app`, []string{"/w/app/pkg/a.go"}},
		{"the first one counts", []string{`{"cwd":"/w/app"}`, `{"cwd":"/w/other"}`, edit}, "/w/app", []string{"/w/app/pkg/a.go"}},
		{"not a path", []string{edit, `{"cwd":"app"}`, `{"cwd":"/w/app"}`}, "/w/app", []string{"/w/app/pkg/a.go"}},
		{"of a shell call", []string{edit, `{"name":"shell","arguments":{"command":"ls","cwd":"/tmp/x"}}`}, "", []string{"/w/app/pkg/a.go"}},
		{"in quoted JSON", []string{edit, `{"type":"result","text":"{\"cwd\":\"/tmp/x\"}"}`}, "", []string{"/w/app/pkg/a.go"}},
		{"in prose", []string{edit, `{"type":"message","text":"what is cwd here?"}`}, "", []string{"/w/app/pkg/a.go"}},
		{"in a broken line", []string{edit, `{"cwd":"/tmp/x"`, later}, "", []string{"/w/app/pkg/a.go", "/w/app/pkg/b.go"}},
		{"after a broken edit", []string{edit, strings.TrimSuffix(later, "}"), later, `{"cwd":"/w/app"}`}, "", []string{"/w/app/pkg/a.go"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := writeGenericTranscript(t, "wire.jsonl", filler+strings.Join(tc.lines, "\n")+"\n")
			w := &editWalker{seen: map[Change]bool{}}
			if !walkGenericJSONL(p, w) {
				t.Fatal("not read as JSONL")
			}
			if got := changePaths(w.out); w.cwd != tc.cwd || !slices.Equal(got, tc.paths) {
				t.Errorf("cwd %q, changes %q, want %q, %q", w.cwd, got, tc.cwd, tc.paths)
			}
		})
	}
}

func TestGenericChangesKeepTheDriveOfUnrelatedFiles(t *testing.T) {
	for _, tc := range []struct {
		paths []string
		dir   string
		want  []string
	}{
		{[]string{`C:\alpha\a.go`, `C:\beta\b.go`}, "", []string{`C:\alpha\a.go`, `C:\beta\b.go`}},
		{[]string{"C:/alpha/a.go", "C:/beta/b.go"}, "", []string{"C:/alpha/a.go", "C:/beta/b.go"}},
		{[]string{`C:\a.go`}, "", []string{`C:\a.go`}},
		{[]string{`C:\alpha\a.go`, `C:\b.go`}, "", []string{`C:\alpha\a.go`, `C:\b.go`}},
		{[]string{`C:\alpha\a.go`, `D:\alpha\a.go`}, "", []string{`C:\alpha\a.go`, `D:\alpha\a.go`}},
		{[]string{`C:\w\app\a.go`, `C:\w\app\pkg\b.go`}, "C:/w/app", []string{"a.go", "pkg/b.go"}},
		{[]string{`C:\w\app\a.go`, `C:\w\apple\b.go`}, "C:/w", []string{"app/a.go", "apple/b.go"}},
		{[]string{"/alpha/a.go", "/beta/b.go"}, "", []string{"/alpha/a.go", "/beta/b.go"}},
		{[]string{"/w/app/a.go", "pkg/b.go", "/w/app/pkg/c.go"}, "/w/app", []string{"a.go", "pkg/b.go", "pkg/c.go"}},
		{[]string{"pkg/b.go"}, "", []string{"pkg/b.go"}},
		{nil, "", nil},
	} {
		cs := make([]Change, 0, len(tc.paths))
		for _, p := range tc.paths {
			cs = append(cs, Change{Path: p})
		}
		dir := commonDir(cs)
		if dir != tc.dir {
			t.Errorf("commonDir(%q) = %q, want %q", tc.paths, dir, tc.dir)
		}
		for i, p := range tc.paths {
			if got := relTo(dir, p); got != tc.want[i] {
				t.Errorf("relTo(%q, %q) = %q, want %q", dir, p, got, tc.want[i])
			}
		}
	}
}

func FuzzGenericChangesWalk(f *testing.F) {
	for _, body := range []string{
		"", "{}", "[]\n", "not json\n", `{"cwd":"/w/app"}` + "\n" + genericEditLine("/w/app/a.go") + "\n",
		genericEditLine(`C:\alpha\a.go`) + "\n" + genericEditLine(`C:\beta\b.go`) + "\n",
		strings.Repeat("{}\n", 9) + genericEditLine("/w/app/a.go") + "\n" + `{"directories":["/w"]}` + "\n",
		"{\n\"cwd\": \"C:\\\\w\"\n}\n" + genericEditLine(`C:\w\a.go`),
		`{"name":"write_file","args":"{\"path\":\"//nas/team/../x.go\",\"content\":\"x\"}"}` + "\n",
		`{"tool":"apply_patch","input":"*** Begin Patch\n*** Update File: /w/a.go\n@@\n-a\n+b\n*** End Patch"}` + "\n",
		`{"name":"multi","args":{"path":"a/../../b.go","edits":[{"old_str":"a","new_str":"b"},{"old_str":1}]}}` + "\n",
	} {
		f.Add([]byte(body))
	}
	file := filepath.Join(f.TempDir(), "wire.jsonl")
	f.Fuzz(func(t *testing.T, body []byte) {
		if bytes.HasPrefix(body, utf8BOM) {
			return
		}
		walks := map[string]func(string, *editWalker) bool{
			"walkGenericJSONL": walkGenericJSONL,
			"walkGenericJSON":  func(p string, w *editWalker) bool { walkGenericJSON(p, w); return true },
		}
		for name, walk := range walks {
			read := func(mark string) (*editWalker, bool) {
				if err := os.WriteFile(file, append([]byte(mark), body...), 0o600); err != nil {
					t.Fatal(err)
				}
				w := &editWalker{seen: map[Change]bool{}}
				return w, walk(file, w)
			}
			plain, ok := read("")
			marked, okMarked := read(string(utf8BOM))
			if ok != okMarked || plain.cwd != marked.cwd || !slices.Equal(plain.out, marked.out) {
				t.Fatalf("%s: %v %q %+v, after a byte order mark %v %q %+v", name, ok, plain.cwd, plain.out, okMarked, marked.cwd, marked.out)
			}
			dir := commonDir(plain.out)
			if dir == "/" || dir == "." || isDriveSegment(dir) {
				t.Fatalf("%s: commonDir(%+v) = %q", name, plain.out, dir)
			}
			for _, c := range plain.out {
				p := strings.ReplaceAll(c.Path, `\`, "/")
				if dir == "" || !absPath(p) {
					continue
				}
				if d := path.Dir(p); d != dir && !strings.HasPrefix(d, dir+"/") {
					t.Fatalf("%s: commonDir = %q, which %q is not under", name, dir, c.Path)
				}
				if rel := relTo(dir, c.Path); rel != c.Path && path.Join(dir, rel) != path.Clean(p) {
					t.Fatalf("%s: relTo(%q, %q) = %q, another file", name, dir, c.Path, rel)
				}
			}
		}
	})
}
