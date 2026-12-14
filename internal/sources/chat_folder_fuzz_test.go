package sources

import (
	"path/filepath"
	"strings"
	"testing"
)

const chatFolder = "2026-10-05-15-06-37"

// setChatFolderHome pins the home directory, which isHomeRootPath asks for.
func setChatFolderHome(tb testing.TB) {
	tb.Helper()
	tb.Setenv("HOME", "/srv/people/alex")
	tb.Setenv("USERPROFILE", "/srv/people/alex")
}

// A synced store holds the paths of the machine that wrote them, so every row
// has the same answer on every host. project is what the session is filed
// under.
func TestChatWorkspaceRootReadsTheOtherHostsPaths(t *testing.T) {
	setChatFolderHome(t)
	for _, tc := range []struct{ cwd, root, project string }{
		// Chat folders.
		{"/Users/alex/WorkBuddy AI/" + chatFolder, "/Users/alex/WorkBuddy AI", "alex/WorkBuddy AI"},
		{"/Users/alex/WorkBuddy AI/" + chatFolder + "/", "/Users/alex/WorkBuddy AI", "alex/WorkBuddy AI"},
		{`C:\Users\alex\WorkBuddy AI\` + chatFolder, `C:\Users\alex\WorkBuddy AI`, "alex/WorkBuddy AI"},
		{`C:\Users\alex\WorkBuddy AI\` + chatFolder + `\`, `C:\Users\alex\WorkBuddy AI`, "alex/WorkBuddy AI"},
		{`C:\Users\alex\WorkBuddy AI\\` + chatFolder, `C:\Users\alex\WorkBuddy AI`, "alex/WorkBuddy AI"},
		{"C:/Users/alex/WorkBuddy AI/" + chatFolder, "C:/Users/alex/WorkBuddy AI", "alex/WorkBuddy AI"},
		{`C:\Users\alex/WorkBuddy AI/` + chatFolder, `C:\Users\alex/WorkBuddy AI`, "alex/WorkBuddy AI"},
		{`D:\chats\` + chatFolder, `D:\chats`, "chats"},
		{`\\nas\team\chats\` + chatFolder, `\\nas\team\chats`, "team/chats"},
		{"chats/" + chatFolder, "chats", "chats"},
		// Worktrees.
		{"/Users/alex/repo/.claude/worktrees/feat-1", "/Users/alex/repo", "alex/repo"},
		{`C:\Users\alex\repo\.claude\worktrees\feat-1`, `C:\Users\alex\repo`, "alex/repo"},
		{`C:\Users\alex\repo\.codex\worktrees\` + chatFolder, `C:\Users\alex\repo`, "alex/repo"},
		{`\\nas\team\repo\.claude\worktrees\feat-1`, `\\nas\team\repo`, "team/repo"},
		// A home directory is not one project.
		{"/Users/alex/" + chatFolder, "", "alex/" + chatFolder},
		{"/home/alex/" + chatFolder + "/", "", "alex/" + chatFolder},
		{"/root/" + chatFolder, "", "root/" + chatFolder},
		{`C:\Users\alex\` + chatFolder, "", "alex/" + chatFolder},
		{"C:/Users/alex/" + chatFolder, "", "alex/" + chatFolder},
		{"/Users/alex/.codex/worktrees/ab12", "", "worktrees/ab12"},
		{`C:\Users\alex\.codex\worktrees\ab12`, "", "worktrees/ab12"},
		// Neither is a filesystem root.
		{"/" + chatFolder, "", chatFolder},
		{`\` + chatFolder, "", chatFolder},
		{`C:\` + chatFolder, "", chatFolder},
		{"C:/" + chatFolder, "", chatFolder},
		{`C:\.claude\worktrees\feat-1`, "", "worktrees/feat-1"},
		{chatFolder, "", chatFolder},
		{`C:\`, "", "C:"},
		{"C:", "", "C:"},
		{"/", "", ""},
		{"", "", ""},
		// Folders a person named.
		{"/Users/alex/src/app", "", "src/app"},
		{`C:\Users\alex\src\2026-10-05`, "", "src/2026-10-05"},
		{`C:\Users\alex\repo\.git\worktrees\feat-1`, "", "worktrees/feat-1"},
		{`C:\Users\alex\repo\claude\worktrees\feat-1`, "", "worktrees/feat-1"},
		{`C:\Users\alex\repo\.claude\trees\feat-1`, "", "trees/feat-1"},
	} {
		// filepath.Clean writes a path in the host's separators.
		want := filepath.FromSlash(tc.root)
		if root, ok := ChatWorkspaceRoot(tc.cwd); root != want || ok != (want != "") {
			t.Errorf("ChatWorkspaceRoot(%q) = %q, %v, want %q", tc.cwd, root, ok, want)
		}
		if got := plainCWDProjectName(tc.cwd); got != tc.project {
			t.Errorf("plainCWDProjectName(%q) = %q, want %q", tc.cwd, got, tc.project)
		}
	}
}

// The root of a UNC share is no more one project than the root of a drive.
// Only the path says it is a share: the segments of the name do not.
func TestChatWorkspaceRootStopsAtAShare(t *testing.T) {
	setChatFolderHome(t)
	for _, cwd := range []string{
		`\\nas\` + chatFolder,
		`\\nas\team\` + chatFolder,
		`\\nas\team\.claude\worktrees\feat-1`,
		`\\?\C:\` + chatFolder,
	} {
		if root, ok := ChatWorkspaceRoot(cwd); ok || root != "" {
			t.Errorf("ChatWorkspaceRoot(%q) = %q, %v, want none", cwd, root, ok)
		}
	}
}

// The home directory of this machine counts wherever it is.
func TestChatWorkspaceRootKnowsTheHomeOfThisMachine(t *testing.T) {
	setChatFolderHome(t)
	for cwd, want := range map[string]string{
		"/srv/people/alex/" + chatFolder:                "",
		"/srv/people/alex/.codex/worktrees/ab12":        "",
		"/srv/people/alex/chats/" + chatFolder:          "/srv/people/alex/chats",
		"/srv/people/sam/" + chatFolder:                 "/srv/people/sam",
		"/srv/people/alex/repo/.codex/worktrees/feat-1": "/srv/people/alex/repo",
	} {
		want = filepath.FromSlash(want)
		if root, ok := ChatWorkspaceRoot(cwd); root != want || ok != (want != "") {
			t.Errorf("ChatWorkspaceRoot(%q) = %q, %v, want %q", cwd, root, ok, want)
		}
	}
}

func TestDropChatFolderKeepsOneUnderAHomeRoot(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"Users/alex/" + chatFolder, "Users/alex/" + chatFolder},
		{"home/alex/" + chatFolder, "home/alex/" + chatFolder},
		{"root/" + chatFolder, "root/" + chatFolder},
		{"C:/Users/alex/" + chatFolder, "C:/Users/alex/" + chatFolder},
		{"C:/" + chatFolder, "C:/" + chatFolder},
		{chatFolder, chatFolder},
		{"Users/alex/WorkBuddy/" + chatFolder, "Users/alex/WorkBuddy"},
		{"C:/Users/alex/WorkBuddy/" + chatFolder, "C:/Users/alex/WorkBuddy"},
		{"srv/chats/" + chatFolder, "srv/chats"},
		{"Users/alex/repo/.claude/worktrees/feat-1", "Users/alex/repo"},
		{"Users/alex/.claude/worktrees/feat-1", "Users/alex/.claude/worktrees/feat-1"},
	} {
		if got := strings.Join(dropChatFolder(strings.Split(tc.path, "/")), "/"); got != tc.want {
			t.Errorf("dropChatFolder(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestCollapseWorktreePathReadsTheOtherHostsPaths(t *testing.T) {
	setChatFolderHome(t)
	for _, tc := range []struct{ in, want string }{
		{`C:\Users\alex\repo\.claude\worktrees\feat-1\pkg\a.go`, `C:\Users\alex\repo\pkg\a.go`},
		{`C:\Users\alex\repo\.claude\worktrees\feat-1`, `C:\Users\alex\repo`},
		{`\\nas\team\repo\.codex\worktrees\feat-1\a.go`, `\\nas\team\repo\a.go`},
		{`C:\.claude\worktrees\feat-1\a.go`, `C:\.claude\worktrees\feat-1\a.go`},
		{"/srv/people/alex/.codex/worktrees/ab12/repo/a.go", "/srv/people/alex/.codex/worktrees/ab12/repo/a.go"},
		{"/Users/alex/repo/.claude/worktrees/a/.codex/worktrees/b/a.go", "/Users/alex/repo/a.go"},
	} {
		if got := CollapseWorktreePath(tc.in); got != tc.want {
			t.Errorf("CollapseWorktreePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func addChatFolderSeeds(f *testing.F) {
	f.Helper()
	for _, dir := range []string{
		"", "/", "C:", `C:\`, "/Users/alex", `C:\Users\alex`, "/srv/people/alex", "/Users/alex/repo",
		`C:\Users\alex\WorkBuddy AI`, `\\nas\team`, `\\nas\team\repo`, "repo", ".", "..", "/a/./b//c/..",
	} {
		for _, rest := range []string{
			"", "/" + chatFolder, `\` + chatFolder + `\`, "/.claude/worktrees/feat-1", `\.codex\worktrees\feat-1\pkg\a.go`,
			"/.git/worktrees/feat-1", "/.a/worktrees/.b/worktrees/c/d", "/.a/worktrees//b", "/worktrees/" + chatFolder,
		} {
			f.Add(dir + rest)
		}
	}
}

func FuzzChatWorkspaceRoot(f *testing.F) {
	setChatFolderHome(f)
	addChatFolderSeeds(f)
	f.Fuzz(func(t *testing.T, cwd string) {
		root, ok := ChatWorkspaceRoot(cwd)
		for _, sep := range []string{"/", `\`} {
			if again, okAgain := ChatWorkspaceRoot(cwd + sep); again != root || okAgain != ok {
				t.Fatalf("ChatWorkspaceRoot(%q) = %q, %v, with %q after it %q, %v", cwd, root, ok, sep, again, okAgain)
			}
		}
		if !ok {
			if root != "" {
				t.Fatalf("ChatWorkspaceRoot(%q) = %q with ok false", cwd, root)
			}
			return
		}
		clean := filepath.Clean(strings.TrimRight(cwd, `/\`))
		rest, under := strings.CutPrefix(clean, root)
		if !under || !strings.ContainsAny(rest[:min(len(rest), 1)], `/\`) {
			t.Fatalf("ChatWorkspaceRoot(%q) = %q, which %q is not under", cwd, root, clean)
		}
		if root == "" || root == "." || strings.HasSuffix(root, "/") || strings.HasSuffix(root, `\`) || isDriveSegment(root) || isHomeRootPath(root) {
			t.Fatalf("ChatWorkspaceRoot(%q) = %q, no workspace root", cwd, root)
		}
	})
}

func FuzzCollapseWorktreePath(f *testing.F) {
	setChatFolderHome(f)
	addChatFolderSeeds(f)
	swap := strings.NewReplacer("/", `\`, `\`, "/")
	f.Fuzz(func(t *testing.T, p string) {
		got := CollapseWorktreePath(p)
		if len(got) > len(p) {
			t.Fatalf("CollapseWorktreePath(%q) = %q, longer than the path", p, got)
		}
		if again := CollapseWorktreePath(got); again != got {
			t.Fatalf("CollapseWorktreePath(%q) = %q, and again %q", p, got, again)
		}
		if other := swap.Replace(CollapseWorktreePath(swap.Replace(p))); other != got {
			t.Fatalf("CollapseWorktreePath(%q) = %q, with the separators swapped %q", p, got, other)
		}
	})
}
