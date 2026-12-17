#!/usr/bin/env python3
"""Gate: no Lean file may escape verification unnoticed.

Lake's ``lean_lib`` targets in ``proofs/lakefile.lean`` declare no explicit
globs, so each library is built from its root module's import closure. A
``.lean`` file that nothing imports therefore never gets an ``.olean`` and is
never type-checked -- it is invisible to ``lake build`` and to every other
gate. ``proofs/quarantined/README.md`` documents this failure mode and the
four files that were already lost to it.

This script makes the invariant mechanical: every ``*.lean`` under a checked
root must be either reachable from a library entry module or present in
``proofs/quarantined/manifest.json`` with a non-empty ``reason`` and a known
``kind`` (``quarantined`` or ``runner``). A manifest entry that *is* reachable
fails, because a quarantined file that became imported has to be un-quarantined
(or its entry removed) in the same change. Runner entries must name a
non-empty ``ci_command`` so a deliberately unimported assertion-bearing file
still gets executed.

Exit status: 0 when the invariant holds, 1 otherwise (including a missing or
malformed manifest). Stdlib only.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Iterable, Sequence

DEFAULT_ROOTS: tuple[str, ...] = (
    "proofs/LeanFormalization",
    "proofs/Specification",
    "proofs/Refinement",
)
DEFAULT_ENTRY = "proofs/LeanFormalization.lean"
DEFAULT_MANIFEST = "proofs/quarantined/manifest.json"

MANIFEST_KINDS: tuple[str, ...] = ("quarantined", "runner")
LEAN_SUFFIX = ".lean"
LAKE_DIR = ".lake"
PACKAGES_DIR = f"{LAKE_DIR}/packages"

# ``import Foo.Bar`` and the tolerated ``import - Foo.Bar`` spelling. Trailing
# ``--`` comments are stripped first so ``import Foo.Bar -- note`` still parses.
IMPORT_RE = re.compile(r"^\s*import\s+(?:-\s*)?([A-Za-z_][A-Za-z0-9_.]*)\s*$")


@dataclass(frozen=True)
class Violation:
    """A single failed invariant check."""

    code: str
    path: str
    message: str
    suggested_fix: str = ""

    def as_dict(self) -> dict[str, str]:
        return {
            "code": self.code,
            "path": self.path,
            "message": self.message,
            "suggested_fix": self.suggested_fix,
        }


@dataclass(frozen=True)
class Entry:
    """One manifest entry, resolved to a real file."""

    index: int
    path: Path
    kind: str
    reason: str
    ci_command: str
    added: str


@dataclass
class Coverage:
    """Result of checking one repository tree.

    Paths are absolute internally; reports convert them to repo-relative form.
    """

    repo_root: Path
    roots: list[Path]
    entry_modules: list[Path]
    manifest: Path
    files: list[Path]
    reachable: set[Path]
    entries: list[Entry]
    violations: list[Violation]

    @property
    def ok(self) -> bool:
        return not self.violations

    @property
    def quarantined(self) -> list[Entry]:
        return [entry for entry in self.entries if entry.kind == "quarantined"]

    @property
    def runners(self) -> list[Entry]:
        return [entry for entry in self.entries if entry.kind == "runner"]

    def unreachable_files(self) -> list[Path]:
        """Files under the roots that the closure does not reach."""
        return sorted(set(self.files) - self.reachable)


def parse_imports(source: str) -> list[str]:
    """Return the module names imported by *source*, one per line.

    ``export import``, ``open`` and comment lines are ignored. A leading ``-``
    on the import (``import - Foo``) is tolerated and treated as a normal
    import, since it does not change which module the file depends on.
    """
    modules: list[str] = []
    for line in source.splitlines():
        code = line.split("--", 1)[0]
        match = IMPORT_RE.match(code)
        if match is not None:
            modules.append(match.group(1))
    return modules


def _module_path(base: Path, module: str) -> Path:
    candidate = base / Path(*module.split("."))
    return candidate.with_suffix(LEAN_SUFFIX) if candidate.suffix != LEAN_SUFFIX else candidate


def _package_dirs(base: Path) -> list[Path]:
    packages = base / PACKAGES_DIR
    if not packages.is_dir():
        return []
    return sorted(path for path in packages.iterdir() if path.is_dir())


def _search_bases(roots: Sequence[Path], repo_root: Path) -> list[Path]:
    """Directories to resolve module names against.

    A root's parent holds its sibling index modules (``proofs/Specification``
    -> ``proofs/Specification.lean``) and the packages directory, so the
    parent plus the repo root cover both project modules and vendored
    dependencies such as mathlib.
    """
    bases: list[Path] = []
    for root in roots:
        for base in (root.parent, repo_root):
            if base not in bases:
                bases.append(base)
    return bases


def resolve_module(module: str, bases: Sequence[Path]) -> Path | None:
    """Map a dotted module name to a ``.lean`` file, or ``None``.

    Project modules resolve under the checked roots' parents; third-party
    modules (mathlib and friends) resolve under ``<base>/.lake/packages``.
    A module that resolves in neither is external to this tree -- the gate
    only cares about files it can see, and a genuinely missing *project*
    module is reported separately by :func:`_is_project_module`.
    """
    for base in bases:
        candidate = _module_path(base, module)
        if candidate.is_file():
            return candidate
        for package in _package_dirs(base):
            candidate = _module_path(package, module)
            if candidate.is_file():
                return candidate
    return None


def _is_project_module(module: str, root_names: set[str]) -> bool:
    """True if *module* lives under one of the checked roots.

    Only modules whose top-level segment names a root directory can be missing
    from the tree; anything else (Mathlib, Std, Lean, Batteries, ...) is a
    dependency and its absence is not this gate's problem -- ``lake build``
    would fail loudly anyway.
    """
    return module.split(".")[0] in root_names


def iter_lean_files(roots: Sequence[Path]) -> list[Path]:
    """Sorted files under *roots*, skipping any ``.lake`` directory."""
    files: set[Path] = set()
    for root in roots:
        for path in root.rglob(f"*{LEAN_SUFFIX}"):
            if LAKE_DIR in path.parts:
                continue
            files.add(path)
    return sorted(files)


def build_closure(
    entry_modules: Sequence[Path],
    bases: Sequence[Path],
    root_names: set[str],
) -> tuple[set[Path], list[tuple[Path, str]]]:
    """Transitive closure of files reachable from *entry_modules*.

    Returns the reachable file set and a list of ``(importer, module)`` pairs
    for project modules that resolve to no file at all.
    """
    reachable = set(entry_modules)
    queue = list(entry_modules)
    unresolved: list[tuple[Path, str]] = []
    while queue:
        current = queue.pop(0)
        try:
            source = current.read_text(encoding="utf-8")
        except OSError as exc:  # pragma: no cover - entries are checked to exist
            unresolved.append((current, f"<unreadable: {exc}>"))
            continue
        for module in parse_imports(source):
            target = resolve_module(module, bases)
            if target is None:
                if _is_project_module(module, root_names):
                    unresolved.append((current, module))
                continue
            if target in reachable:
                continue
            reachable.add(target)
            queue.append(target)
    return reachable, unresolved


def load_manifest(manifest: Path, repo_root: Path) -> tuple[list[object], list[Violation]]:
    """Read the quarantine/runner manifest, tolerating list-or-object shapes."""
    display = _relative(manifest, repo_root)
    fix = (
        f"create {display} with an \"entries\" array, then add every "
        "unimported file as an entry with a non-empty reason"
    )
    if not manifest.is_file():
        return [], [Violation("missing_manifest", display, f"manifest not found: {display}", fix)]
    try:
        raw = manifest.read_text(encoding="utf-8")
    except OSError as exc:
        return [], [Violation("manifest_unreadable", display, str(exc), fix)]
    try:
        data = json.loads(raw)
    except json.JSONDecodeError as exc:
        return [], [Violation("malformed_manifest", display, f"malformed JSON: {exc}", fix)]
    if isinstance(data, list):
        return data, []
    if isinstance(data, dict) and isinstance(data.get("entries"), list):
        return data["entries"], []
    return [], [
        Violation(
            "malformed_manifest",
            manifest.as_posix(),
            'expected a JSON array of entries or an object with an "entries" array',
            fix,
        )
    ]


def _normalized(path: Path) -> Path:
    """Collapse ``.``/``..`` components without resolving symlinks."""
    return Path(os.path.normpath(path))


def _resolve_entry_path(raw: str, repo_root: Path, manifest: Path) -> Path:
    """Resolve a manifest path, accepting repo-root-relative or manifest-relative.

    The checked-in manifest is repo-root-relative; accepting the
    manifest-relative form too keeps hand-written entries readable next to the
    files they describe.
    """
    for candidate in (repo_root / raw, manifest.parent / raw):
        if candidate.is_file():
            return _normalized(candidate)
    return _normalized(repo_root / raw)


def build_entries(
    raw_entries: Iterable[object],
    repo_root: Path,
    manifest: Path,
    reachable: set[Path],
) -> tuple[list[Entry], list[Violation]]:
    """Validate manifest entries and resolve their paths."""
    entries: list[Entry] = []
    violations: list[Violation] = []

    for index, raw in enumerate(raw_entries):
        if not isinstance(raw, dict):
            violations.append(
                Violation(
                    "malformed_entry",
                    f"entries[{index}]",
                    "manifest entry is not a JSON object",
                    'each entry needs at least a "path" string',
                )
            )
            continue

        raw_path = raw.get("path")
        if not isinstance(raw_path, str) or not raw_path.strip():
            violations.append(
                Violation(
                    "malformed_entry",
                    f"entries[{index}]",
                    'manifest entry has no non-empty string "path"',
                    'each entry needs at least a "path" string',
                )
            )
            continue

        path = _resolve_entry_path(raw_path, repo_root, manifest)
        display = _relative(path, repo_root)
        if not path.is_file():
            violations.append(
                Violation(
                    "manifest_entry_missing_file",
                    display,
                    f"manifest entry does not exist: {raw_path}",
                    "correct the path to an existing .lean file, or delete the entry",
                )
            )
            entries.append(Entry(index, path, "", "", "", ""))
            continue

        kind = raw.get("kind")
        if kind not in MANIFEST_KINDS:
            violations.append(
                Violation(
                    "invalid_kind",
                    display,
                    f"manifest entry kind must be one of {list(MANIFEST_KINDS)}, got {kind!r}",
                    f'use "kind": "{MANIFEST_KINDS[0]}" or "{MANIFEST_KINDS[1]}"',
                )
            )
            kind = "" if kind is None else str(kind)

        reason = raw.get("reason")
        if not isinstance(reason, str) or not reason.strip():
            violations.append(
                Violation(
                    "empty_reason",
                    display,
                    "manifest entry needs a non-empty \"reason\"",
                    'add a "reason" explaining why the file is not compiled',
                )
            )
            reason = "" if not isinstance(reason, str) else reason

        ci_command = raw.get("ci_command", "")
        if not isinstance(ci_command, str):
            ci_command = ""
        if kind == "runner" and not ci_command.strip():
            violations.append(
                Violation(
                    "runner_missing_ci_command",
                    display,
                    "runner entry must name a non-empty \"ci_command\"",
                    'add "ci_command": "lake env lean --run LeanFormalization/Ed25519Test.lean" '
                    "or change the kind to \"quarantined\"",
                )
            )

        added = raw.get("added", "")
        if not isinstance(added, str):
            added = ""

        entry = Entry(index, path, kind, reason.strip(), ci_command.strip(), added)
        if entry.path in reachable:
            violations.append(
                Violation(
                    "manifest_entry_reachable",
                    _relative(entry.path, repo_root),
                    f"manifest entry is reachable from the entry modules, so it is compiled anyway "
                    f"(kind={entry.kind!r})",
                    "remove the entry and import the module, or move the file out of the roots "
                    "so it stays quarantined",
                )
            )
        entries.append(entry)

    return entries, violations


def check_coverage(
    repo_root: Path,
    roots: Sequence[Path],
    entry_modules: Sequence[Path],
    manifest: Path,
) -> Coverage:
    """Enforce the compile-coverage invariant and collect every violation."""
    repo_root = _normalized(repo_root)
    roots = [_normalized(root if root.is_absolute() else repo_root / root) for root in roots]
    entry_modules = [
        _normalized(entry if entry.is_absolute() else repo_root / entry) for entry in entry_modules
    ]
    manifest = _normalized(manifest if manifest.is_absolute() else repo_root / manifest)

    files = iter_lean_files(roots)
    root_names = {root.name for root in roots}
    bases = _search_bases(roots, repo_root)

    root_violations: list[Violation] = []
    for root in roots:
        if not root.is_dir():
            root_violations.append(
                Violation(
                    "root_not_found",
                    _relative(root, repo_root),
                    f"root directory does not exist: {_relative(root, repo_root)}",
                    "pass an existing directory as --root (default: "
                    + ", ".join(DEFAULT_ROOTS)
                    + ")",
                )
            )

    missing_entries = [entry for entry in entry_modules if not entry.is_file()]

    if missing_entries:
        # Without an entry module there is no closure to compute; report the
        # configuration error instead of 93 misleading unimported_file rows.
        reachable: set[Path] = set()
        unresolved: list[tuple[Path, str]] = []
    else:
        reachable, unresolved = build_closure(entry_modules, bases, root_names)

    raw_entries, violations = load_manifest(manifest, repo_root)
    entries, entry_violations = build_entries(raw_entries, repo_root, manifest, reachable)
    violations.extend(entry_violations)
    violations.extend(root_violations)
    for entry in missing_entries:
        violations.append(
            Violation(
                "entry_missing",
                _relative(entry, repo_root),
                f"entry module does not exist: {_relative(entry, repo_root)}",
                "pass an existing entry module with --entry "
                f"(default: {DEFAULT_ENTRY})",
            )
        )

    for importer, module in unresolved:
        violations.append(
            Violation(
                "unresolved_import",
                _relative(importer, repo_root),
                f"imports project module {module}, which does not exist under the checked roots",
                "correct the module name, or add the missing file",
            )
        )

    covered = {entry.path for entry in entries if entry.kind in MANIFEST_KINDS}
    for path in ([] if missing_entries else sorted(set(files) - reachable)):
        if path in covered:
            continue
        relative = _relative(path, repo_root)
        snippet = json.dumps(
            {"path": relative, "kind": "quarantined", "reason": "<why this file is not compiled>"},
            sort_keys=True,
        )
        violations.append(
            Violation(
                "unimported_file",
                relative,
                "file is not reachable from any entry module and is not covered by the manifest",
                f"add {snippet} to {_relative(manifest, repo_root)}, "
                "or import it from an entry module",
            )
        )

    return Coverage(
        repo_root=repo_root,
        roots=roots,
        entry_modules=entry_modules,
        manifest=manifest,
        files=files,
        reachable=reachable,
        entries=entries,
        violations=violations,
    )


def _relative(path: Path, root: Path) -> str:
    try:
        return path.relative_to(root).as_posix()
    except ValueError:
        return path.as_posix()


def render_text(coverage: Coverage, quiet: bool = False) -> str:
    """Human-readable report; ``quiet`` keeps only the verdict and violations."""
    root = coverage.repo_root
    if quiet:
        if coverage.violations:
            lines = [f"FAILED: compile coverage violated ({len(coverage.violations)} issue(s))"]
            lines.extend(
                f"  - [{violation.code}] {violation.path}: {violation.message}"
                for violation in coverage.violations
            )
            lines.extend(
                f"    fix: {violation.suggested_fix}"
                for violation in coverage.violations
                if violation.suggested_fix
            )
            return "\n".join(lines)
        return (
            f"OK: all {len(coverage.files)} files under the roots are reachable from an "
            f"entry module or covered by {_relative(coverage.manifest, root)} "
            f"({len(coverage.quarantined)} quarantined, {len(coverage.runners)} runner)"
        )

    lines: list[str] = []
    lines.append("compile coverage gate")
    lines.append(f"  roots:    {', '.join(_relative(path, root) for path in coverage.roots)}")
    entries_text = ", ".join(_relative(path, root) for path in coverage.entry_modules)
    lines.append(f"  entries:  {entries_text}")
    lines.append(f"  manifest: {_relative(coverage.manifest, root)}")
    lines.append("")

    lines.append(f"  files under roots: {len(coverage.files)}")
    lines.append(f"  reachable:         {len(coverage.reachable & set(coverage.files))}")
    lines.append(f"  quarantined:       {len(coverage.quarantined)}")
    lines.append(f"  runners:           {len(coverage.runners)}")

    if coverage.quarantined:
        lines.append("  quarantined files:")
        lines.extend(f"    - {_relative(entry.path, root)}" for entry in coverage.quarantined)
    if coverage.runners:
        lines.append("  runner files:")
        lines.extend(f"    - {_relative(entry.path, root)}" for entry in coverage.runners)

    unreachable = coverage.unreachable_files()
    if unreachable:
        lines.append(f"  unreachable under roots: {len(unreachable)}")
        lines.extend(f"    - {_relative(path, root)}" for path in unreachable)

    if coverage.violations:
        lines.append("")
        lines.append(f"  violations ({len(coverage.violations)}):")
        for violation in coverage.violations:
            lines.append(f"    - [{violation.code}] {violation.path}")
            lines.append(f"      {violation.message}")
            if violation.suggested_fix:
                lines.append(f"      fix: {violation.suggested_fix}")
        lines.append("")
        lines.append(f"FAILED: compile coverage violated ({len(coverage.violations)} issue(s))")
    else:
        lines.append("")
        lines.append(
            f"OK: all {len(coverage.files)} files under the roots are reachable from an "
            f"entry module or covered by {_relative(coverage.manifest, root)} "
            f"({len(coverage.quarantined)} quarantined, {len(coverage.runners)} runner)"
        )
    return "\n".join(lines)


def build_report(coverage: Coverage) -> dict[str, object]:
    """Machine-readable report for ``--json``."""
    root = coverage.repo_root
    return {
        "ok": coverage.ok,
        "repo_root": str(root),
        "roots": [_relative(path, root) for path in coverage.roots],
        "entry_modules": [_relative(path, root) for path in coverage.entry_modules],
        "manifest": _relative(coverage.manifest, root),
        "totals": {
            "files_under_roots": len(coverage.files),
            "reachable": len(coverage.reachable & set(coverage.files)),
            "quarantined": len(coverage.quarantined),
            "runners": len(coverage.runners),
            "manifest_entries": len(coverage.entries),
        },
        "quarantined_files": [_relative(entry.path, root) for entry in coverage.quarantined],
        "runner_files": [_relative(entry.path, root) for entry in coverage.runners],
        "unreachable_files": [_relative(path, root) for path in coverage.unreachable_files()],
        "violations": [violation.as_dict() for violation in coverage.violations],
    }


def default_entry_modules(roots: Sequence[Path], primary: Path) -> list[Path]:
    """Primary entry plus each root's sibling index module, when it exists.

    Each root directory has a sibling index module (``proofs/Specification``
    -> ``proofs/Specification.lean``) that is the actual Lake entry for that
    library; treating only ``LeanFormalization.lean`` as an entry would leave
    every ``Specification/`` and ``Refinement/`` file invisible.
    """
    entries = [primary]
    for root in roots:
        sibling = root.with_suffix(LEAN_SUFFIX)
        if sibling.is_file() and sibling not in entries:
            entries.append(sibling)
    return entries


def parse_args(argv: Sequence[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Fail if any Lean file under a root is unreachable and unmanifested.",
    )
    parser.add_argument(
        "--repo-root",
        type=Path,
        default=None,
        help="repository root (default: the parent of scripts/ci)",
    )
    parser.add_argument(
        "--root",
        action="append",
        default=None,
        metavar="PATH",
        help=f"root directory to scan (default: {', '.join(DEFAULT_ROOTS)}); repeatable",
    )
    parser.add_argument(
        "--entry",
        action="append",
        default=None,
        metavar="PATH",
        help=f"entry module (default: {DEFAULT_ENTRY}); repeatable",
    )
    parser.add_argument(
        "--extra-entry",
        action="append",
        default=None,
        metavar="PATH",
        help="additional entry module; repeatable (default: each root's sibling index module)",
    )
    parser.add_argument(
        "--no-extra-entries",
        action="store_true",
        help="do not add the sibling index modules of the roots as entries",
    )
    parser.add_argument(
        "--manifest",
        type=Path,
        default=None,
        help=f"quarantine/runner manifest (default: {DEFAULT_MANIFEST})",
    )
    parser.add_argument("--json", action="store_true", help="emit a JSON report")
    parser.add_argument(
        "--quiet", action="store_true", help="print only the verdict and violations"
    )
    args = parser.parse_args(argv)
    if args.quiet and args.json:
        print("--quiet is ignored when --json is given", file=sys.stderr)
    return args


def main(argv: Sequence[str] | None = None) -> int:
    args = parse_args(argv)
    repo_root = _normalized(args.repo_root or Path(__file__).resolve().parents[2])
    if args.root:
        raw_roots = [Path(root) for root in args.root]
    else:
        raw_roots = [Path(root) for root in DEFAULT_ROOTS]
    roots = [_normalized(root if root.is_absolute() else repo_root / root) for root in raw_roots]
    raw_entries = [Path(entry) for entry in args.entry] if args.entry else [Path(DEFAULT_ENTRY)]
    entries = [
        _normalized(entry if entry.is_absolute() else repo_root / entry) for entry in raw_entries
    ]
    if not args.no_extra_entries:
        for path in default_entry_modules(roots, entries[0])[1:]:
            if path not in entries:
                entries.append(path)
    manifest_arg = args.manifest if args.manifest is not None else Path(DEFAULT_MANIFEST)
    manifest = _normalized(manifest_arg if manifest_arg.is_absolute() else repo_root / manifest_arg)

    coverage = check_coverage(repo_root, roots, entries, manifest)

    if args.json:
        print(json.dumps(build_report(coverage), indent=2))
    elif args.quiet:
        print(render_text(coverage, quiet=True))
    else:
        print(render_text(coverage))
    return 0 if coverage.ok else 1


if __name__ == "__main__":
    raise SystemExit(main())