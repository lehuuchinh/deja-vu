"""Breaks the code in one place at a time. The tests must fail for each break."""
import subprocess, sys
from pathlib import Path
P = Path("internal/sources/goose_failure.go")
BREAKS = [
    ("parts walked oldest first", "range slices.Backward(items)", "range slices.All(items)"),
    ("a read keeps the place", "if f.readOnly && !reads {", "if f.readOnly && !reads && false {"),
    ("any older call replaces a read", "if f.readOnly && !reads {", "if f.readOnly {"),
    ("an older edit replaces a newer one", "if f.readOnly && !reads {", "if !reads {"),
    ("every edit after a read replaces it", "files[ec.FilePath] = gooseTurnFile{at: f.at}", "files[ec.FilePath] = f"),
    ("edit put in the first place", "st.EditCalls[f.at] = ec", "st.EditCalls[0] = ec"),
    ("read is an edit", 'case "read", "read_file", "view_file":\n\t\treturn true', 'case "read_file", "view_file":\n\t\treturn true'),
    ("read_file is an edit", 'case "read", "read_file", "view_file":\n\t\treturn true', 'case "read", "view_file":\n\t\treturn true'),
    ("view_file is an edit", 'case "read", "read_file", "view_file":\n\t\treturn true', 'case "read", "read_file":\n\t\treturn true'),
    ("text_editor view is an edit", 'return str(args["command"]) == "view"', "_ = args\n\t\treturn false"),
    ("every text_editor call is a read", 'return str(args["command"]) == "view"', "_ = args\n\t\treturn true"),
    ("after not read", 'str(args["after"]), ', ""),
]
text = P.read_text(encoding="utf-8"); bad = 0
for name, old, new in BREAKS:
    assert text.count(old) == 1, (name, text.count(old))
    P.write_text(text.replace(old, new), encoding="utf-8")
    run = subprocess.run(["go", "test", "-count=1", "./internal/sources", "-run", "TestGooseTurn"], capture_output=True, text=True)
    fails = [l.strip() for l in run.stdout.splitlines() if l.startswith("    --- FAIL")]
    built = "build failed" not in run.stdout
    print("found" if run.returncode and built and fails else "SURVIVED or did not build", "|", name, "|", len(fails), "|", (fails or run.stderr.splitlines()[:1] or ["-"])[0][:110], flush=True)
    bad |= not (run.returncode and built and fails)
P.write_text(text, encoding="utf-8")
sys.exit(bad)
