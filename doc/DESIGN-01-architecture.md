# DESIGN-01: Axora — Technical Architecture, Semantics & Data Flows (MVP)

**Status:** Draft 0.4.1 (Closure Revision)  
**Spec Reference:** [SPEC-00-founding.md](./SPEC-00-founding.md) (Draft 0.3)  
**Language:** UK English  

---

## 0. Change Log (Draft 0.4 → Draft 0.4.1)

| # | Area | Problem in Draft 0.4 | Rule Adopted in Draft 0.4.1 |
|---|---|---|---|
| **1** | **`risk_appetite_max` & acceptance fields (§2, §3.1)** | `WORKSPACE_CONFIG` was missing its attribute block in the ER diagram; `justification` was missing from `TREATMENT_DECISION` in ER; appetite scale and `approval_authority` semantics were not formalised. | Added `WORKSPACE_CONFIG` attributes (`risk_appetite_max` on `1..25` ordinal scale as a documented organisational governance threshold, `authority_levels`), added `justification` to `TREATMENT_DECISION`, and defined how `approval_authority` is validated against config. |
| **2** | **`bundle_criteria` unmet semantics (§3.2)** | Covered absent/stale/self-declared evidence, but did not close the case where verified current evidence proves criteria are **unmet**. | Added consultant-defined `failure_outcome` (`gap` \| `partial`) on bundle criteria so verified unmet criteria resolve deterministically to `gap` or `partial` rather than `unassessed`. |
| **3** | **Treatment reassessment over time (§3.1)** | State transitions for `implementation_status` and `effectiveness_status` looked one-way without explaining regression or periodic reassessment. | Enabled non-destructive reassessment transitions (`effective -> partially_effective \| ineffective`, `implemented -> in_progress`) preserving prior assessments in `effectiveness_history[]` and ledger events. |
| **4** | **Historical run protection claims (§6.2, §7)** | Described `.axora/runs/<id>.json` as "immutable", which overstates local filesystem guarantees. | Replaced with application-enforced non-overwrite (`write-once` by the tool) plus hash verification via `.axora/ledger.jsonl`, explicitly noting local filesystem threat limits. |
| **5** | **T15 determinism scope (§8)** | Did not explicitly exclude execution-specific metadata (`assessment_id`, `started_at`, `completed_at`) from equality checks. | Clarified that T15 compares finding/disposition/roadmap determinism excluding run-identity timestamps/IDs, while verifying prior run files remain unaltered. |
| **6** | **Transfer retained vs unmet preconditions (§3.1, §5.1)** | Phrase "no blocking pending obligations" could be confused with normal `retained_obligations` under an active transfer. | Explicitly distinguished persistent `retained_obligations` (compatible with `transferred`) from `unmet_preconditions` / unactivated transfer mechanism (which keep disposition in `in_progress`). |

---

## 1. Component Architecture (Preserved Separation)

The component boundaries and three independent domain engines remain unchanged: **Assessment Engine** (`internal/assess`), **Risk Analysis Engine** (`internal/risk`), and **Treatment Planning Engine** (`internal/treatment`).

```mermaid
flowchart TD
    CLI["Axora CLI (cmd/axora)<br/>init · validate · suggest · assess · soa · risk · roadmap · ledger"]
    Ingest["YAML Loader & Strict Parser<br/>(KnownFields, schema & range checks)"]
    Cat["Embedded Catalogue<br/>ISO/IEC 27001:2022 Annex A (93 controls)<br/>catalogue_version + catalogue_sha256"]
    Val["Validation & Accountability Checker<br/>(exit 2 structural vs accountability triggers)"]
    Sug["Suggestion Engine<br/>(candidate mappings + provenance; never confirms)"]

    subgraph CoreEngines ["Independent Domain Engines"]
        AssessEng["Assessment Engine (internal/assess)<br/>2-stage eval, Bundles, DirectAssessments, AssessmentRun + Findings"]
        RiskEng["Risk Analysis Engine (internal/risk)<br/>5x5 ordinal matrix, derived scores, M:N links"]
        TreatEng["Treatment Planning Engine (internal/treatment)<br/>decision/impl/effectiveness states, disposition aggregation, roadmap"]
    end

    Diff["Lifecycle-Aware Snapshot & Tombstone Differ<br/>(detects silent removals, tombstone edits, closed-ID reuse)"]
    Led["Tamper-Evident Local Audit Ledger<br/>(SHA-256 JSONL events + external checkpoint)"]
    Rep["Separated Report Renderers<br/>(Assessment · Risk · SoA · Roadmap + Scope Disclosure)"]

    WS[("Client Workspace YAML<br/>axora, assets, controls, mappings, bundles,<br/>assessments, soa, risks, treatments, tombstones")]
    State[(".axora/ State<br/>runs/<id>.json · findings.json · snapshot.json · ledger.jsonl")]

    CLI --> Ingest
    WS --> Ingest
    Ingest --> Val
    Cat --> Val
    Val --> Sug
    Val --> AssessEng
    Val --> RiskEng
    Cat --> AssessEng
    AssessEng --> TreatEng
    RiskEng --> TreatEng
    AssessEng --> Diff
    WS --> Diff
    State <--> Diff
    AssessEng --> Led
    TreatEng --> Led
    Led --> State
    AssessEng --> Rep
    RiskEng --> Rep
    TreatEng --> Rep
```

---

## 2. Entity-Relationship & Traceability Model

```mermaid
erDiagram
    WORKSPACE_CONFIG ||--o{ ASSET : configures
    ASSESSMENT_RUN ||--o{ COMPLIANCE_FINDING : produces
    ANNEX_A_CONTROL ||--o{ COMPLIANCE_FINDING : "evaluated in"
    ANNEX_A_CONTROL ||--|| SOA_ENTRY : "applicability in"
    ANNEX_A_CONTROL ||--o{ DIRECT_ASSESSMENT : "directly assessed via"
    ANNEX_A_CONTROL ||--o{ CONTROL_MAPPING : "mapped via"
    ANNEX_A_CONTROL ||--o{ CONTROL_BUNDLE : "jointly supported by"
    EXISTING_CONTROL ||--o{ CONTROL_MAPPING : "addresses"
    EXISTING_CONTROL }o--o{ CONTROL_BUNDLE : "member of"
    EXISTING_CONTROL ||--o{ EVIDENCE : "supported by"
    ASSET }o--o{ EXISTING_CONTROL : "protected by"
    ASSET }o--o{ RISK : "exposed to"
    ANNEX_A_CONTROL }o--o{ RISK : "gap relates to"
    EXISTING_CONTROL }o--o{ RISK : "mitigates (M:N)"
    RISK ||--o{ TREATMENT_DECISION : "addressed by"
    COMPLIANCE_FINDING }o--o{ RISK : "linked to"
    COMPLIANCE_FINDING }o--o{ TREATMENT_DECISION : "resolved via"

    WORKSPACE_CONFIG {
        string organisation_name
        string framework "iso27001-annex-a"
        int risk_appetite_max "1..25 ordinal governance threshold"
        string standard_approval_authority "e.g. risk_owner"
        string exception_approval_authority "e.g. executive_sponsor"
        int default_evidence_max_age_days
    }
    ASSESSMENT_RUN {
        string assessment_id PK
        datetime started_at
        datetime completed_at
        string actor "declared, not authenticated"
        string workspace_hash "canonical sha256 of all inputs"
        string run_hash "sha256 anchored in ledger"
        string catalogue_version
        string catalogue_sha256
        string schema_version
        string engine_version
        string status "completed|completed_strict_failed"
    }
    COMPLIANCE_FINDING {
        string id PK
        string assessment_id FK
        string annex_a_id FK
        string applicability_decision_status "unassessed|applicable|excluded"
        string applicability_confidence "unassessed|decision_approved_unverified|decision_verified"
        string implementation_status "covered|partial|gap|unassessed|not_applicable"
        string assessment_confidence "verified|self_declared|observation_only|insufficient|not_applicable"
        string risk_disposition "open|in_progress|mitigated|transferred|avoided|accepted|mixed_resolved|none"
        string provenance
    }
    CONTROL_BUNDLE {
        string bundle_id PK
        string annex_a_id FK
        list required_roles "e.g. policy, practice, evidence"
        list members "control_id + role"
        list bundle_criteria "id, description, target_role, evaluation_state, failure_outcome"
        string failure_outcome "gap|partial (consultant-defined)"
        string owner
        string confirmed_by
        date confirmed_at
        string rationale
        string lifecycle_status "active|retired|superseded"
    }
    DIRECT_ASSESSMENT {
        string id PK
        string annex_a_id FK
        string conclusion "gap|partial"
        string observation
        list supporting_evidence_refs "optional"
        string assessed_by
        date assessed_at
        date valid_until
        string lifecycle_status "active|superseded|revoked"
        string superseded_by
    }
    RISK {
        string id PK
        string owner
        int likelihood "1..5"
        int impact "1..5 (or max dimensions)"
        string lifecycle_status "open|closed"
    }
    TREATMENT_DECISION {
        string id PK
        string risk_id FK
        string option "mitigate|transfer|avoid|accept"
        string decision_status "draft|pending_approval|approved|superseded|revoked"
        string implementation_status "not_started|in_progress|implemented|not_applicable"
        string effectiveness_status "unassessed|effective|partially_effective|ineffective"
        list effectiveness_history "timestamped prior reassessments"
        string owner
        string approval_authority "validated against WORKSPACE_CONFIG"
        string approved_by
        date approved_at
        string justification "mandatory for accept"
        date target_date
        int residual_likelihood "1..5"
        int residual_impact "1..5"
        string residual_rationale
        string receiving_party "for transfer"
        string transfer_mechanism_ref "for transfer"
        list retained_obligations "for transfer (persist after transfer)"
        list unmet_preconditions "for transfer (blocks until resolved)"
        date review_by_date "mandatory for accept"
        string exception_approved_by "if residual > risk_appetite_max"
        string exception_rationale "if residual > risk_appetite_max"
    }
    LIFECYCLE_TOMBSTONE {
        string entity_type "asset|control|bundle|risk|direct_assessment"
        string entity_id
        string final_status "retired|superseded|out_of_scope|closed|revoked"
        string reason
        string actor
        date transitioned_at
    }
```

### `risk_appetite_max` & Approval Authority Semantics
- **Location & Scale:** Defined once in `axora.yaml` (`WORKSPACE_CONFIG.risk_appetite_max`) on the same `1..25` ordinal scale (`likelihood × impact`, where `impact` is `1..5` or derived `max(impact_dimensions)`). It is an **organisational governance and escalation threshold**, not an objective mathematical risk measurement.
- **Authority Determination:** `axora.yaml` declares `standard_approval_authority` (used when `residual_score <= risk_appetite_max`) and `exception_approval_authority` (required when `residual_score > risk_appetite_max`). `TREATMENT_DECISION.approval_authority` must match the required authority level for the decision; otherwise `validate` / `assess` flags an `accountability_gap`.
- **Derived Values:** `inherent_score` (`likelihood × impact`), `residual_score` (`residual_likelihood × residual_impact`), and `ComplianceFinding.risk_disposition` are strictly derived by the engine.

---

## 3. Corrected State Machines & Lifecycle Rules

### 3.1 Risk Treatment State Machine & Reassessment (Updated)

A treatment decision tracks administrative approval, operational execution, and verified effectiveness independently, supporting non-destructive reassessment over time:

```mermaid
stateDiagram-v2
    state "1. Decision Approval (decision_status)" as D {
        [*] --> draft
        draft --> pending_approval
        pending_approval --> approved : approval_authority + approved_by + date
        approved --> superseded : replaced by newer decision (preserved)
        approved --> revoked : revoked with reason (preserved)
    }
    state "2. Execution (implementation_status)" as I {
        [*] --> not_started
        not_started --> in_progress
        in_progress --> implemented
        implemented --> in_progress : regression / rework required
    }
    state "3. Validation & Reassessment (effectiveness_status)" as E {
        [*] --> unassessed
        unassessed --> effective : verified_by + date
        unassessed --> partially_effective : verified_by + date
        unassessed --> ineffective : verified_by + date
        effective --> partially_effective : reassessment (prior saved in history)
        effective --> ineffective : reassessment (prior saved in history)
        partially_effective --> effective : reassessment (prior saved in history)
        ineffective --> effective : reassessment (prior saved in history)
    }
```

- **Preserving Reassessment History:** When implementation regresses or effectiveness is reassessed, the prior evaluation (`status`, `verified_by`, `verified_at`, `notes`) is appended to `effectiveness_history[]` on the record (and logged as `treatment.reassessed` in `.axora/ledger.jsonl`), never overwritten silently. Superseded or revoked decisions remain in `treatments.yaml` / `tombstones.yaml`. The engine determines current risk disposition exclusively from the **active** (`decision_status != superseded && != revoked`) decision and its **most recent valid** effectiveness evaluation.

#### Exact Conditions for Effective Per-Risk Disposition
For a single `Risk` with an active `TreatmentDecision`:

| Option | Mandatory Conditions for Final Disposition | Effective Per-Risk State if Met | Effective Per-Risk State if Incomplete / Violated |
|---|---|---|---|
| **`mitigate`** | `decision_status == approved` **AND** `implementation_status == implemented` **AND** latest `effectiveness_status == effective` | **`mitigated`** | If `approved` & (`not_started`/`in_progress` or latest effectiveness is `unassessed`/`partially_effective`/`ineffective`): **`in_progress`**. If `draft`/`pending_approval`: **`open`**. |
| **`transfer`** | `decision_status == approved` (with `approval_authority`) **AND** non-empty `receiving_party` **AND** documented `transfer_mechanism_ref` **AND** documented `retained_obligations` and retained `residual_likelihood`/`residual_impact`/`residual_rationale` **AND** `implementation_status == implemented` (mechanism formalised and active) **AND** `len(unmet_preconditions) == 0` | **`transferred`** | If approved but mechanism is not active, preconditions remain unmet, or retained obligations/residual risk are undocumented: **`in_progress`**. If `draft`/`pending_approval`: **`open`**. *(Note: ongoing `retained_obligations` normally persist after a valid transfer and do not block `transferred`.)* |
| **`avoid`** | `decision_status == approved` **AND** `implementation_status == implemented` (the risk-bearing activity, service, or exposure has actually been discontinued/removed) | **`avoided`** | If approved but activity/exposure remains active (`not_started`/`in_progress`): **`in_progress`**. If `draft`/`pending_approval`: **`open`**. |
| **`accept`** | `decision_status == approved` (matching `standard_approval_authority` or `exception_approval_authority`) **AND** non-empty `justification`, `approved_by`, `approved_at` **AND** explicit accepted residual risk (`residual_likelihood`, `residual_impact`, `residual_rationale`) **AND** non-expired `review_by_date` **AND** (`residual_score <= risk_appetite_max` **OR** explicit `exception_approved_by` + `exception_rationale`) | **`accepted`** | If `draft`/`pending_approval`, missing justification/review date, expired `review_by_date`, insufficient `approval_authority`, or `residual_score > risk_appetite_max` without authorised exception: **`open`** (with `accountability_gap` finding). |
| *(No active treatment)* | — | — | **`open`** |

> **Invariant:** Neither `accepted`, `transferred`, `avoided`, nor `mitigated` ever changes a control's `implementation_status` (`gap` or `partial` remains `gap` or `partial`).

---

### 3.2 `ControlImplementationBundle` Criteria & Evaluation Rules (Updated)

- **Default Rule (No Bundle):** Each confirmed `ControlMapping` evaluates one `ExistingControl` individually; attributes from separate `ExistingControl` records are **never** implicitly combined.
- **Explicit Bundle (`bundles.yaml`):** When an Annex A control requires multiple complementary controls (e.g., policy + operational practice + execution evidence):
  1. **Who establishes and confirms criteria:** The consultant defines `bundle_criteria[]` (`criterion_id`, `description`, `target_role`, `evaluation_state: met | unmet | insufficient`, `failure_outcome: gap | partial`), sets `failure_outcome` at bundle level (defaulting to explicit consultant choice—never inferred silently), `owner`, `confirmed_by`, `confirmed_at`, and `rationale`. Axora **never** injects predefined normative templates for the 93 controls.
  2. **How required member roles are identified:** Declared explicitly in `required_roles[]` on the bundle; each `members[]` entry binds an `ExistingControl` ID (with a `confirmed` mapping to `annex_a_id`) to one declared role.
  3. **How the engine evaluates sufficiency:**
     - Every `required_role` must be covered by an `active` member control.
     - **Anti-rubber-stamp rule:** Having active members in all `required_roles` (`policy`, `practice`, `evidence`) is necessary but **never** sufficient on its own. Every item in `bundle_criteria` must have `evaluation_state == met` backed by implemented target control(s) and current, `verified` evidence.
  4. **Closed Outcome Rules for `ControlImplementationBundle`:**
     - **All criteria `met` + verified, sufficient, current evidence on required members** → **`covered`** (`verified`).
     - **Verified unmet criterion (`evaluation_state == unmet` supported by verified/observed evidence)** → **`gap`** or **`partial`** strictly according to the consultant-defined `failure_outcome` on that criterion/bundle (with `confidence: verified` or `observation_only`—never `unassessed`, because verified evidence demonstrated the gap/partial state).
     - **Missing, stale, or `self_declared` evidence:**
       - If evidence is **absent/insufficient** (`evaluation_state == insufficient` or no supporting evidence on any member demonstrating partial implementation) → **`unassessed`** (`insufficient`).
       - If verified evidence demonstrates partial implementation, or evidence is `self_declared`/`stale` → **`partial`** (`self_declared` or `insufficient`) with provenance `bundle_degraded`.
  5. **Member retirement, replacement, or degradation:** If any member transitions to `retired` or `superseded`, or its `ControlMapping` is `rejected`, the bundle cannot evaluate to `covered`; it immediately degrades to `partial` (if remaining verified members prove partial implementation), `gap` (if declared `failure_outcome: gap`), or `unassessed` (`bundle_degraded`) until updated and re-confirmed by the consultant.

---

### 3.3 `DirectAssessment` Lifecycle & Conflict Precedence (Preserved)

`DirectAssessment` (`assessments.yaml`) allows confirming a `gap` or `partial` directly for an `annex_a_id` when no `ExistingControl` exists:
- **Temporal Validity:** Carries `assessed_at` and `valid_until` (defaulting to workspace `evidence_policy`). Past `valid_until`, it degrades to `unassessed` (`stale_direct_assessment`).
- **Replacement / Revocation (Non-Destructive):** Transitions via `lifecycle_status: active -> superseded (superseded_by) | revoked` with mandatory `{ reason, actor, transitioned_at }`. Prior records stay preserved in `assessments.yaml`/`tombstones.yaml` and prior `AssessmentRun` snapshots.
- **Confidence Assignment:** Without independently corroborated evidence refs → **`observation_only`**; with verified `supporting_evidence_refs` → **`verified`**. Cannot produce `covered`.
- **Conflict Resolution:** If an `annex_a_id` has **both** an `active` `DirectAssessment` **and** ≥1 `confirmed` `ControlMapping` or `ControlImplementationBundle`, the engine flags **`assessment_conflict`** and resolves to **`unassessed`** (`insufficient`). Conflicts are resolved cleanly by recording a replacement `DirectAssessment` or superseding/revoking the old record (or rejecting the conflicting mapping) without erasing historical entries.

---

### 3.4 Lifecycle Tombstone Integrity & Snapshot Diff (Preserved)

```mermaid
flowchart TD
    DiffStart["SnapshotDiff(t-1 vs t)"] --> CheckEntity["For each Entity E in snapshot(t-1)"]
    CheckEntity --> InCurrent{"Present in current YAML(t)?"}
    InCurrent -- "Yes (active)" --> CheckClosedReuse{"Was E previously<br/>tombstoned in t-1/ledger?"}
    CheckClosedReuse -- "Yes" --> ErrReuse["INTEGRITY ERROR (exit 2):<br/>closed_id_reused_detected"]
    CheckClosedReuse -- "No" --> OKActive["Valid active entity"]

    InCurrent -- "Yes (retired/closed/out_of_scope)" --> ValidInline{"Valid reason + actor + date?"}
    ValidInline -- "Yes" --> OKTrans["Valid lifecycle transition"]
    ValidInline -- "No" --> ErrTrans["Schema error (exit 2)"]

    InCurrent -- "No (deleted from primary YAML)" --> InTomb{"Present in tombstones.yaml(t)?"}
    InTomb -- "Yes" --> CompareTomb{"Matches t-1 / ledger<br/>tombstone fields?"}
    CompareTomb -- "Yes" --> OKTrans
    CompareTomb -- "No (edited)" --> FlagTombEdit["INTEGRITY FINDING:<br/>tombstone_altered_detected"]
    InTomb -- "No" --> FlagSilent["OMISSION FINDING:<br/>silent_removal_detected"]

    PrevTomb["For each Tombstone T in snapshot(t-1)"] --> StillInTomb{"Still in tombstones.yaml(t)?"}
    StillInTomb -- "No" --> FlagTombDel["INTEGRITY FINDING:<br/>tombstone_removed_detected"]
    StillInTomb -- "Yes" --> OKTomb["Preserved"]
```

---

## 4. Formal Assessment Decision Matrix (Preserved)

### 4.1 Applicability & Confidence Separation

| `soa.yaml` Applicability | Validity of Exclusion Metadata | `applicability_decision_status` | `applicability_confidence` | Proceeds to Implementation Eval? |
|---|---|---|---|---|
| `unassessed` or missing | — | `unassessed` | `unassessed` | **No** → `implementation: unassessed`, `confidence: insufficient` |
| `excluded` | Missing `justification`, `approved_by`, or `reviewed_at` | `applicable` *(reverted + `unjustified_exclusion`)* | `unassessed` | **No** → `implementation: unassessed`, `confidence: insufficient` |
| `excluded` | Valid metadata; `verified_by` absent | `excluded` | `decision_approved_unverified` | **No** → `implementation: not_applicable`, `confidence: not_applicable` |
| `excluded` | Valid metadata + independent `verified_by` + `verified_at` | `excluded` | `decision_verified` | **No** → `implementation: not_applicable`, `confidence: not_applicable` |
| `applicable` | Declared applicable | `applicable` | *(tracks decision review)* | **Yes** → enters Two-Stage Matrix (§4.2) |

### 4.2 Two-Stage Control Assessment Decision Matrix

| Stage 1: Factual Implementation Claim / Observation | Stage 2: Evidence Sufficiency & Freshness | Resulting `implementation_status` | Resulting `assessment_confidence` | Provenance Rule / Explanation |
|---|---|---|---|---|
| **No confirmed mappings, no bundle, no active `DirectAssessment`** *(only `suggested` or nothing)* | Any / Absent | **`unassessed`** | **`insufficient`** | `"insufficient information to conclude: no confirmed assessment or mapping"` |
| **Conflict** between `DirectAssessment` and confirmed mapping/bundle | Any | **`unassessed`** | **`insufficient`** | `"assessment_conflict: unresolved contradiction between DirectAssessment and ControlMapping"` |
| **Complete** *(control or bundle with all `bundle_criteria` met)* | **Verified & sufficient & current** | **`covered`** | **`verified`** | `"all required criteria satisfied by verified, current evidence"` |
| **Bundle criterion explicitly `unmet`** *(consultant-defined `failure_outcome`)* | **Verified & sufficient & current** | **`gap`** or **`partial`** *(per bundle `failure_outcome`)* | **`verified`** *(or `observation_only`)* | `"verified evidence demonstrates declared bundle criterion is unmet"` |
| **Complete** *(control or bundle)* | **Sufficient & current, `self_declared` only** | **`partial`** | **`self_declared`** | `"cannot be covered: supporting evidence is self-declared and unverified"` |
| **Complete** *(control or bundle)* | **Stale / expired** | **`partial`** | **`insufficient`** | `"cannot be covered: supporting evidence is stale"` |
| **Complete** *(control or bundle)* | **Absent or insufficient** *(no evidence supports claim)* | **`unassessed`** | **`insufficient`** | `"cannot be covered or partial: complete implementation claimed without supporting evidence"` |
| **Partial** *(partial impl or degraded bundle with partial evidence)* | **Verified & current** | **`partial`** | **`verified`** | `"verified evidence confirms partial implementation"` |
| **Partial** *(partial impl or degraded bundle)* | **Self-declared / stale** | **`partial`** | **`self_declared`** *(or `insufficient` if stale)* | `"partial implementation with unverified or stale evidence"` |
| **Partial** *(declared partial)* | **Absent** | **`unassessed`** | **`insufficient`** | `"insufficient evidence to confirm even partial implementation"` |
| **DirectAssessment: `partial`** | **Observation only** *(no external ref)* | **`partial`** | **`observation_only`** | `"consultant observation confirms partial implementation"` |
| **DirectAssessment: `partial`** | **Corroborated evidence ref** | **`partial`** | **`verified`** | `"verified observation confirms partial implementation"` |
| **Absent confirmed** *(confirmed non-implemented control or `DirectAssessment: gap`)* | **Sufficient observation / negative evidence** | **`gap`** | **`observation_only`** *(or `verified` if corroborated)* | `"material absence or failure of implementation confirmed"` |
| **Unknown** | **Absent / insufficient** | **`unassessed`** | **`insufficient`** | `"insufficient information to conclude"` |

---

## 5. Deterministic Risk Disposition Aggregation & State Definitions

### 5.1 Unambiguous `risk_disposition` Definitions

| `risk_disposition` | Formal Meaning on a `ComplianceFinding` |
|---|---|
| **`open`** | At least one linked `Risk` has no active approved treatment, has an expired acceptance, lacks required approval authority, or exceeds `risk_appetite_max` without an authorised exception. |
| **`in_progress`** | Zero linked risks are `open`, and at least one linked risk has an approved treatment whose execution (`not_started` / `in_progress`), effectiveness validation (`unassessed` / `partially_effective` / `ineffective`), or transfer preconditions (`unmet_preconditions` or unactivated mechanism) remain incomplete. |
| **`mitigated`** | Every linked risk has an `approved`, `implemented`, and `effective` mitigation treatment (based on latest valid assessment). |
| **`transferred`** | Every linked risk has an `approved`, `implemented` transfer treatment with identified `receiving_party`, mechanism evidence, documented `retained_obligations`, retained residual risk, and zero `unmet_preconditions`. |
| **`avoided`** | Every linked risk has an `approved`, `implemented` avoidance treatment confirming the risk-bearing exposure/activity was removed. |
| **`accepted`** | Every linked risk has a valid, non-expired `approved` acceptance complying with `risk_appetite_max` (or explicitly authorised exception) and documented residual risk. *(Control remains `gap` or `partial`.)* |
| **`mixed_resolved`** | Every linked risk is in one of the four final states (`mitigated`, `transferred`, `avoided`, `accepted`), and at least two linked risks hold different final states. |
| **`none`** | No `Risk` is currently linked to this `ComplianceFinding` (flags `unlinked_gap_risk` when `implementation_status == gap`). |

### 5.2 Aggregation Precedence
1. If linked risk set $R = \emptyset$ → **`none`**.
2. If **any** $r \in R$ evaluates to `open` → **`open`**.
3. Else if **any** $r \in R$ evaluates to `in_progress` → **`in_progress`**.
4. Else if all $r \in R$ share the same final state $S \in \{\text{mitigated}, \text{transferred}, \text{avoided}, \text{accepted}\}$ → **$S$**.
5. Else → **`mixed_resolved`**.

---

## 6. Unambiguous Command, History & Report Contracts

### 6.1 Normal vs `--strict` Execution Contract (`axora assess`)

| Condition | Normal Mode (`axora assess`) | Strict Mode (`axora assess --strict`) |
|---|---|---|
| Structural/schema error, broken ID ref, invalid lifecycle transition, or `closed_id_reused_detected` | **Aborts before creating `AssessmentRun` or ledger entry.** Exit `2`. | **Aborts before creating `AssessmentRun` or ledger entry.** Exit `2`. |
| Accountability gaps, omissions (`unassessed`), incomplete SoA, `silent_removal_detected`, `tombstone_altered/removed_detected` | **Persists** historical `AssessmentRun` (`completed`), `findings.json`, snapshot, and ledger; renders report. Exit `0`. | **Persists** historical `AssessmentRun` (`completed_strict_failed`), `findings.json`, snapshot, and ledger; renders report. Exit `3`. |
| Clean evaluation | Persists run & outputs report. Exit `0`. | Persists run & outputs report. Exit `0`. |

### 6.2 Historical `AssessmentRun` Preservation & Local Integrity Limits
- Embedded Annex A catalogue stores `catalogue_id: iso27001-annex-a`, `catalogue_version`, and deterministic `catalogue_sha256` (storing only official IDs, reference titles, domain tags, and Axora keywords—never copyrighted ISO text).
- Each execution of `assess` writes a **self-contained historical snapshot** to `.axora/runs/<assessment_id>.json` (`write-once` by the application: Axora **never overwrites or modifies** existing files in `.axora/runs/`) containing the full `AssessmentRun` metadata, `ComplianceFinding[]`, and the referenced control/evidence/bundle state as observed during that run. Subsequent runs update `.axora/findings.json` (latest view) and `.axora/snapshot.json` (diff baseline) without touching prior run files.
- Integrity of each run snapshot is verifiable via its `run_hash` (SHA-256 of canonical run JSON) anchored in `.axora/ledger.jsonl`.
- **Local Filesystem Protection Limits:** Application-enforced non-overwrite does **not** make `.axora/runs/*.json` or `.axora/ledger.jsonl` technically tamper-proof against an actor with filesystem write permissions. Detecting local rewriting or deletion of historical files requires comparing against an external `axora ledger checkpoint` (or external backup/Git commit) preserved outside that write domain.

### 6.3 Strict Report Separation & Explicit Denominators
- **Assessment Report (`axora assess`):** Title `ISO/IEC 27001:2022 Annex A — Control Assessment`; explicit counts & denominators (`93 controls`, `applicable`, `excluded`, `covered`, `partial`, `gap`, `unassessed`, `verified vs self-declared`); mandatory Clauses 4–10 exclusion disclosure; never `"ISO 27001 Compliance: X%"`.
- **Risk Report (`axora risk`):** Inherent/residual ordinal scores, multi-dimension impact, M:N controls, effective risk dispositions.
- **Treatment Roadmap (`axora roadmap`):** Actions, owners, target dates, dependencies, treatment sub-states, consultant priority overrides without altering findings.

---

## 7. Final Unresolved Assumptions & Limitations

1. **Self-Declared `actor` Identity:** Without key-based authentication, `actor` in YAML transitions and `.axora/ledger.jsonl` is self-declared; reports and ledger views disclose this explicitly.
2. **Local Filesystem Threat Model:** `.axora/runs/*.json`, `.axora/ledger.jsonl`, and `tombstones.yaml` provide tamper-evidence only while the chain or an external `axora ledger checkpoint` is preserved outside the attacker's write domain.
3. **No Predefined Normative Criteria Across 93 Controls:** `bundle_criteria`, `failure_outcome`, and control-level evidence expectations rely on consultant specification rather than embedded normative ISO text.
4. **Empirical Validation Pending:** This architecture has not yet been executed in code; validation against T01–T20 and the 8-finding benchmark occurs during implementation.
5. **Annex A Scope Only:** Clauses 4–10 remain deferred to Phase 2; Axora cannot establish full ISMS conformity in MVP.

---

## 8. Conceptual Acceptance Tests (T01–T20)

| # | Requirement(s) | Test Scenario | Expected Outcome |
|---|---|---|---|
| **T01** | FR-04, FR-12 | Delete an `Asset` from `assets.yaml` without a tombstone | `silent_removal_detected` in `AssessmentRun`; `--strict` exits `3` |
| **T02** | FR-04, FR-12 | Retire an `Asset` via valid `tombstones.yaml` entry (`reason`, `actor`, `date`) | Legitimate transition; no `silent_removal_detected` |
| **T03** | FR-12 | Delete or alter an existing entry in `tombstones.yaml` between runs | `tombstone_removed_detected` or `tombstone_altered_detected` |
| **T04** | FR-02, FR-12 | Re-add a previously retired/closed `entity_id` as `active` or submit lifecycle transition missing `reason/actor/date` | Structural integrity failure `closed_id_reused_detected` or schema error (exit `2`, run aborted) |
| **T05** | FR-09 | Evaluate `DirectAssessment` (`gap`, observation only, no `ExistingControl`) | `implementation: gap`, `confidence: observation_only` |
| **T06** | FR-09 | Conflict between active `DirectAssessment` and confirmed `ControlMapping`; then supersede `DirectAssessment` | Initially flags `assessment_conflict` → `unassessed`; after superseding without deleting history, resolves cleanly while preserving prior record |
| **T07** | FR-09 | Control claimed `complete` with **absent** evidence | `implementation: unassessed`, `confidence: insufficient` (never `covered` or `partial`) |
| **T08** | FR-09 | Control claimed `complete` with `self_declared` or `stale` evidence | `implementation: partial` (never `covered`) |
| **T09** | FR-09 | `ControlImplementationBundle`: (a) all roles exist with verified current evidence but a criterion has `evaluation_state: unmet` (`failure_outcome: gap`); (b) all criteria met then 1 of 3 members retires/goes stale | Case (a) resolves to **`gap`** (`verified`); case (b) degrades (`bundle_degraded`) to `partial`/`unassessed` |
| **T10** | FR-06, FR-11 | Approved `mitigate` treatment still `implementation_status: not_started`; and an `effective` treatment later reassessed to `ineffective` | `not_started` → `in_progress`; reassessment preserves prior record in `effectiveness_history[]` and updates current disposition to `in_progress` |
| **T11** | FR-11 | Finding linked to 1 `accepted` risk and 1 `open` risk | Finding `risk_disposition` is **`open`** (unresolved risk never hidden) |
| **T12** | FR-11 | Risk formally `accepted` on a `gap` control | `implementation_status` remains **`gap`**, `risk_disposition: accepted` |
| **T13** | FR-07 | Excluded SoA entry without `verified_by` | `applicability: excluded`, `applicability_confidence: decision_approved_unverified` |
| **T14** | FR-02, FR-04 | `--strict` run with missing risk `owner` | Persists `AssessmentRun` (`completed_strict_failed`), snapshot, and ledger; exits **`3`** |
| **T15** | FR-04, FR-10 | Run assessment twice on identical inputs, then run a third time after updating a control's evidence | Runs 1 and 2 produce identical findings, risk dispositions, and roadmap order (excluding execution-specific metadata `assessment_id`, `started_at`, `completed_at`); `.axora/runs/<run1>.json` and its observed evidence remain unaltered after Run 3 |
| **T16** | FR-08 | Truncate last entry of `.axora/ledger.jsonl` | Detected via `axora ledger checkpoint` verification (exit `4`) |
| **T17** | FR-01, FR-07 | Run `axora init` on empty workspace then `axora soa` | Generates valid workspace skeletons; 93 Annex A entries initialised as `unassessed`; SoA reports `incomplete` |
| **T18** | FR-03 | Run `axora suggest` against controls with `confirmed` and `rejected` mappings | Generates `suggested` candidates with `provenance`, never overwrites `confirmed`/`rejected`, and `suggested` never yields `covered` |
| **T19** | FR-06, FR-11 | (a) `accept` exceeding `risk_appetite_max` without `exception_approved_by`; (b) `transfer` active with `retained_obligations`; (c) `transfer` approved with `unmet_preconditions` | (a) resolves to `open` (`accountability_gap`); (b) resolves to **`transferred`** despite ongoing `retained_obligations`; (c) resolves to `in_progress` |
| **T20** | FR-05, FR-13 | Export `assess` report in Markdown, JSON, and CSV | Title names `Annex A — Control Assessment`, Clauses 4–10 exclusion disclosure is present, explicit denominators are shown, and no `"ISO 27001 Compliance: X%"` headline appears |
