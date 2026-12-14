import Mathlib
import LeanFormalization.GaussianMechanism

/-! Re-executable bridge: the Gaussian mechanism RDP pins, as exact rationals.

Matrix row 50 (`LeanFormalization/GaussianMechanism.lean`) proves
`D_alpha(M(x) || M(x')) <= alpha * Delta^2 / (2 * sigma^2)` for adjacent inputs.
`internal/dpmechanism` implements the mechanism in Go. This bridge evaluates the
Lean expression on the pinned rows so `run.sh` can diff it against the Go output.

Every value here is an exact rational; nothing is a float.
-/

namespace DpMechanismBridge

/-- The Lean-side RDP expression for the mechanism bound. -/
def leanRDP (sensitivity sigma alpha : ℚ) : ℚ :=
  alpha * sensitivity ^ 2 / (2 * sigma ^ 2)

/-- The Lean-side noise multiplier, `sigma / Delta`. -/
def leanNoiseMultiplier (sensitivity sigma : ℚ) : ℚ :=
  sigma / sensitivity

/-- The pinned rows: `(sensitivity, sigma, alpha)`. -/
def leanRows : List (ℚ × ℚ × ℚ) :=
  [(1, 1, 10), (3, 2, 2), (2, 4, 4), (1, 2, 8)]

/-- One line per row, in the format `run.sh` diffs. -/
def render (sensitivity sigma alpha : ℚ) : String :=
  "sensitivity=" ++ toString sensitivity ++ " sigma=" ++ toString sigma ++
  " alpha=" ++ toString alpha ++ " rdp=" ++ toString (leanRDP sensitivity sigma alpha) ++
  " noise_multiplier=" ++ toString (leanNoiseMultiplier sensitivity sigma)

end DpMechanismBridge

open DpMechanismBridge in
#eval (leanRows.map fun r => render r.1 r.2.1 r.2.2).forM IO.println
