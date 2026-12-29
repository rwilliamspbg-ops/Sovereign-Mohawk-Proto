#!/usr/bin/env python3
"""Runtime-secret preconditions for every stack start the validation suite runs.

`docker compose up` hard-fails when a `secrets:` entry's `file:` source does not
exist (`invalid mount config for type "bind": bind source path does not exist`),
and `runtime-secrets-init` -- which runs as uid 10001 (PT-ROOT-01) -- fails when
it cannot write into the bind-mounted `runtime-secrets/` directory. Both are
preconditions of the stack, not of the change under test, so a stack-starting
script that rolls its own partial secret creation turns a green tree red.

That is exactly what happened to `Full Validation Scheduled Deep` on
2026-12-28 (F4 / issue #795): `scripts/golden_path_e2e.sh` and
`scripts/launch_sandbox.sh` each carried an inline copy of the token+CA
creation from before PT-GRAFANA-01, so neither produced
`runtime-secrets/grafana_admin_password` nor normalized ownership for uid
10001. The run failed on `golden-path-e2e` and `forensics-rehearsal`.

This gate checks two things:

1. every `file:` target under `runtime-secrets/` declared by any compose file is
   created by `scripts/ensure_runtime_secrets.sh`, the single provisioning path;
2. every script that starts a stack **and** is reachable from a Makefile target
   the full-validation suite runs calls that helper.

The script set is derived from `run_full_validation_suite.py` + the `Makefile`,
so adding a stack-starting script to a validated target requires the helper
automatically, with no list to keep in sync.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
HELPER = ROOT / "scripts" / "ensure_runtime_secrets.sh"
MAKEFILE = ROOT / "Makefile"
SUITE = ROOT / "tests" / "scripts" / "python" / "run_full_validation_suite.py"

# A compose secret precondition: `file: ./runtime-secrets/<name>`.
COMPOSE_SECRET_FILE_RE = re.compile(
    r"^\s*file:\s*\.?/?runtime-secrets/([A-Za-z0-9_.-]+)\s*$", re.MULTILINE
)
# A file the helper creates: a redirect target, or an openssl -keyout/-out.
HELPER_CREATED_RE = re.compile(r'(?:>|-keyout|-out)\s*"\$base/([^"/]+)"')
COMPOSE_UP_RE = re.compile(r"(?:docker[ -]compose|COMPOSE_CMD)\b[^\n]*\bup\b")
MAKE_TARGET_RE = re.compile(r"^([A-Za-z0-9_.-]+):")
SUITE_MAKE_RE = re.compile(r'"(make\s+[a-z0-9-]+)"')
SCRIPT_REF_RE = re.compile(r"(?:bash\s+|\./)(scripts/[A-Za-z0-9_.-]+\.sh)")
MAKE_RECURSE_RE = re.compile(r"(?:\$\(MAKE\)|\bmake)\s+([a-z0-9-]+)")


def rel(path: Path) -> str:
    try:
        return path.relative_to(ROOT).as_posix()
    except ValueError:
        return path.as_posix()


def compose_secret_files() -> dict[str, set[str]]:
    """Every `secrets: file: ./runtime-secrets/<name>` across the compose files."""
    required: dict[str, set[str]] = {}
    for path in sorted(ROOT.glob("docker-compose*.yml")):
        names = set(COMPOSE_SECRET_FILE_RE.findall(path.read_text(encoding="utf-8")))
        if names:
            required[rel(path)] = names
    return required


def helper_secret_files(helper: Path | None = None) -> set[str]:
    """Every file `scripts/ensure_runtime_secrets.sh` writes into its base dir."""
    path = helper if helper is not None else HELPER
    return set(HELPER_CREATED_RE.findall(path.read_text(encoding="utf-8")))


def makefile_recipes(makefile: Path | None = None) -> dict[str, str]:
    """Target name -> recipe text, for every target in the Makefile."""
    path = makefile if makefile is not None else MAKEFILE
    recipes: dict[str, list[str]] = {}
    current: str | None = None
    for line in path.read_text(encoding="utf-8").splitlines():
        if line.startswith("\t"):
            if current is not None:
                recipes[current].append(line)
            continue
        match = MAKE_TARGET_RE.match(line)
        if match:
            current = match.group(1)
            recipes.setdefault(current, [])
            continue
        if line.strip():
            current = None
    return {name: "\n".join(lines) for name, lines in recipes.items()}


def suite_targets(suite: Path | None = None) -> set[str]:
    """The `make <target>` commands the full-validation profiles execute."""
    path = suite if suite is not None else SUITE
    return {entry.split()[1] for entry in SUITE_MAKE_RE.findall(path.read_text(encoding="utf-8"))}


def validated_stack_scripts(
    suite: Path | None = None, makefile: Path | None = None
) -> tuple[list[Path], set[str]]:
    """Scripts the validation suite's targets reach that start a stack."""
    recipes = makefile_recipes(makefile)
    pending = sorted(suite_targets(suite))
    visited: set[str] = set()
    scripts: set[Path] = set()
    while pending:
        target = pending.pop()
        if target in visited:
            continue
        visited.add(target)
        body = recipes.get(target, "")
        for ref in SCRIPT_REF_RE.findall(body):
            scripts.add(ROOT / ref)
        for nested in MAKE_RECURSE_RE.findall(body):
            if nested in recipes and nested not in visited:
                pending.append(nested)
    stack_scripts = [
        path
        for path in sorted(scripts)
        if path.is_file() and COMPOSE_UP_RE.search(path.read_text(encoding="utf-8"))
    ]
    return stack_scripts, visited


def check() -> list[str]:
    problems: list[str] = []

    required = compose_secret_files()
    provided = helper_secret_files()
    if not required:
        problems.append(
            "no `file: ./runtime-secrets/...` compose secret found -- the check would be vacuous"
        )
    missing = sorted({name for names in required.values() for name in names} - provided)
    if missing:
        problems.append(
            f"{rel(HELPER)} does not create {missing}, required by "
            f"{sorted(required)} (a missing file fails `docker compose up`)"
        )

    stack_scripts, targets = validated_stack_scripts()
    if not stack_scripts:
        problems.append(
            "no stack-starting script found under the validation suite's make targets "
            "-- the check would be vacuous"
        )
    for script in stack_scripts:
        if "ensure_runtime_secrets" not in script.read_text(encoding="utf-8"):
            problems.append(
                f"{rel(script)} runs `compose up` (reached from "
                f"{sorted(targets)}) without calling {rel(HELPER)}: the compose secrets "
                f"and the uid-10001 ownership it guarantees would be missing"
            )
    return problems


def main() -> int:
    problems = check()
    if problems:
        print("Runtime-secret precondition check FAILED:", file=sys.stderr)
        for problem in problems:
            print(f"- {problem}", file=sys.stderr)
        return 1
    required = compose_secret_files()
    stack_scripts, _ = validated_stack_scripts()
    print(
        f"runtime-secret preconditions OK: {len(required)} compose file(s) declare secrets, "
        f"all created by {rel(HELPER)}; {len(stack_scripts)} validated stack-starting "
        f"script(s) call it"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
