# SPEC-00: Axora — Founding Specification (MVP)

**Status:** Draft 0.3 (Aligned with DESIGN-01 Draft 0.3)  
**Target Location:** `/home/hadnu/workspace/portfolio/GRC/axora`  
**Language:** UK English (code, CLI, schemas, documentation, reports)  
**Initial Scope:** ISO/IEC 27001:2022 Annex A (93 controls) across Methodology Stages 2, 3, and 4

---

## 1. Purpose and Intended Role

**Axora** is a CLI-first, Git-friendly compliance and risk assessment instrument built for cybersecurity and ISO/IEC 27001 consultants.

Axora **organises and substantiates** a compliance assessment rather than claiming to "calculate" compliance. It must always be able to state **"insufficient information to conclude"** rather than fabricating high coverage percentages from weak, unverified, or incomplete data.

Axora does **not** replace the consultant, automate legal compliance claims, or act as a CI/CD vulnerability release gate. Its role is to support the consultant in:

1. **Organising and validating** Stage 2 assessment inputs (assets, controls, and evidence).
2. **Analysing** Stage 3 gaps against ISO/IEC 27001:2022 Annex A using human-validated mappings, direct gap assessments, explicit findings, and ordinal risk analysis.
3. **Structuring** Stage 4 treatment decisions, Statement of Applicability (SoA) baselines, and human-steered compliance roadmaps.
4. **Preserving accountability by design**, making omissions, unverified self-declarations, stale evidence, and unjustified removals explicitly visible.

---

## 2. Founding Design Principles

### P1 — Strict Separation Between Automation and Professional Judgement
- Automated matching may only produce **suggested** mappings (`suggested`) with a transparent explanation (`provenance`: data source and rule applied).
- An automated suggestion **must never** be counted as confirmed coverage.
- Only mappings explicitly reviewed and confirmed by a human reviewer (or explicitly declared by control ID) contribute to coverage.

### P2 — Per-Control Integrity and Explicit Control Aggregation
- Each `ExistingControl` is evaluated individually across its **factual state** without implicit cross-control attribute mixing:
  - **Documented** (policy/procedure exists, where required by the control's criteria)
  - **Implemented** (operational practice is active)
  - **Evidenced** (concrete evidence exists and meets freshness/adequacy criteria)
  - **Verified** (corroborated by the consultant/auditor, not merely self-declared)
- **Assessment criteria** are configurable per control or control type (not every Annex A control requires a standalone policy, and evidence age alone does not determine validity).
- An Annex A control reaches `covered` only when either:
  1. **At least one single** confirmed `ExistingControl` satisfies all applicable criteria simultaneously; **or**
  2. An **explicitly confirmed group of complementary controls** (with defined ownership, required member roles, and joint acceptance criteria) satisfies all criteria together. If any member is retired or loses evidence sufficiency, the group degrades automatically.
- Where no `ExistingControl` exists to map, the consultant may record an explicit **direct assessment** against the Annex A control (with observation, author, validity window, and optional corroborating evidence) to confirm `gap` or `partial` without fabricating a control record.

### P3 — Orthogonal Governance & Assessment Dimensions
Axora strictly separates five independent concepts so they are never conflated:
1. **SoA Applicability Decision:** `unassessed` (working state; blocks SoA completion) | `applicable` | `excluded` (requires mandatory justification, approver, and date). The 93-control Annex A catalogue remains complete and immutable.
2. **Applicability Decision Confidence:** tracks whether an exclusion rationale is only internally approved or independently verified.
3. **Control Implementation Status:** `covered` | `partial` | `gap` | `unassessed` | `not_applicable` (when validly excluded).
4. **Assessment Confidence:** `verified` | `self_declared` | `observation_only` | `insufficient` | `not_applicable`.
5. **Effective Risk Disposition:** reflects real-world treatment execution rather than administrative approval alone—distinguishing `open`, `in_progress` (planned or unverified), `mitigated`, `transferred`, `avoided`, `accepted`, `mixed_resolved`, and `none`.

> **Critical Rules:**
> - Formal risk acceptance (`accepted`) records management's decision on a risk and **never** converts a control `gap` or `partial` into `covered`.
> - An approved treatment plan **never** implies `mitigated`, `transferred`, or `avoided` until operational implementation (and effectiveness validation where applicable) is recorded.

### P4 — Traceability and Accountability by Design
> *"Accountability cannot depend on the good faith of the audited entity."*

Adapted selectively from **3CP** (*Mandatory Event Anchoring* and *Epistemic Preservation*) without heavy BFT, gRPC, Sparse Merkle Trees, or post-quantum cryptography:

1. **Closed-World Mandate Check:** All 93 Annex A controls remain in scope. Any control missing an SoA decision, confirmed mapping/group, or active direct assessment defaults to `unassessed` (explicit omission).
2. **Invalidity of Unjustified or Ownerless Artefacts:** An SoA `excluded` decision lacking `justification`, `approved_by`, or `reviewed_at` is rejected (`unjustified_exclusion`). Any `Risk` or `TreatmentDecision` without an `owner` raises an `accountability_gap`.
3. **Epistemic Separation (`self_declared` vs `observation_only` vs `verified`):** Entity-supplied claims default to `self_declared`; consultant observations without independent evidence are `observation_only`. Neither can produce `covered`.
4. **Persistent Lifecycle History & Integrity:** Lifecycle transitions require `{ reason, actor, date }` and must persist even if the entity is removed from its primary workspace file. Temporal comparisons detect silent removals, tampering/removal of lifecycle transition records, and reuse of previously closed identifiers.
5. **Tamper-Evident Local Audit Ledger:** Lifecycle, decision, and assessment events are recorded in a canonically serialised, SHA-256 hash-chained local ledger, with exportable external checkpoints to detect tail truncation. **Security limits are explicitly documented:** a local ledger detects post-hoc edits only if the chain or checkpoint is preserved, cannot prevent full-chain rewriting by an attacker with filesystem write access, and does not cryptographically authenticate `actor` or prove data truthfulness.

### P5 — Scope Honesty and Explainable Provenance
- **Scope Limitation Disclosure:** Every assessment report must prominently carry the title `ISO/IEC 27001:2022 Annex A — Control Assessment` and state that it covers **Annex A only** (excluding ISO/IEC 27001:2022 Clauses 4–10) and therefore does **not** establish overall ISMS conformity or certification readiness.
- **Explicit Metrics & Denominators:** Reports must never display misleading headline scores such as `"ISO 27001 Compliance: X%"`; all indicators must state explicit counts and denominators.
- **Catalogue IP Boundary:** The embedded Annex A catalogue is versioned and stores only control IDs, reference titles, and Axora's own metadata—never copyrighted ISO standard text.
- **Provenance:** Every automated suggestion, classification, risk aggregation, or priority suggestion must expose the source inputs and rule that produced it.

---

## 3. Workspace Concept (Git-Versionable Inputs vs Engine Outputs)

A client engagement separates **consultant-authored inputs** (YAML files versioned in Git) from **engine-generated historical artefacts** (under `.axora/`):
- **Consultant-authored inputs:** organisation context & risk matrix (`axora.yaml`), assets (`assets.yaml`), existing controls & evidences (`controls.yaml`), control-to-Annex-A mappings (`mappings.yaml`), explicit complementary control groups (`bundles.yaml`), direct Annex A gap/partial assessments (`assessments.yaml`), Statement of Applicability (`soa.yaml`), organisational risks (`risks.yaml`), Stage 4 treatment decisions (`treatments.yaml`), and persistent lifecycle transition records (`tombstones.yaml`).
- **Engine-generated artefacts (`.axora/`):** historical assessment run records (`runs/`), latest finding register (`findings.json`), comparison snapshot (`snapshot.json`), and tamper-evident audit ledger (`ledger.jsonl`).

---

## 4. Core Domain Requirements

### 4.1 Lifecycle Transitions & Persistence
Mutable entities (`Asset`, `ExistingControl`, explicit control groups, `Risk`, `DirectAssessment`) track lifecycle state and require `{ reason, actor, transitioned_at }` on any non-initial transition:
- **Asset:** `active` → `retired | superseded | out_of_scope`
- **ExistingControl / Complementary Group:** `active` → `retired | superseded`
- **DirectAssessment:** `active` → `superseded | revoked` (preserving prior records and supporting conflict resolution without deleting history)
- **Risk:** `open` → `closed` *(risk acceptance is governed exclusively via `TreatmentDecision`, not `Risk.lifecycle_status`)*
- **SoAEntry:** `unassessed` → `applicable | excluded` (and `applicable ↔ excluded` with re-approval)

### 4.2 Risk & Treatment Governance
- **Ordinal Risk Matrix (`axora.yaml` & `risks.yaml`):** Evaluates `likelihood (1..5) × impact (1..5)` as an ordinal classification (`1..25`) with interpretable criteria, optional multi-dimension impact breakdown (`confidentiality`, `integrity`, `availability`, `legal`, `operational`), explicit M:N links to controls (without automatic risk reduction), `rationale`, `approved_by`, and `reviewed_at`. Inherent and residual scores are always derived consistently from likelihood and impact.
- **Treatment Decisions (`treatments.yaml`):** Each decision tracks **approval status** (`draft | pending_approval | approved | superseded | revoked`), **implementation status** (`not_started | in_progress | implemented | not_applicable`), and **effectiveness status** (`unassessed | effective | partially_effective | ineffective`) separately, alongside `owner`, `resources`, `target_date`, `dependencies`, `expected_evidence`, `success_criteria`, residual risk inputs, and optional consultant priority overrides with justification.
- **Effective Disposition Conditions:**
  - `mitigated` requires approved decision, completed implementation, and verified effectiveness.
  - `transferred` requires approved decision, active transfer mechanism implemented, and no blocking pending obligations.
  - `avoided` requires approved decision and actual elimination of the risk-bearing activity or exposure.
  - `accepted` requires formal approval by an authorised owner, written justification, alignment with `risk_appetite_max` (or executive exception approval), and an active (non-expired) review window.
- **Conservative Aggregation:** When multiple risks or active treatment decisions link to one finding, unresolved (`open`) or incomplete (`in_progress`) risks always take precedence so they are never hidden by other approved decisions.

### 4.3 Iterative Assessment Runs & Findings
- Every execution of `assess` creates an immutable historical run record identifying timestamp, declared actor, input workspace hash, catalogue version, schema version, and engine version.
- Each run produces explicit `ComplianceFinding` records linking `Annex A Requirement → Risk → ComplianceFinding → Control / Group / DirectAssessment → Treatment → Evidence`.

---

## 5. Functional Requirements (MVP)

| ID | Requirement | Description |
|---|---|---|
| **FR-01** | Workspace initialisation (`init`) | Initialise a client workspace with clean YAML templates and an `unassessed` 93-control `soa.yaml` skeleton. |
| **FR-02** | Strict validation (`validate`) | Validate YAML schemas (`KnownFields(true)`), value ranges, derived-score consistency, lifecycle transitions, closed-ID non-reuse, referential integrity, and accountability rules. |
| **FR-03** | Mapping suggestions (`suggest`) | Generate candidate control-to-Annex-A mappings (`suggested`) using specific Annex A metadata (no catch-all tokens). Never overwrite human `confirmed` or `rejected` decisions. |
| **FR-04** | Iterative assessment (`assess`) | Evaluate all 93 Annex A controls (supporting single controls, explicit groups, and direct assessments), persist an historical run record and findings, compare snapshots/tombstones, append to the ledger, and emit reports. |
| **FR-05** | Separated multi-format reporting | Export distinct **Assessment**, **Risk**, **SoA**, and **Roadmap** outputs in `markdown`, `json`, and `csv` with explicit denominators, provenance, and clear separation of control state, confidence, and risk disposition. |
| **FR-06** | Treatment roadmap (`roadmap`) | Generate Stage 4 treatment roadmap joining findings, risks, and treatment decisions (approval, implementation, effectiveness), supporting consultant priority overrides with justification without altering assessment findings. |
| **FR-07** | Statement of Applicability (`soa`) | Generate 93-control SoA highlighting `incomplete` status if any entry remains `unassessed`, and keeping exclusion approval distinct from independent verification. |
| **FR-08** | Audit ledger (`ledger`) | Maintain a tamper-evident SHA-256 JSONL ledger of assessment and governance events; support `verify` (full chain check) and `checkpoint` (external hash export/verification for truncation detection). |
| **FR-09** | Formal assessment semantics | Enforce deterministic 2-stage classification (`covered`, `partial`, `gap`, `unassessed`, `not_applicable`) and confidence assignment. Unsupported implementation claims (absent evidence) or unresolved conflicts (`DirectAssessment` vs confirmed mapping) resolve to `unassessed` (`insufficient`), never `covered` or `partial`. |
| **FR-10** | Finding & run traceability | Persist versioned historical assessment runs and `ComplianceFinding` records linking Annex A controls, evidence, risks, and treatments. |
| **FR-11** | Risk acceptance & treatment governance | Enforce separation of approval, execution, and effectiveness; record risk acceptances without ever turning a `gap` or `partial` into `covered`. |
| **FR-12** | Lifecycle & omission comparison | Compare workspace state against prior snapshots and persistent lifecycle transition records to detect silent removals, tombstone tampering/removal, and closed-ID reuse. |
| **FR-13** | Scope limitation disclosure | Prominently disclose in CLI outputs and reports that the assessment covers **Annex A only** (excluding Clauses 4–10) and does not establish overall ISMS conformity. |

---

## 6. Non-Functional Requirements

- **NFR-01 Determinism:** Identical workspace inputs produce identical findings, risk aggregations, roadmap order, and report outputs (excluding explicit run/ledger timestamps and run IDs).
- **NFR-02 Zero Silent Failures:** Unknown YAML fields, broken references, closed-ID reuse, or invalid lifecycle transitions fail with exit code `2` before persisting an assessment run.
- **NFR-03 Offline-First & Portable:** Single static Go binary with versioned embedded Annex A reference catalogue; zero network dependencies.
- **NFR-04 Unambiguous Exit Codes & `--strict` Contract:**
  - `0`: success (in normal mode, persists assessment run and reports any accountability gaps or omissions).
  - `2`: structural, schema, or referential integrity error (aborts `assess` before persisting).
  - `3`: `--strict` mode failure — `assess` still evaluates, persists the run/snapshot/ledger to preserve the omission audit trail, prints the report, and exits `3` if any accountability gap, omission (`unassessed`), incomplete SoA, or lifecycle tampering/silent removal is detected.
  - `4`: audit ledger integrity or external checkpoint mismatch.

---

## 7. Explicit Non-Goals (Out of Scope for MVP)

- ISO/IEC 27001:2022 Clauses 4–10 (Phase 2; catalogue interface will accommodate clauses cleanly).
- Multi-framework catalogues (NIS2, DORA, GDPR, CRA — deferred until Annex A workflow is proven).
- CVE/EPSS/SBOM scanning and CI/CD release gating.
- Post-quantum cryptography, BFT consensus, gRPC transport, Sparse Merkle Trees, databases, or web UI.

---

## 8. MVP Acceptance Criteria

Before the MVP is considered functionally complete, automated acceptance tests must pass against:
1. **The 20 core semantic & accountability scenarios** defined in [DESIGN-01 §8](./DESIGN-01-architecture.md#8-conceptual-acceptance-tests-t01t20) (covering silent removals, legitimate lifecycle transitions, tombstone tampering/removal, closed-ID reuse, `DirectAssessment` gaps, assessment conflicts, absent vs self-declared/stale evidence, explicit group degradation, approved-but-unimplemented treatments, conservative risk aggregation, risk acceptance preserving control `gap`, exclusion verification separation, `--strict` persistence + exit `3`, deterministic historical runs, and ledger truncation detection).
2. **The 8-finding software company benchmark** (~80 employees, cloud SaaS, inconsistent access reviews, incomplete remediation verification, outdated backup restoration tests, irregular supplier reviews, inconsistent SDLC evidence, untested IR playbook, unmeasured training, unclear risk ownership), ensuring all material gaps, unverified claims, stale evidence, and missing owners are surfaced rather than masked.

---

## 9. Recommended Implementation Sequence (Post-Freeze)

1. **Domain Foundation:** `init`, YAML schemas, versioned 93-control Annex A catalogue, structural & referential validation (`validate`).
2. **Assessment Integrity:** Control factual state, `self_declared` vs `observation_only` vs `verified`, `DirectAssessment` lifecycle, 2-stage classification & confidence matrix.
3. **Gap Analysis & Runs:** `suggest`, curated `mappings.yaml`, explicit control groups, `AssessmentRun` & `ComplianceFinding` persistence.
4. **SoA & Risk Governance:** SoA applicability & confidence, ordinal 5×5 multi-dimension risk register, conservative risk disposition aggregation.
5. **Treatment & Roadmap:** Stage 4 treatment state machines (`decision`, `implementation`, `effectiveness`), dependencies, residual risk, consultant priority overrides, `roadmap` & `risk` exports.
6. **History & Audit Ledger:** Persistent lifecycle tombstones, snapshot diffing, tamper-evident SHA-256 `ledger.jsonl` events + external `checkpoint`.
7. **Reports & Acceptance Verification:** Separated Markdown/JSON/CSV reports with mandatory scope disclosure, 20 semantic acceptance tests, and the 8-finding benchmark regression suite.
