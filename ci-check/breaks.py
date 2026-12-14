"""Breaks the code in one place at a time. The tests must fail for each break."""
import subprocess, sys
from pathlib import Path
P = Path("internal/sources/changes_generic.go")
BREAKS = [
    ("mark not skipped", "bytes.Equal(head, utf8BOM)", "bytes.Equal(head, nil)"),
    ("json not walked", 'if ext != ".jsonl" || !walkGenericJSONL(s.Path, w) {', 'if ext == ".jsonl" && !walkGenericJSONL(s.Path, w) {'),
    ("jsonl walked as json", 'if ext != ".jsonl" || !walkGenericJSONL(s.Path, w) {', 'if ext != "" {'),
    ("broken value skipped", "if dec.Decode(&v) != nil {\n\t\t\treturn\n", "if dec.Decode(&v) != nil {\n\t\t\tbreak\n"),
    ("late cwd not read", 'if !mayEdit && (w.cwd != "" || !lineNamesCwd(line)) {', "if !mayEdit {"),
    ("every line read for cwd", '|| !lineNamesCwd(line)) {', '|| !lineContainsAny(line, editCwdKeys)) {'),
    ("broken line with cwd stops", "stopped = mayEdit", "stopped = true"),
    ("broken edit does not stop", "stopped = mayEdit", "stopped = false"),
    ("quotes not searched", '[]byte(`"`+k+`"`)', "[]byte(k)"),
    ("directories not searched", 'return bytes.Contains(line, []byte(`"directories"`))', "return false"),
    ("cwd keys not searched", "for _, k := range editCwdKeys {\n\t\tif bytes", "for _, k := range editCwdKeys[:0] {\n\t\tif bytes"),
    ("drive is a directory", ' || isDriveSegment(dir) {\n\t\treturn ""', ' {\n\t\treturn ""'),
    ("root is a directory", 'if dir == "/" || dir == "." ||', 'if dir == "." ||'),
    ("dot is a directory", 'if dir == "/" || dir == "." ||', 'if dir == "/" ||'),
]
text = P.read_text(encoding="utf-8"); bad = 0
for name, old, new in BREAKS:
    if text.count(old) != 1:
        print("SURVIVED (no such place)", name, text.count(old)); bad = 1; continue
    P.write_text(text.replace(old, new), encoding="utf-8")
    run = subprocess.run(["go", "test", "-count=1", "./internal/sources", "-run", "TestGenericChanges|TestChanges|FuzzGenericChangesWalk"], capture_output=True, text=True)
    fails = [l.strip() for l in run.stdout.splitlines() if l.startswith("--- FAIL")]
    built = "build failed" not in run.stdout
    ok = run.returncode and built and fails
    print("found" if ok else "SURVIVED" if built else "DID NOT BUILD", "|", name, "|", "; ".join(f[9:60] for f in fails) or (run.stderr.splitlines() or ["-"])[-1][:120], flush=True)
    bad |= not ok
P.write_text(text, encoding="utf-8")
sys.exit(bad)
