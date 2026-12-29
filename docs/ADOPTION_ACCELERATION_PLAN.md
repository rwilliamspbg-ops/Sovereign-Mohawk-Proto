# Adoption Acceleration Plan (30/60/90)

This plan translates Sovereign-Mohawk's technical edge into measurable ecosystem adoption.

## North-Star Outcome

Make Sovereign-Mohawk the default high-assurance federated learning protocol for regulated, high-stakes deployments.

## Strategic Positioning

- Developer experience comparable to Flower.
- Scope-labelled Lean formalization (axiom-free, sorry-free apart from eleven `native_decide`/`Lean.ofReduceBool` declarations (all negative controls or IEEE-754 testbed lemmas; see [Claim Boundary v1 §4](CLAIM_BOUNDARY_V1.md))) with an explicit
  statement of what each claim does and does not cover.
- Production-ready deployment defaults for cloud, edge, and sovereign infrastructure.

## Pillar 1: Usability and Onboarding First

### 30-Day Deliverables

- Promote a 5-minute quickstart to the top of the repo and GitHub Pages landing page.
- Make Flower-compatible quickstart the primary onboarding path.
- Publish a simulator-first local workflow that scales to high virtual-node counts for laptop testing.
- Add one-command local stack launch guidance and harden default operator path.

### 60-Day Deliverables

- Add `make deploy-to-kind` with baseline observability dashboard import.
- Add a one-click cloud bootstrap template (AWS/GCP reference path).
- Publish migration checklist: Flower to Sovereign-Mohawk in under 30 minutes.

### 90-Day Deliverables

- Publish reference deployment blueprints for regulated environments.
- Provide SRE runbook templates for chaos drills and incident response.

## Pillar 2: Documentation and Migration Content

### 30-Day Deliverables

- Expand docs hub with tutorial lanes:
  - PyTorch starter.
  - Flower migration lane.
  - Privacy and proof validation lane.
- Add side-by-side capability matrix against common FL alternatives.
- Add use-case gallery shells for healthcare, IoT, and finance profiles.

### 60-Day Deliverables

- Add reproducible tutorial notebooks and copy-paste CLI workflows.
- Add short walkthrough videos embedded in docs pages.

### 90-Day Deliverables

- Publish role-based learning tracks (ML engineer, platform engineer, security reviewer).

## Pillar 3: Public Reproducibility and Credibility

### 30-Day Deliverables

- Add a single "Benchmarks and Reproducibility" entrypoint in docs and README.
- Ensure benchmark scripts can run with a documented minimum profile.
- Publish artifacts index links for claim verification.

### 60-Day Deliverables

- Run a public large-scale benchmark campaign with chaos scenarios.
- Publish methodology and raw result archives with replay instructions.

### 90-Day Deliverables

- Publish third-party security review summary and remediation status.
- Publish external paper/workshop submissions and reproducibility package.

## KPI Dashboard

Track weekly:

- GitHub stars and forks.
- Weekly active contributors and external PRs merged.
- Time-to-first-success for new users (target: under 5 minutes).
- Quickstart completion rate.
- Number of reproducible benchmark runs by external users.
- Number of production-like deployments (self-reported or partner-verified).

## Execution Cadence

- Weekly adoption standup with owner per deliverable.
- Bi-weekly docs/content release train.
- Monthly public benchmark and trust report update.

## Immediate Workstream (This Branch)

- README hero and first-run path rewritten for onboarding-first positioning.
- GitHub Pages hero updated to emphasize under-5-minute start.
- This adoption plan added as a tracked execution artifact.