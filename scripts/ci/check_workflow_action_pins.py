#!/usr/bin/env python3
"""Ensure GitHub workflow actions are pinned to full commit SHAs.

Also checks the two toolchain floors that make a job's signal worthless when
they drift: every `actions/setup-go` must resolve the Go version `go.mod`
declares, and every `actions/setup-python` must install at least the Python
floor `docs/EXTERNAL_AUDIT_SCOPE.md` declares.
"""

from __future__ import annotations

import json
import re
import subprocess
import urllib.request
from pathlib import Path

WORKFLOWS_DIR = Path(".github/workflows")
GOMOD = Path("go.mod")
SCOPE_DOC = Path("docs/EXTERNAL_AUDIT_SCOPE.md")
USES_RE = re.compile(r"^\s*uses:\s*([^\s#]+)")
SHA_RE = re.compile(r"^[0-9a-f]{40}$")
GO_DIRECTIVE_RE = re.compile(r"^\s*go\s+(\d+\.\d+(?:\.\d+)?)\s*$", re.MULTILINE)
SETUP_GO_RE = re.compile(r"^\s*uses:\s*actions/setup-go@")
GO_VERSION_KEY_RE = re.compile(r"^\s*go-version:\s*(.+?)\s*$")
GO_VERSION_FILE_KEY_RE = re.compile(r"^\s*go-version-file:\s*(.+?)\s*$")
NEW_STEP_RE = re.compile(r"^\s*-\s")
NEW_USES_RE = re.compile(r"^\s*uses:")
SETUP_PYTHON_RE = re.compile(r"^\s*uses:\s*actions/setup-python@")
PY_VERSION_KEY_RE = re.compile(r"^\s*python-version:\s*(.+?)\s*$")
PY_VERSION_RE = re.compile(r"^(\d+)\.(\d+)(?:\.\d+)?$")
PYTHON_FLOOR_MARKER_RE = re.compile(r"<!--\s*python-floor:\s*(\d+\.\d+)\s*-->")


def is_local_action(ref: str) -> bool:
    return ref.startswith("./") or ref.startswith(".github/")


def is_docker_action(ref: str) -> bool:
    return ref.startswith("docker://")


def action_repo_slug(action: str) -> str | None:
    parts = action.split("/")
    if len(parts) < 2:
        return None
    owner, repo = parts[0], parts[1]
    if not owner or not repo:
        return None
    return f"{owner}/{repo}"


def validate_uses(value: str) -> str | None:
    # Local composite/reusable actions (`./path/to/action`) are resolved
    # from the same commit as the workflow itself, so there is no separate
    # ref to pin -- and no `@` suffix at all is the normal, expected form
    # (unlike third-party `owner/repo@ref` actions). Docker actions can
    # likewise reference a tag with no `@digest`. Both must be exempted
    # from the "missing @ref" check itself, not just from the SHA-format
    # check that runs after it.
    action = value.split("@", 1)[0]
    if is_local_action(action) or is_docker_action(value):
        return None
    if "@" not in value:
        return f"missing @ref: {value}"
    _, ref = value.rsplit("@", 1)
    if not SHA_RE.fullmatch(ref):
        return f"not pinned to 40-char SHA: {value}"
    return None


def commit_exists_via_api(repo_slug: str, ref: str) -> bool:
    """Resolve a commit SHA via the API (ls-remote omits untagged commits)."""
    request = urllib.request.Request(
        f"https://api.github.com/repos/{repo_slug}/commits/{ref}",
        headers={
            "Accept": "application/vnd.github+json",
            "User-Agent": "workflow-pin-check",
        },
    )
    try:
        with urllib.request.urlopen(request, timeout=20) as response:
            payload = json.load(response)
        return payload.get("sha") == ref
    except (OSError, ValueError):
        return False


def sha_exists_in_repo(repo_slug: str, ref: str, cache: dict[str, set[str] | None]) -> bool:
    if repo_slug not in cache:
        proc = subprocess.run(
            ["git", "ls-remote", f"https://github.com/{repo_slug}.git"],
            check=False,
            capture_output=True,
            text=True,
            timeout=60,
        )
        if proc.returncode != 0:
            cache[repo_slug] = None
        else:
            commits: set[str] = set()
            for line in proc.stdout.splitlines():
                if not line.strip():
                    continue
                sha = line.split()[0]
                if SHA_RE.fullmatch(sha):
                    commits.add(sha)
            cache[repo_slug] = commits

    commits_or_none = cache[repo_slug]
    if commits_or_none is None or ref not in commits_or_none:
        # `git ls-remote` only advertises refs, not every commit SHA. Fall
        # back to the API for commit-pinned actions that are not tagged.
        return commit_exists_via_api(repo_slug, ref)
    return True


def go_mod_version() -> str | None:
    if not GOMOD.is_file():
        return None
    match = GO_DIRECTIVE_RE.search(GOMOD.read_text(encoding="utf-8"))
    return match.group(1) if match else None


def with_block_value(lines: list[str], uses_index: int, key_re: re.Pattern[str]) -> str | None:
    """Return the value of `key_re` from the `with:` block of a `uses:` step.

    The scan is bounded to the current step: it stops at the next list item or the
    next `uses:`, so a key belonging to a later action cannot be attributed to
    this one.
    """
    for follow in lines[uses_index + 1 :]:
        if NEW_STEP_RE.match(follow) or NEW_USES_RE.match(follow):
            break
        match = key_re.match(follow)
        if match:
            return match.group(1).strip().strip("'\"")
    return None


def setup_go_version_spec(lines: list[str], uses_index: int) -> tuple[str | None, str | None]:
    """Return (go-version, go-version-file) from the `with:` block of a setup-go step."""
    return (
        with_block_value(lines, uses_index, GO_VERSION_KEY_RE),
        with_block_value(lines, uses_index, GO_VERSION_FILE_KEY_RE),
    )


def check_go_toolchain() -> list[str]:
    """Every `actions/setup-go` step must resolve the Go version `go.mod` declares.

    A literal `go-version:` that disagrees with go.mod -- or that omits the patch
    component, which setup-go resolves to its own latest patch -- makes the job
    install a toolchain go.mod rejects. setup-go sets `GOTOOLCHAIN=local`, so the
    module refuses to load and the job fails before a single test runs: it is red
    regardless of the code, and its signal is worthless. That is exactly how
    `fuzz.yml` broke when go.mod moved to 1.27.5 while the workflow stayed on
    1.27.4. Prefer `go-version-file: go.mod`, which cannot drift.
    """
    want = go_mod_version()
    if want is None:
        return []
    violations: list[str] = []
    for workflow in sorted(WORKFLOWS_DIR.glob("*.yml")):
        lines = workflow.read_text(encoding="utf-8").splitlines()
        for i, line in enumerate(lines):
            if not SETUP_GO_RE.match(line):
                continue
            version, version_file = setup_go_version_spec(lines, i)
            if version_file is not None:
                if version_file.lstrip("./") != "go.mod":
                    violations.append(
                        f"{workflow}:{i + 1}: setup-go reads {version_file!r}, not go.mod"
                    )
                continue
            if version is None:
                violations.append(
                    f"{workflow}:{i + 1}: setup-go sets neither go-version nor go-version-file"
                )
                continue
            if version != want:
                violations.append(
                    f"{workflow}:{i + 1}: setup-go go-version {version!r} != go.mod {want!r}"
                )
    return violations


def python_floor() -> tuple[int, int] | None:
    """The supported Python floor, declared once in the audit scope document."""
    if not SCOPE_DOC.is_file():
        return None
    match = PYTHON_FLOOR_MARKER_RE.search(SCOPE_DOC.read_text(encoding="utf-8"))
    if match is None:
        return None
    major, minor = match.group(1).split(".")
    return int(major), int(minor)


def parse_python_version(spec: str) -> tuple[int, int] | None:
    """Parse a setup-python `python-version` into (major, minor), or None.

    Only single versions are comparable: a range, a wildcard (`3.x`) or a
    semver-style constraint cannot be ordered against the floor, so those are
    reported rather than silently accepted.
    """
    match = PY_VERSION_RE.match(spec)
    if match is None:
        return None
    return int(match.group(1)), int(match.group(2))


def check_python_floor() -> list[str]:
    """Every `actions/setup-python` step must install at least the declared floor.

    `scripts/` is the reproducibility surface an external reviewer runs first,
    and its supported interpreter was undeclared. The 2026-12-28 audit (F4 /
    issue #795) ran the claim-hygiene gates on the macOS system `python3`
    (3.9.6) and hit `Path.write_text(..., newline=...)`, a 3.10-only keyword,
    with nothing in the audit scope warning that a newer interpreter was
    required. The floor now lives in `docs/EXTERNAL_AUDIT_SCOPE.md` as a
    `<!-- python-floor: N.N -->` marker, and this check keeps CI from running a
    job below it -- a job on an unsupported interpreter would fail on the
    interpreter rather than on the change.
    """
    floor = python_floor()
    if floor is None:
        return [f"{SCOPE_DOC}: missing or unparsable <!-- python-floor: N.N --> marker"]
    floor_text = f"{floor[0]}.{floor[1]}"
    violations: list[str] = []
    found = 0
    for workflow in sorted(WORKFLOWS_DIR.glob("*.yml")):
        lines = workflow.read_text(encoding="utf-8").splitlines()
        for i, line in enumerate(lines):
            if not SETUP_PYTHON_RE.match(line):
                continue
            found += 1
            spec = with_block_value(lines, i, PY_VERSION_KEY_RE)
            if spec is None:
                violations.append(f"{workflow}:{i + 1}: setup-python sets no python-version")
                continue
            parsed = parse_python_version(spec)
            if parsed is None:
                violations.append(
                    f"{workflow}:{i + 1}: setup-python python-version {spec!r} is not a "
                    f"single X.Y version, so it cannot be compared to the {floor_text} floor"
                )
                continue
            if parsed < floor:
                violations.append(
                    f"{workflow}:{i + 1}: setup-python python-version {spec!r} is below the "
                    f"declared floor {floor_text} ({SCOPE_DOC})"
                )
    if found == 0:
        # A glob that matched nothing would make this check pass vacuously, which
        # is the failure mode it exists to prevent.
        violations.append(
            f"{WORKFLOWS_DIR}: no actions/setup-python step found, so the "
            f"{floor_text} floor check would be vacuous"
        )
    return violations


def main() -> int:
    violations: list[str] = check_go_toolchain()
    violations.extend(check_python_floor())
    sha_cache: dict[str, set[str] | None] = {}

    for workflow in sorted(WORKFLOWS_DIR.glob("*.yml")):
        for i, line in enumerate(workflow.read_text(encoding="utf-8").splitlines(), start=1):
            match = USES_RE.match(line)
            if not match:
                continue
            value = match.group(1).strip()
            issue = validate_uses(value)
            if issue:
                violations.append(f"{workflow}:{i}: {issue}")
                continue

            action = value.split("@", 1)[0]
            if is_local_action(action) or is_docker_action(value):
                continue

            _, ref = value.rsplit("@", 1)
            repo_slug = action_repo_slug(action)
            if repo_slug is None:
                violations.append(f"{workflow}:{i}: unable to parse action repo: {value}")
                continue

            if not sha_exists_in_repo(repo_slug, ref, sha_cache):
                violations.append(f"{workflow}:{i}: unresolved action SHA: {value}")

    if violations:
        print("Workflow pin check failed:")
        for v in violations:
            print(f"- {v}")
        return 1

    print(
        "Workflow pin check passed (action SHAs pinned; every setup-go resolves go.mod; "
        "every setup-python is at or above the declared floor)."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
