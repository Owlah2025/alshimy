#!/usr/bin/env bash
#
# docs-guard.sh — check the documentation invariants of alshimy.com.
#
# WHAT IT CHECKS
#   1. The source-of-truth documents exist: CLAUDE.md, the constitution,
#      docs/product/ and the design README. A missing one silently changes what
#      "read the sources" means.
#   2. Relative Markdown links resolve, including "#anchor" fragments, in every
#      Markdown file outside docs/history/. docs/history/ is the archive of the
#      earlier platform:
#      its links point at a tree that no longer exists and are not ours to fix.
#   3. Generated artifacts are not committed.
#
# WHAT IT DOES NOT CHECK
#   Prose quality, whether a decision is correct, or whether documentation
#   matches implementation. Those need a reader.
#
# USAGE
#   scripts/docs-guard.sh [repo-root]

set -euo pipefail

ROOT="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
cd "$ROOT"

fail=0
note() { printf '%s\n' "$*" >&2; }
problem() { note "docs-guard: $*"; fail=1; }

# --- 1. canonical documents -------------------------------------------------
REQUIRED_DOCS=(
  "CLAUDE.md"
  "AGENTS.md"
  ".specify/memory/constitution.md"
  "docs/product/PRD.md"
  "docs/product/BUSINESS_RULES.md"
  "docs/product/ARCHITECTURE.md"
  "docs/product/DESIGN_SYSTEM.md"
  "docs/product/OPERATIONS_COSTS.md"
  "docs/product/PROJECT_VISION.md"
  "design/README.md"
)
for doc in "${REQUIRED_DOCS[@]}"; do
  [ -f "$doc" ] || problem "required document is missing: $doc"
done

# --- 2. links and anchors --------------------------------------------------
python3 - "$ROOT" <<'PY' || fail=1
import os, re, sys, subprocess

root = sys.argv[1]
os.chdir(root)

def enumerate_markdown():
    """Every Markdown file this repository owns, tracked or not.

    WHY --others: enumerating with plain `git ls-files` skipped untracked files
    silently, so the guard could report success against a document it had never
    opened. It did exactly that on 2026-08-02, passing with "128 files checked"
    without reading the record being written at the time. --exclude-standard
    keeps .gitignore authoritative, so genuinely ignored files stay skipped;
    what returns is work-in-progress, which is precisely what a pre-commit
    check exists to read.
    """
    out = subprocess.run(
        ["git", "ls-files", "--cached", "--others", "--exclude-standard", "--", "*.md"],
        capture_output=True, text=True, check=True,
    ).stdout.splitlines()
    seen, files = set(), []
    for p in out:
        # .agents/ and .claude/ hold vendored tooling, and docs/history/ is the
        # archive of the earlier platform. Their contents are not ours to keep link-clean.
        if not p or p.startswith((".agents/", ".claude/", "frontend/node_modules/", "docs/history/")):
            continue
        if p not in seen:
            seen.add(p)
            files.append(p)
    return files


def git_index_entries():
    """Build index files and directory prefixes from git index (cached files)."""
    out = subprocess.run(
        ["git", "ls-files", "--cached"],
        capture_output=True, text=True, check=True,
    ).stdout.splitlines()
    files = set()
    dirs = {".", ""}
    for p in out:
        if not p:
            continue
        files.add(p)
        d = os.path.dirname(p)
        while d:
            dirs.add(d)
            dirs.add(os.path.normpath(d))
            d = os.path.dirname(d)
    return files, dirs


index_files, index_dirs = git_index_entries()
tracked = enumerate_markdown()

FENCE = re.compile(r"^```.*?^```", re.M | re.S)
INLINE_CODE = re.compile(r"`[^`\n]*`")

def prose(markdown: str) -> str:
    """Drop code so a snippet like exporters[kind](record) is not read as a link."""
    return INLINE_CODE.sub("", FENCE.sub("", markdown))

def slugify(heading: str) -> str:
    s = heading.strip().lower()
    s = re.sub(r"`|\*|_", "", s)
    # GitHub keeps the letters of every language.
    s = re.sub(r"[^\w\- ]", "", s)
    return s.replace(" ", "-")

def anchors(path: str) -> set:
    try:
        text = open(path, encoding="utf-8").read()
    except OSError:
        return set()
    return {slugify(h) for h in re.findall(r"^#{1,6}\s+(.*)$", text, re.M)}

anchor_cache = {}
failures = 0

LINK = re.compile(r"\[[^\]]*\]\(([^)\s]+)\)")

for doc in tracked:
    try:
        raw = open(doc, encoding="utf-8").read()
    except OSError:
        continue
    text = prose(raw)

    for target in LINK.findall(text):
        if target.startswith(("http://", "https://", "mailto:")):
            continue
        path, _, fragment = target.partition("#")

        resolved = doc if path == "" else os.path.normpath(
            os.path.join(os.path.dirname(doc), path))

        # Self-anchor links (`path == ""`) point to headings within `doc` itself.
        # `doc` is currently being read so it exists by construction; skip the index
        # check when `path == ""` so untracked work-in-progress Markdown documents can
        # reference their own anchors without needing to be staged first.
        # For explicit target paths (`path != ""`), require the target file or directory
        # prefix to be staged in the git index (`git ls-files --cached`). This is deliberate
        # because hosted CI runs `actions/checkout`, which only materializes tracked files.
        # If a developer hits "link target is not in git index", run `git add <target>`.
        if path != "" and resolved not in index_files and resolved not in index_dirs:
            if os.path.exists(resolved):
                print(f"docs-guard: {doc}: link target is not in git index: {target}", file=sys.stderr)
            else:
                print(f"docs-guard: {doc}: link target does not exist: {target}", file=sys.stderr)
            failures += 1
            continue

        if fragment and resolved.endswith(".md"):
            if resolved not in anchor_cache:
                anchor_cache[resolved] = anchors(resolved)
            if fragment not in anchor_cache[resolved]:
                print(f"docs-guard: {doc}: link anchor does not resolve: {target}", file=sys.stderr)
                failures += 1


sys.exit(1 if failures else 0)
PY

# --- 3. generated artifacts are not committed -------------------------------
GENERATED_ARTIFACTS=(
  "frontend/tsconfig.tsbuildinfo"
  "frontend/screenshots"
  "backend/tmp"
  "backend/api"
  "backend/worker"
)
for artifact in "${GENERATED_ARTIFACTS[@]}"; do
  if git ls-files --error-unmatch "$artifact" >/dev/null 2>&1; then
    problem "generated artifact is committed: $artifact"
  fi
done

# Counted with the same enumeration and the same exclusions the link/anchor
# check uses, so the reported number cannot describe a wider set than was
# actually read. It previously did: `git ls-files '*.md' | wc -l` reported 130
# while the check itself skipped .agents/, .claude/, and node_modules and read
# about 79. A guard that overstates its own coverage is the same defect class as
# one that skips untracked files.
#
# `|| true` on grep is deliberate: grep exits 1 on no matches, and under
# `set -o pipefail` that aborts the script with no message — which is exactly
# what happened on a tree with no untracked Markdown.
count_markdown() {
  git ls-files "$@" --exclude-standard -- '*.md' \
    | { grep -vE '^(\.agents/|\.claude/|frontend/node_modules/|docs/history/)' || true; } \
    | sort -u | wc -l | tr -d ' '
}

if [ "$fail" -eq 0 ]; then
  md_all=$(count_markdown --cached --others)
  md_untracked=$(count_markdown --others)
  if [ "$md_untracked" -gt 0 ]; then
    echo "docs-guard: ok ($md_all Markdown files checked, $md_untracked untracked)"
  else
    echo "docs-guard: ok ($md_all Markdown files checked)"
  fi
fi
exit "$fail"
