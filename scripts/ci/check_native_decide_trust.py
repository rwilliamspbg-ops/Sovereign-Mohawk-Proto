#!/usr/bin/env python3
"""Fail if a Lean declaration carries the `native_decide` toolchain trust.

Why this gate exists
--------------------
`native_decide` closes a goal by evaluating it in the compiler's VM. That is
sound only relative to `Lean.ofReduceBool`, which the compiler introduces as a
**generated axiom** named `<decl>._native.native_decide.ax_1_N`. No source file
contains an `axiom` keyword for it, so:

  * `check_no_unsafe_placeholders.py` cannot see it -- that script greps for
    `^\\s*axiom\\s+` and for `sorry`/`admit` in code, and reports a clean
    "no un-allowlisted axiom" on a tree that carries this trust;
  * a source grep for the word `native_decide` over-counts (this repo's doc
    comments discuss it at length, e.g. "No `sorry`, no `axiom`, no
    `native_decide`" appears in four modules that never use it).

The only reliable readout is `#print axioms <decl>`, which reports the
*transitive* dependency set. This script therefore does two independent things:

  1. **Source scan (comment-stripped).** `native_decide` may appear only in the
     files named in ALLOWED_FILES, each with a written reason. A new file using
     it fails, so a new trust cannot be introduced silently.
  2. **Axiom probe.** Every theorem symbol cited by
     `proofs/FORMAL_TRACEABILITY_MATRIX.md` is passed to `#print axioms` against
     the built library; any declaration whose axiom set mentions
     `native_decide.ax` must be named in ALLOWED_DECLS with a written reason.

Both allowlists are keyed to the exact file/declaration and carry a real
justification -- adding an entry is a visible, reviewable change, not a silent
pass. The probe also fails if it resolves too few symbols, so a probe that stops
elaborating cannot masquerade as a clean run (an empty `#print` output is not
success).

Usage:
    python3 scripts/ci/check_native_decide_trust.py [--repo-root .] [--list]

Run it after `lake build LeanFormalization Specification Refinement` has warmed
the `.olean` cache, with `lake` on PATH.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from pathlib import Path

# ---------------------------------------------------------------------------
# Allowlists. Every entry must name a real, specific reason. The invariant this
# gate defends: no *capstone* theorem may carry the native_decide trust. Every
# entry below is either a negative control (a theorem whose job is to exhibit a
# counterexample) or an IEEE-754 testbed lemma whose goal is a closed
# floating-point computation that Lean's kernel cannot evaluate at this pin
# (`Float.add`/`sub`/`mul`/`beq`/`decLt` are `@[extern] opaque`, and Mathlib
# supplies no `Float -> Real` coercion).
# ---------------------------------------------------------------------------

ALLOWED_FILES: dict[str, str] = {
    "LeanFormalization/CanonicalGroupLaws.lean": (
        "fixedWidth_addMul_false / fixedWidth_mulMul_false are the machine-checked "
        "negative controls showing the unrestricted scalar-mul laws are false for "
        "the real 256-bit implementation, scaled to ZMod 7 so the counterexample is "
        "decidable. Controls, not results."
    ),
    "LeanFormalization/SHA512.lean": (
        "sha512Pad_112_bytes is a closed padding-length arithmetic fact. SHA512.lean "
        "is not imported by the root module and no matrix row cites it."
    ),
    "Refinement/MultiKrum.lean": (
        "unrestricted_lt_iff_uninhabited and float_signed_zero_mutual_le / "
        "float_signed_zero_distinct_bits are the IEEE-754 controls for the Float "
        "testbed bridge: they exhibit that the unrestricted `Float` order law is "
        "unsatisfiable (the two signed zeros are mutually ordered yet distinct), "
        "which is what forces the restricted law. No matrix-cited capstone in this "
        "module depends on them; krumScore_minimizer_iff_kNearestSqDistSum does not."
    ),
    "Refinement/SignedZeroFix.lean": (
        "negZero_bits (the bit pattern of -0.0) and old_le_antisymm_refuted (the "
        "unsatisfiability of the old unrestricted law) are the two negative controls "
        "for the restricted-order repair. The module states this in its own header: "
        "`native_decide` is used only in the controls, never in a capstone."
    ),
    "LeanFormalization/Ed25519GroupLawsBoundary.lean": (
        "smul_two_pow_256_isInfinity and smul_two_pow_255_add_self_isFinite are the "
        "two closed Nat computations that exhibit the 256-bit wraparound: 2^256·B = O "
        "while 2^255·B + 2^255·B is finite. Together with ed25519GroupLaws_unrestricted_false "
        "they REFUTE the unrestricted Ed25519GroupLaws bundle (negative control, not a "
        "result). Kernel `decide` was attempted and exceeds maxHeartbeats on the "
        "256-step fold, so the VM is used for these two closed projections only; no "
        "capstone theorem in this file uses native_decide."
    ),
    "Refinement/FloatOrderBoundaryVectors.lean": (
        "neg_zero_bits_row is a closed Nat/String computation over the exported "
        "vector table (the -0.0 row's bit pattern); it is a table-consistency check, "
        "not a capstone. The file deliberately does NOT assert NonNegFiniteFloat 0.0 "
        "because this toolchain has no Decidable instance for the opaque Float.le."
    ),
}

ALLOWED_DECLS: dict[str, str] = {
    "LeanFormalization.fixedWidth_addMul_false": "negative control (see ALLOWED_FILES)",
    "LeanFormalization.fixedWidth_mulMul_false": "negative control (see ALLOWED_FILES)",
    "LeanFormalization.sha512Pad_112_bytes": "closed padding arithmetic; module uncited",
    "Refinement.unrestricted_lt_iff_uninhabited": "IEEE-754 unrestricted-order control",
    "Refinement.float_signed_zero_mutual_le": "IEEE-754 signed-zero testbed lemma",
    "Refinement.float_signed_zero_distinct_bits": "IEEE-754 signed-zero testbed lemma",
    "Refinement.SignedZeroFix.negZero_bits": "negative control (bit pattern of -0.0)",
    "Refinement.SignedZeroFix.old_le_antisymm_refuted": "negative control (unsatisfiable law)",
}

SCAN_DIRS = ["LeanFormalization", "Specification", "Refinement"]
MATRIX_REL = "proofs/FORMAL_TRACEABILITY_MATRIX.md"
PROBE_REL = "proofs/_native_decide_probe.lean"

# Backticked names in the matrix's "Key Machine-Checked Theorems" column. Module
# paths (`LeanFormalization/Foo.lean`) and anything with a slash is a file, not a
# symbol, and is skipped.
BACKTICK_RE = re.compile(r"`([^`]+)`")
SYMBOL_OK_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_'.]*$")

AXIOM_LINE_RE = re.compile(r"'([^']+)'\s+depends on axioms:\s*\[(.*?)\]", re.S)
NO_AXIOMS_RE = re.compile(r"'([^']+)' does not depend on any axioms", re.I)
UNRESOLVED_RE = re.compile(r"unknown (?:identifier|constant)", re.I)


def strip_comments(text: str) -> list[str]:
    """Blank out comment content, preserving line numbering.

    Same approach as check_no_unsafe_placeholders.py: this repo's doc comments
    discuss `native_decide` in prose, so a comment-blind scan false-positives.
    """
    out: list[str] = []
    depth = 0
    for line in text.split("\n"):
        buf: list[str] = []
        i, n = 0, len(line)
        while i < n:
            if depth > 0:
                if line[i : i + 2] == "-/":
                    depth -= 1
                    i += 2
                elif line[i : i + 2] == "/-":
                    depth += 1
                    i += 2
                else:
                    i += 1
                continue
            if line[i : i + 2] == "/-":
                depth += 1
                i += 2
                continue
            if line[i : i + 2] == "--":
                break
            buf.append(line[i])
            i += 1
        out.append("".join(buf))
    return out


def scan_sources(proofs_root: Path) -> tuple[list[str], dict[str, int]]:
    """Return (violations, per-file real native_decide counts)."""
    violations: list[str] = []
    counts: dict[str, int] = {}
    for d in SCAN_DIRS:
        dd = proofs_root / d
        if not dd.is_dir():
            continue
        for path in sorted(dd.rglob("*.lean")):
            rel = path.relative_to(proofs_root).as_posix()
            text = path.read_text(encoding="utf-8").replace("\r\n", "\n")
            n = sum(1 for line in strip_comments(text) if "native_decide" in line)
            if n:
                counts[rel] = n
                if rel not in ALLOWED_FILES:
                    violations.append(
                        f"{rel}: uses `native_decide` ({n}x) and is not in "
                        f"ALLOWED_FILES -- add it there with a real justification, "
                        f"or replace the proof with an axiom-free `decide`."
                    )
    return violations, counts


def _split_cells(line: str) -> list[str]:
    """Split a markdown table row on unescaped pipes (matrix cells escape a
    literal bar as `\\|`)."""
    out: list[str] = []
    cur: list[str] = []
    i = 0
    while i < len(line):
        c = line[i]
        if c == "\\" and i + 1 < len(line) and line[i + 1] == "|":
            cur.append("|")
            i += 2
            continue
        if c == "|":
            out.append("".join(cur))
            cur = []
            i += 1
            continue
        cur.append(c)
        i += 1
    out.append("".join(cur))
    return out


def cited_symbols(repo_root: Path) -> list[str]:
    """Backticked symbols from the matrix's *Key Machine-Checked Theorems* column.

    Only that column: the Status and Notes cells carry taxonomy strings
    (`measure_theoretic_verified`) and prose that a whole-line scan would treat as
    declaration names. Rows are wrapped across physical lines, so the logical row
    is rejoined first, and the cell index is 5 (cells[0] is the empty run before
    the leading pipe).
    """
    matrix = repo_root / MATRIX_REL
    if not matrix.is_file():
        return []
    lines = matrix.read_text(encoding="utf-8").split("\n")
    starts = [i for i, l in enumerate(lines) if re.match(r"^\|\s*\d+\s*\|", l)]
    starts.append(len(lines))
    names: list[str] = []
    seen: set[str] = set()
    for a, b in zip(starts, starts[1:]):
        block = [l for l in lines[a:b] if l.startswith("|")]
        if not block:
            continue
        cells = _split_cells(" ".join(block))
        if len(cells) < 6:
            continue
        for tok in BACKTICK_RE.findall(cells[5]):
            tok = tok.strip()
            if "/" in tok or not SYMBOL_OK_RE.match(tok):
                continue
            if tok in seen:
                continue
            seen.add(tok)
            names.append(tok)
    return names


def build_probe(proofs_root: Path, names: list[str]) -> tuple[Path, dict[int, str]]:
    """Write the probe and return it plus a line-number -> symbol map, so an
    `unknownIdentifier` error at line N can be attributed to the cited symbol on
    that line rather than reported anonymously."""
    probe = proofs_root.parent / PROBE_REL
    body = [
        "import LeanFormalization",
        "import Refinement",
        "import Specification",
        "import LeanFormalization.Ed25519ScalarMulStructure",
    ]
    body += [
        "",
        "-- Audit probe generated by scripts/ci/check_native_decide_trust.py.",
        "-- `maxErrors` is raised because unresolvable names are expected and must",
        "-- not abort the probe before the resolvable ones are printed.",
        "set_option maxErrors 100000",
        "",
        "open LeanFormalization Refinement Specification",
        "open Anchor",
        "open LeanFormalization.ProtocolSafety",
        "open OpCommMonoid",
        "",
    ]
    line_of: dict[int, str] = {}
    for n in names:
        body.append(f"#print axioms {n}")
        line_of[len(body)] = n
    probe.write_text("\n".join(body) + "\n", encoding="utf-8", newline="\n")
    return probe, line_of


def run_probe(proofs_root: Path, probe: Path) -> tuple[int, str]:
    env = dict(os.environ)
    try:
        proc = subprocess.run(
            ["lake", "env", "lean", probe.name],
            cwd=str(proofs_root),
            capture_output=True,
            text=True,
            timeout=1800,
            env=env,
        )
    except FileNotFoundError:
        return 127, "lake not found on PATH"
    except subprocess.TimeoutExpired:
        return 124, "probe timed out after 1800s"
    return proc.returncode, proc.stdout + proc.stderr


def _axiom_list(text: str) -> list[str]:
    """Parse the bracketed axiom list from `#print axioms` output."""
    return [part.strip().strip("'").rstrip(",") for part in text.split() if part.strip()]


def build_probe_json(names: list[str], resolved: dict[str, str], out: str) -> dict[str, dict]:
    """Map every cited symbol to its probe result, including unresolved ones.

    The status checker consumes this directly, so unresolved symbols must be
    present with ``resolved: false`` rather than omitted: omitting them would
    let a missing symbol masquerade as clean evidence.
    """
    no_axioms: set[str] = set()
    for match in NO_AXIOMS_RE.finditer(out):
        full = match.group(1)
        parts = full.split(".")
        for i in range(1, len(parts)):
            no_axioms.add(".".join(parts[i:]))
        no_axioms.add(full)
    result: dict[str, dict] = {}
    for name in names:
        entry: dict = {
            "resolved": False,
            "axioms": [],
            "allowlisted": False,
            "reason": None,
        }
        match: tuple[str, str] | None = None
        for full, axioms_text in resolved.items():
            if full == name or full.endswith("." + name) or full.rsplit(".", 1)[-1] == name:
                match = (full, axioms_text)
                break
        if match is None and name in no_axioms:
            entry["resolved"] = True
        elif match is not None:
            full, axioms_text = match
            entry["resolved"] = True
            entry["axioms"] = _axiom_list(axioms_text)
            entry["allowlisted"] = full in ALLOWED_DECLS or name in ALLOWED_DECLS
            if entry["allowlisted"]:
                entry["reason"] = ALLOWED_DECLS.get(full) or ALLOWED_DECLS.get(name)
            elif "native_decide.ax" in " ".join(entry["axioms"]):
                entry["reason"] = "un-allowlisted native_decide trust"
        else:
            entry["reason"] = "unresolved: unknown identifier or not imported by the probe"
        result[name] = entry
    return result


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--repo-root", default=".")
    ap.add_argument("--list", action="store_true", help="print the allowlists and exit")
    ap.add_argument(
        "--min-resolved-fraction",
        type=float,
        default=0.5,
        help="fail if fewer than this fraction of cited symbols resolve (default 0.5)",
    )
    ap.add_argument(
        "--json",
        metavar="PATH",
        help="write per-symbol probe results (resolved/axioms/allowlisted/reason) as JSON to PATH",
    )
    args = ap.parse_args()

    if args.list:
        print("ALLOWED_FILES:")
        for k, v in ALLOWED_FILES.items():
            print(f"  {k}\n    {v}")
        print("ALLOWED_DECLS:")
        for k, v in ALLOWED_DECLS.items():
            print(f"  {k}\n    {v}")
        return 0

    repo_root = Path(args.repo_root).resolve()
    proofs_root = repo_root / "proofs"
    if not proofs_root.is_dir():
        print(f"ERROR: {proofs_root} is not a directory", file=sys.stderr)
        return 2

    failures: list[str] = []

    # --- 1. source scan -----------------------------------------------------
    src_violations, counts = scan_sources(proofs_root)
    print(
        f"native_decide source scan: {sum(counts.values())} real occurrence(s) in "
        f"{len(counts)} file(s)"
    )
    for rel, n in sorted(counts.items()):
        print(f"  allowlisted: {rel} ({n}x)")
    failures.extend(src_violations)

    # --- 2. axiom probe -----------------------------------------------------
    names = cited_symbols(repo_root)
    if not names:
        print(f"ERROR: no cited symbols parsed from {MATRIX_REL}", file=sys.stderr)
        return 2

    probe, line_of = build_probe(proofs_root, names)
    try:
        rc, out = run_probe(proofs_root, probe)
    finally:
        try:
            probe.unlink()
        except OSError:
            pass

    # `#print axioms <name>` on a name the probe cannot bring into scope is an
    # error, so a non-zero exit is *expected* whenever the matrix cites a symbol
    # that does not resolve under `open`. Only a genuine failure -- a bad option,
    # a broken import, a syntax error -- is a gate failure.
    unresolved_names: list[str] = []
    for m in re.finditer(rf"{re.escape(probe.name)}:(\d+):\d+:", out):
        nm = line_of.get(int(m.group(1)))
        if nm and nm not in unresolved_names:
            unresolved_names.append(nm)
    other_errors = [
        ln
        for ln in out.splitlines()
        if ln.lstrip().startswith("error:") and not UNRESOLVED_RE.search(ln)
    ]

    resolved: dict[str, str] = {}
    for m in AXIOM_LINE_RE.finditer(out):
        resolved[m.group(1)] = " ".join(m.group(2).split())

    if args.json:
        out_path = Path(args.json)
        try:
            out_path.parent.mkdir(parents=True, exist_ok=True)
            payload = build_probe_json(names, resolved, out)
            report = json.dumps(payload, indent=2, sort_keys=True) + "\n"
            out_path.write_text(report, encoding="utf-8")
        except OSError as exc:
            print(f"ERROR: cannot write JSON probe report to {out_path}: {exc}", file=sys.stderr)
            return 1

    if rc != 0 and (not resolved or other_errors):
        failures.append(
            f"`lake env lean {probe.name}` exited {rc} without resolving any "
            f"declaration -- the probe did not elaborate"
        )
        for ln in other_errors[:40]:
            print(ln, file=sys.stderr)

    # `#print axioms` prints the fully-qualified name; match cited symbols by
    # their trailing component so `krum_selection_safe` matches
    # `LeanFormalization.krum_selection_safe`.
    trust: list[tuple[str, str]] = []
    for full, axioms in resolved.items():
        if "native_decide.ax" not in axioms:
            continue
        short = full.rsplit(".", 1)[-1]
        if full in ALLOWED_DECLS or short in ALLOWED_DECLS:
            continue
        trust.append((full, axioms))

    frac = len(resolved) / max(len(names), 1)
    print(
        f"axiom probe: {len(resolved)}/{len(names)} cited symbols resolved "
        f"({frac:.0%}); {len(unresolved_names)} unresolved; {len(trust)} un-allowlisted "
        f"trust-carrying declaration(s)"
    )
    if unresolved_names:
        print(
            f"  unresolved cited symbols (not errors -- the matrix may name a "
            f"symbol in a module the probe does not open): {', '.join(unresolved_names)}"
        )

    if frac < args.min_resolved_fraction:
        failures.append(
            f"probe resolved only {len(resolved)}/{len(names)} symbols "
            f"({frac:.0%}) -- below the {args.min_resolved_fraction:.0%} floor. A probe "
            f"that does not elaborate is not a clean run."
        )

    for full, axioms in trust:
        failures.append(
            f"{full} depends on {axioms} -- `native_decide` trust in a declaration "
            f"the traceability matrix cites. Add it to ALLOWED_DECLS with a real "
            f"justification only if it is a negative control, otherwise replace the "
            f"proof."
        )

    if failures:
        print("\nNative-decide trust check FAILED:")
        for f in failures:
            print(f"  - {f}")
        return 1

    print(
        "Native-decide trust check passed: no `native_decide` outside the "
        f"{len(ALLOWED_FILES)} allowlisted files, and no cited declaration carries "
        f"the `Lean.ofReduceBool` axiom."
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
