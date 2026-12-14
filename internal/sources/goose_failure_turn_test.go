package sources

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// goosePart is one part of a goose message: a call, a result or a text.
type goosePart map[string]any

func goosePartCall(name string, args map[string]any) goosePart {
	return goosePart{"type": "toolRequest", "id": "c", "toolCall": map[string]any{
		"status": "success", "value": map[string]any{"name": name, "arguments": args}}}
}

func goosePartResult(exitCode int, text string) goosePart {
	return goosePart{"type": "toolResponse", "id": "c", "toolResult": map[string]any{
		"status": "success", "value": map[string]any{
			"content":           []any{map[string]any{"type": "text", "text": text}},
			"structuredContent": map[string]any{"exit_code": exitCode},
			"isError":           exitCode != 0,
		}}}
}

func goosePartText(text string) goosePart {
	return goosePart{"type": "text", "text": text}
}

type gooseTurnMessage struct {
	role  string
	parts []goosePart
}

// gooseTurnOf stores the messages, oldest first, as one session and reads the
// turn it ends on.
func gooseTurnOf(t *testing.T, messages []gooseTurnMessage) GooseTurnState {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("DEJA_GOOSE_ROOT", filepath.Join(root, "goose"))
	var sql strings.Builder
	sql.WriteString(`create table messages (id integer primary key autoincrement, session_id text, role text, content_json text, created_timestamp integer);` + "\n")
	for _, m := range messages {
		content, err := json.Marshal(m.parts)
		if err != nil {
			t.Fatal(err)
		}
		// One second for every row: the id decides the order, as it does for
		// messages goose writes within a second.
		sql.WriteString(`insert into messages (session_id, role, content_json, created_timestamp) values ('s1','` +
			m.role + `','` + sqlEscape(string(content)) + `',100);` + "\n")
	}
	execSQLite(t, filepath.Join(root, "goose", "sessions", "sessions.db"), sql.String())
	return GooseTurn("s1")
}

func TestGooseTurnKeepsTheNewestEditOfAFile(t *testing.T) {
	const file, other = "/w/app/queue.go", "/w/app/worker.go"
	// The edit tool of goose 1.27 and later, stored under its bare name.
	edit := func(path, before, after string) goosePart {
		return goosePartCall("edit", map[string]any{"path": path, "before": before, "after": after})
	}
	strReplace := func(path, before, after string) goosePart {
		return goosePartCall("developer__text_editor", map[string]any{"command": "str_replace", "path": path, "old_str": before, "new_str": after})
	}
	write := func(path, text string) goosePart {
		return goosePartCall("write", map[string]any{"path": path, "content": text})
	}
	insert := func(path, text string) goosePart {
		return goosePartCall("developer__text_editor", map[string]any{"command": "insert", "path": path, "insert_line": 3, "new_str": text})
	}
	read := func(path string) goosePart { return goosePartCall("developer__read", map[string]any{"path": path}) }
	readFile := func(path string) goosePart { return goosePartCall("read_file", map[string]any{"file_path": path}) }
	viewFile := func(path string) goosePart { return goosePartCall("view_file", map[string]any{"file_path": path}) }
	view := func(path string) goosePart {
		return goosePartCall("developer__text_editor", map[string]any{"command": "view", "path": path})
	}
	agent := func(parts ...goosePart) gooseTurnMessage { return gooseTurnMessage{"assistant", parts} }
	ask := gooseTurnMessage{"user", []goosePart{goosePartText("fix the queue")}}

	edited := func(path, before, after string) EditCall {
		return EditCall{ToolName: "edit", FilePath: path, OldString: before, NewString: after}
	}
	onlyRead := func(path string) EditCall { return EditCall{ToolName: "read", FilePath: path} }

	for _, tc := range []struct {
		name     string
		messages []gooseTurnMessage
		want     []EditCall
	}{
		{
			name:     "read after the edit",
			messages: []gooseTurnMessage{ask, agent(edit(file, "a", "b")), agent(read(file))},
			want:     []EditCall{edited(file, "a", "b")},
		},
		{
			name:     "read_file after the edit",
			messages: []gooseTurnMessage{ask, agent(edit(file, "a", "b")), agent(readFile(file))},
			want:     []EditCall{edited(file, "a", "b")},
		},
		{
			name:     "view_file after the edit",
			messages: []gooseTurnMessage{ask, agent(edit(file, "a", "b")), agent(viewFile(file))},
			want:     []EditCall{edited(file, "a", "b")},
		},
		{
			name:     "text_editor view after a str_replace",
			messages: []gooseTurnMessage{ask, agent(strReplace(file, "a", "b")), agent(view(file))},
			want:     []EditCall{{ToolName: "text_editor", FilePath: file, OldString: "a", NewString: "b"}},
		},
		{
			name:     "read after a write",
			messages: []gooseTurnMessage{ask, agent(write(file, "package app")), agent(read(file))},
			want:     []EditCall{{ToolName: "write", FilePath: file, NewString: "package app"}},
		},
		{
			name:     "read after an insert",
			messages: []gooseTurnMessage{ask, agent(insert(file, "x := 1")), agent(read(file))},
			want:     []EditCall{{ToolName: "text_editor", FilePath: file, NewString: "x := 1"}},
		},
		{
			name:     "edit and read in one message",
			messages: []gooseTurnMessage{ask, agent(edit(file, "a", "b"), read(file))},
			want:     []EditCall{edited(file, "a", "b")},
		},
		{
			name:     "reads on both sides of the edit, twice after it",
			messages: []gooseTurnMessage{ask, agent(read(file)), agent(edit(file, "a", "b")), agent(read(file), view(file))},
			want:     []EditCall{edited(file, "a", "b")},
		},
		{
			name:     "two edits in one message",
			messages: []gooseTurnMessage{ask, agent(edit(file, "a", "b"), edit(file, "b", "c"))},
			want:     []EditCall{edited(file, "b", "c")},
		},
		{
			name:     "two edits, then a read",
			messages: []gooseTurnMessage{ask, agent(edit(file, "a", "b")), agent(edit(file, "b", "c")), agent(read(file))},
			want:     []EditCall{edited(file, "b", "c")},
		},
		{
			name:     "each file where its newest call is",
			messages: []gooseTurnMessage{ask, agent(edit(file, "a", "b"), edit(other, "c", "d")), agent(read(file))},
			want:     []EditCall{edited(file, "a", "b"), edited(other, "c", "d")},
		},
		{
			name:     "two files in one message",
			messages: []gooseTurnMessage{ask, agent(edit(file, "a", "b"), edit(other, "c", "d"))},
			want:     []EditCall{edited(other, "c", "d"), edited(file, "a", "b")},
		},
		{
			name:     "a file the turn only read",
			messages: []gooseTurnMessage{ask, agent(edit(file, "a", "b")), agent(read(file)), agent(read(other))},
			want:     []EditCall{onlyRead(other), edited(file, "a", "b")},
		},
		{
			name:     "an edit of the turn before stays there",
			messages: []gooseTurnMessage{ask, agent(edit(file, "a", "b")), ask, agent(read(file))},
			want:     []EditCall{onlyRead(file)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := gooseTurnOf(t, tc.messages)
			if !slices.Equal(got.EditCalls, tc.want) {
				t.Errorf("EditCalls = %+v, want %+v", got.EditCalls, tc.want)
			}
			paths := make([]string, 0, len(tc.want))
			for _, c := range tc.want {
				paths = append(paths, c.FilePath)
			}
			if !slices.Equal(got.Edits, paths) {
				t.Errorf("Edits = %q, want %q", got.Edits, paths)
			}
		})
	}
}

func TestGooseTurnAnswersTheNewestFailureOfAMessage(t *testing.T) {
	ask := gooseTurnMessage{"user", []goosePart{goosePartText("build it")}}
	for _, tc := range []struct {
		name     string
		messages []gooseTurnMessage
		want     string
	}{
		{
			name:     "two failures in one message",
			messages: []gooseTurnMessage{ask, {"user", []goosePart{goosePartResult(1, "first failure"), goosePartResult(2, "second failure")}}},
			want:     "second failure",
		},
		{
			name:     "a failure with a success after it",
			messages: []gooseTurnMessage{ask, {"user", []goosePart{goosePartResult(1, "first failure"), goosePartResult(0, "ok")}}},
			want:     "first failure",
		},
		{
			name: "a message of two failures before a newer one",
			messages: []gooseTurnMessage{ask,
				{"user", []goosePart{goosePartResult(1, "first failure"), goosePartResult(2, "second failure")}},
				{"user", []goosePart{goosePartResult(3, "third failure")}}},
			want: "third failure",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := gooseTurnOf(t, tc.messages).Failure; got != tc.want {
				t.Errorf("Failure = %q, want %q", got, tc.want)
			}
		})
	}
}
