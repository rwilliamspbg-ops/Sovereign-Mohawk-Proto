import LeanFormalization.Anchor.Vectors

/-- CLI entry point: emit the version-1 conformance corpus to stdout. -/
def main : IO Unit :=
  Anchor.Vectors.main
