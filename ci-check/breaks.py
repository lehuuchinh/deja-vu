"""Breaks the code in one place at a time. The tests must fail for each break."""
import subprocess, sys
from pathlib import Path
P = Path("internal/sources/chat_folder.go")
CUT = 'i := strings.LastIndexAny(p, `/\\`)'
BREAKS = [
    ("only slashes separate", CUT, 'i := strings.LastIndexAny(p, "/")'),
    ("parent not trimmed", "return strings.TrimRight(p[:max(i, 0)], `/\\`), p[i+1:]", "return p[:max(i, 0)], p[i+1:]"),
    ("path not cleaned", "filepath.Clean(strings.TrimRight(cwd, `/\\`))", "strings.TrimRight(cwd, `/\\`)+filepath.Base(cwd)[:0]"),
    ("end not trimmed", "filepath.Clean(strings.TrimRight(cwd, `/\\`))", "filepath.Clean(cwd)"),
    ("any folder is worktrees", 'last == "worktrees"', 'last != ""'),
    ("any folder is a dot dir", "isWorktreeDotDir(dir) && canBeWorkspaceRoot(root)", 'dir != "" && canBeWorkspaceRoot(root)'),
    ("worktree root not checked", "isWorktreeDotDir(dir) && canBeWorkspaceRoot(root)", "isWorktreeDotDir(dir)"),
    ("chat root not checked", "chatFolderName.MatchString(name) && canBeWorkspaceRoot(parent)", "chatFolderName.MatchString(name)"),
    ("empty root", 'dir == "" || dir == "."', 'dir == "."'),
    ("dot root", 'dir == "" || dir == "."', 'dir == ""'),
    ("drive root", "|| isDriveSegment(dir) || isHomeRootPath(dir)", "|| isHomeRootPath(dir)"),
    ("home root", "|| isDriveSegment(dir) || isHomeRootPath(dir)", "|| isDriveSegment(dir)"),
    ("share root", "return !unc || strings.Count(slashed(share), \"/\") > 1", "_, _ = share, unc\n\treturn true"),
    ("share without its folder", 'Count(slashed(share), "/") > 1', 'Count(slashed(share), "/") > 0'),
    ("no folder on a share", 'Count(slashed(share), "/") > 1', 'Count(slashed(share), "/") > 2'),
    ("home name dropped", " && !isHomeRootSegs(segs[:n-1]) {", " {"),
    ("collapse: home root", "isDriveSegment(prefix) || isHomeRootPath(prefix)", "isDriveSegment(prefix)"),
    ("collapse: drive root", "|| isDriveSegment(prefix) || isHomeRootPath(prefix)", "|| isHomeRootPath(prefix)"),
    ("collapse: only slashes", "dotStart := strings.LastIndexAny(p[:w-1], `/\\`)", 'dotStart := strings.LastIndexAny(p[:w-1], "/")'),
]
text = P.read_text(encoding="utf-8"); bad = 0
for name, old, new in BREAKS:
    assert text.count(old) == 1, (name, text.count(old))
    P.write_text(text.replace(old, new), encoding="utf-8")
    run = subprocess.run(["go", "test", "-count=1", "./internal/sources", "-run", "TestChat|TestCollapseWorktree|TestDropChatFolder|FuzzChatWorkspaceRoot|FuzzCollapseWorktreePath"], capture_output=True, text=True)
    fails = [l.strip() for l in run.stdout.splitlines() if l.startswith("--- FAIL")]
    built = "build failed" not in run.stdout
    ok = run.returncode and built and fails
    print("found" if ok else "SURVIVED" if built else "DID NOT BUILD", "|", name, "|", "; ".join(f[9:60] for f in fails) or (run.stderr.splitlines() or ["-"])[-1][:120], flush=True)
    bad |= not ok
P.write_text(text, encoding="utf-8")
sys.exit(bad)
