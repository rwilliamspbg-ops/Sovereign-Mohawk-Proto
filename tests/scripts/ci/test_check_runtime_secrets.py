#!/usr/bin/env python3
"""Regression tests for scripts/ci/check_runtime_secrets.py.

The gate exists because `Full Validation Scheduled Deep` failed on 2026-12-28
(F4 / issue #795) at `make golden-path-e2e` and `make forensics-rehearsal`:
`docker compose up` needs every `secrets: file: ./runtime-secrets/...` to exist
and needs runtime-secrets/ writable by the non-root runtime-secrets-init (uid
10001), and the two stack-starting scripts those targets run each carried a
pre-PT-GRAFANA-01 inline copy of the provisioning that provided neither.

Every assertion is exercised against a synthetic tree as well as the real one,
so a rule that stops biting is caught rather than trusted.
"""

from __future__ import annotations

import importlib.util
import os
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_runtime_secrets.py"

HELPER_OK = """#!/usr/bin/env bash
set -euo pipefail
base="${1:-runtime-secrets}"
mkdir -p "$base"
hex_token() { printf 'x'; }
if [ ! -s "$base/mohawk_api_token" ]; then
  hex_token 24 > "$base/mohawk_api_token"
fi
if [ ! -s "$base/grafana_admin_password" ]; then
  printf 'p' > "$base/grafana_admin_password"
fi
"""

STACK_OK = """#!/usr/bin/env bash
set -euo pipefail
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
bash "$ROOT_DIR/scripts/ensure_runtime_secrets.sh"
docker compose up -d
"""

STACK_BAD = """#!/usr/bin/env bash
set -euo pipefail
mkdir -p runtime-secrets
docker compose up -d
"""

MAKEFILE = """golden-path-e2e:
\t@bash scripts/stack_ok.sh

forensics-rehearsal:
\t@set -e; \\
\tcleanup() { ./scripts/stack_ok.sh --down >/dev/null 2>&1 || true; }; \\
\ttrap cleanup EXIT; \\
\t$(MAKE) forensics-drill

forensics-drill:
\t@./scripts/stack_bad.sh --no-build

unrelated-target:
\t@bash scripts/stack_bad.sh
"""

SUITE = """def profile_commands(profile):
    fast = ["make verify"]
    deep = fast + ["make golden-path-e2e", "make forensics-rehearsal"]
    return deep if profile == "deep" else fast
"""

COMPOSE = """services:
  grafana:
    image: grafana/grafana:latest
secrets:
  grafana_admin_password:
    file: ./runtime-secrets/grafana_admin_password
"""


def load_module():
    spec = importlib.util.spec_from_file_location("check_runtime_secrets", SCRIPT)
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {SCRIPT}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def with_synthetic(compose: str | None, helper: str, makefile: str, suite: str, scripts: dict):
    """Run check() against a synthetic tree."""
    module = load_module()
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        (root / "scripts").mkdir()
        (root / "tests" / "scripts" / "python").mkdir(parents=True)
        for name, body in scripts.items():
            path = root / "scripts" / name
            path.write_text(body, encoding="utf-8")
        (root / "scripts" / "ensure_runtime_secrets.sh").write_text(helper, encoding="utf-8")
        (root / "Makefile").write_text(makefile, encoding="utf-8")
        (root / "tests" / "scripts" / "python" / "run_full_validation_suite.py").write_text(
            suite, encoding="utf-8"
        )
        if compose is not None:
            (root / "docker-compose.yml").write_text(compose, encoding="utf-8")
        module.ROOT = root
        module.HELPER = root / "scripts" / "ensure_runtime_secrets.sh"
        module.MAKEFILE = root / "Makefile"
        module.SUITE = root / "tests" / "scripts" / "python" / "run_full_validation_suite.py"
        return module.check(), module


def test_real_repo_passes() -> None:
    module = load_module()
    original = os.getcwd()
    os.chdir(REPO_ROOT)
    try:
        problems = module.check()
        required = module.compose_secret_files()
        provided = module.helper_secret_files()
        targets = module.suite_targets()
        stack_scripts, visited = module.validated_stack_scripts()
    finally:
        os.chdir(original)
    check(problems == [], f"the real tree satisfies the preconditions (got {problems})")
    check(required, f"the real compose files declare secrets ({sorted(required)})")
    check(
        provided
        == {
            "mohawk_api_token",
            "grafana_admin_password",
            "grafana_api_token",
            "mohawk_tpm_ca_cert.pem",
            "mohawk_tpm_ca_key.pem",
        },
        f"the helper's created-file set parses exactly (got {sorted(provided)})",
    )
    check(len(targets) >= 10, f"the suite's make targets parse ({len(targets)} targets)")
    check(
        [module.rel(p) for p in stack_scripts]
        == [
            "scripts/golden_path_e2e.sh",
            "scripts/launch_sandbox.sh",
            "scripts/quantum_kex_rotation_drill.sh",
        ],
        f"exactly the validated stack-starting scripts are checked ({[module.rel(p) for p in stack_scripts]})",
    )
    check(
        "forensics-drill" in visited,
        f"the recursive $(MAKE) hop is followed (visited {sorted(visited)})",
    )


def test_missing_compose_secret_in_helper_is_flagged() -> None:
    helper_without_grafana = HELPER_OK.replace(
        'if [ ! -s "$base/grafana_admin_password" ]; then\n'
        "  printf 'p' > \"$base/grafana_admin_password\"\n"
        "fi\n",
        "",
    )
    problems, _ = with_synthetic(
        COMPOSE, helper_without_grafana, MAKEFILE, SUITE, {"stack_ok.sh": STACK_OK}
    )
    check(
        len(problems) == 1 and "does not create ['grafana_admin_password']" in problems[0],
        f"a compose secret the helper never creates is a problem (got {problems})",
    )


def test_new_compose_secret_needs_a_helper_update() -> None:
    compose = COMPOSE + "  ops_token:\n    file: ./runtime-secrets/ops_token\n"
    problems, _ = with_synthetic(compose, HELPER_OK, MAKEFILE, SUITE, {"stack_ok.sh": STACK_OK})
    check(
        len(problems) == 1 and "ops_token" in problems[0],
        f"a newly declared compose secret is caught (got {problems})",
    )


def test_vacuous_compose_set_is_flagged() -> None:
    problems, _ = with_synthetic(
        "services:\n  grafana:\n    image: grafana/grafana:latest\n",
        HELPER_OK,
        MAKEFILE,
        SUITE,
        {"stack_ok.sh": STACK_OK},
    )
    check(
        any("vacuous" in p for p in problems),
        f"a compose set with no runtime-secrets file is flagged, not silently green "
        f"(got {problems})",
    )


def test_stack_script_without_helper_is_flagged() -> None:
    problems, _ = with_synthetic(
        COMPOSE,
        HELPER_OK,
        MAKEFILE,
        SUITE,
        {"stack_ok.sh": STACK_OK, "stack_bad.sh": STACK_BAD},
    )
    check(
        len(problems) == 1
        and "stack_bad.sh" in problems[0]
        and "ensure_runtime_secrets.sh" in problems[0],
        f"a validated stack script that rolls its own provisioning is flagged " f"(got {problems})",
    )


def test_unvalidated_script_is_not_required_to_call_the_helper() -> None:
    """Only scripts reachable from the validation suite's targets are in scope."""
    makefile = MAKEFILE.replace("\t@./scripts/stack_bad.sh --no-build\n", "")
    problems, _ = with_synthetic(
        COMPOSE,
        HELPER_OK,
        makefile,
        SUITE,
        {"stack_ok.sh": STACK_OK, "stack_bad.sh": STACK_BAD},
    )
    check(
        problems == [],
        f"a stack script no validated target reaches is out of scope (got {problems})",
    )


def test_no_validated_stack_script_is_flagged_as_vacuous() -> None:
    problems, _ = with_synthetic(
        COMPOSE,
        HELPER_OK,
        "golden-path-e2e:\n\t@echo nothing to do\n",
        SUITE,
        {"stack_ok.sh": STACK_OK},
    )
    check(
        any("vacuous" in p for p in problems),
        f"a target set that reaches no stack script is flagged (got {problems})",
    )


def main() -> int:
    failures: list[str] = []
    tests = [
        test_real_repo_passes,
        test_missing_compose_secret_in_helper_is_flagged,
        test_new_compose_secret_needs_a_helper_update,
        test_vacuous_compose_set_is_flagged,
        test_stack_script_without_helper_is_flagged,
        test_unvalidated_script_is_not_required_to_call_the_helper,
        test_no_validated_stack_script_is_flagged_as_vacuous,
    ]
    for test in tests:
        print(f"{test.__name__}:")
        try:
            test()
        except SystemExit as exc:  # check() raises SystemExit on failure
            failures.append(f"{test.__name__}: {exc}")
    if failures:
        print("\nFAILURES:")
        for failure in failures:
            print(f"- {failure}")
        return 1
    print(f"\nall {len(tests)} runtime-secret precondition tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
