# axora

An offline, evidence-based control assessment instrument for security consultants. Axora organises assessment inputs, validates mappings and evaluates declared evidence-backed criteria. It helps an analyst demonstrate what changed between assessments, why the recorded conclusion changed and what evidence supports it. It does not certify an organisation, establish legal compliance or replace professional judgement.

The reference catalogue is ISO/IEC 27001:2022 Annex A (93 controls). The assessment engine is catalogue-driven rather than a collection of hard-coded control tests. Clauses 4–10 and AI-specific frameworks are outside the current scope.

![Axora terminal assessment showing scoped control counts, evidence integrity issues, implementation status and assessment confidence](doc/screenshots/assessment.png)

*Scoped assessment of the fictional AI assistant in the [iterative AI example](examples/iterative-ai/). The terminal distinguishes control implementation from the strength of the supporting evidence.*

## Build and use

Requires Go 1.24 or later. No service, database, network access or API is required at runtime.

```sh
go build -trimpath -o bin/axora ./cmd/axora
go test ./...
bin/axora init --workspace ./client --organisation "Example Ltd" --scope "Cloud SaaS operations"
bin/axora validate --workspace ./client
bin/axora assess --workspace ./client --actor "Reviewer" --format markdown
```

## Terminal presentation

The terminal renderer follows the visual hierarchy of [Wardex](https://github.com/had-nu/wardex/blob/main/doc/architecture/TERMINAL_UI.md): a compact product header, session and summary cards, semantic status colours, responsive tables and detailed finding cards. Axora uses the portfolio's carmine brand accent. Results remain labelled, so colour is never required to interpret a state.

Interactive TTYs select human-readable `text` by default (`--format auto`). Redirecting or piping output retains the previous structured default (Markdown for reports, JSON for validation/history). Explicit `--format markdown`, `--format json` and `--format csv` bypass the terminal renderer entirely. Explicit `--format text` on pipes/files produces undecorated text without ANSI. `NO_COLOR` disables colour, `TERM=dumb` and non-UTF-8 locales select ASCII, and CI disables interactive decoration. Narrow terminals switch to stacked rows and wrap values, including hashes, rather than truncating evidence. Credential-bearing URL components are masked in human reference displays; do not store secrets in free-text fields.

```sh
bin/axora diff --before before.json --after after.json
NO_COLOR=1 bin/axora report --run after.json
bin/axora report --run after.json --format markdown > assessment.md
```

Validation and history support `auto|text|json`. Import previews, CSV inventory exports, checkpoint manifests and digest verification remain machine-oriented commands. The assessment engine version and comparison semantics are unchanged by this presentation-only increment.

Initialisation requires an empty or new directory. Review the illustrative risk matrix, authority policy and evidence freshness defaults before entering engagement data. All 93 SoA entries begin unassessed. The tool does not silently infer applicability.

## Working through an assessment

1. **Define the scope.** Establish the organisation and engagement context in `axora.yaml`, then record the relevant assets, existing controls and scope decisions. A targeted profile may select a subset of the reference catalogue.
2. **Collect and review evidence.** Register source references, dates, verification decisions and any local artefact digest. The assessor, not Axora, determines whether evidence is adequate.
3. **Map and evaluate.** Record confirmed mappings, declared criteria, explicit bundles and direct observations. Validate and assess the workspace.
4. **Report and plan.** Generate a draft SoA, risk register view and treatment roadmap from the recorded run.
5. **Reassess.** Update reviewed inputs, preserve evidence originals, run another assessment against the earlier baseline and compare the results.

### Assessment profiles

Declare a stable engagement identifier and optional profiles in `axora.yaml`:

```yaml
engagement_id: example-ai-review
assessment_profiles:
  - id: secure-ai
    name: Secure development and personal data
    scope: Development and personal-data handling for the scoped AI assistant
    control_ids: [A.8.25, A.8.28, A.8.10, A.5.34]
```

```sh
bin/axora assess --workspace ./client --profile secure-ai --actor "Reviewer" --format json > assessment.json
```

The default profile is `all`. A named profile evaluates only its selected catalogue IDs and preserves its declared scope in the run. Controls outside the selection are **outside this assessment**, not non-applicable. The scoped control count and catalogue total are distinct. Global structural validation runs before any assessment; accountability findings are restricted to linked records for a selected profile. `validate` remains a whole-workspace check.

### Evidence register

Evidence references may identify external records without opening them. For local artefacts, explicitly declare a workspace-relative file path and reviewed SHA-256:

```yaml
id: EV-1
type: test_record
ref: Approved release review
local_path: evidence/release-review.txt
sha256: "REPLACE_WITH_REVIEWED_64_HEX_DIGIT_SHA256"
collected_at: '2027-01-01'
verification_status: verified
verified_by: consultant
verified_at: '2027-01-01'
```

```sh
bin/axora evidence --workspace ./client --profile secure-ai --format csv
bin/axora evidence --run assessment.json --format json
```

The first command reports the observed digest even before it is pinned. After reviewing the artefact, the analyst may record that digest; Axora never pins, approves or replaces evidence automatically. Reference-only, matched, observed-but-unpinned, mismatched and unavailable records have different integrity states. Unpinned local files do not establish verified coverage; a mismatched or unavailable file cannot substantiate the criterion. File hashing rejects symlinks, paths outside the workspace and non-regular files, with a 256 MiB per-file limit. It does not open external URLs, execute or copy evidence. A hash match demonstrates byte identity, not authenticity or sufficiency. Preserve referenced original artefacts in an appropriate evidence repository; the run preserves metadata and digests, not copies of every file.

### Assessment contract

Inputs are YAML (configuration plus lists of domain records), with strict field and reference validation. For a confirmed single-control mapping, a consultant records one or more explicit criteria:

```yaml
mapping_id: MAP-1
control_id: CTRL-1
annex_a_id: A.5.1
status: confirmed
source: manual
reviewed_by: consultant
reviewed_at: '2026-12-15'
rationale: Consultant reviewed the scoped policy process.
criteria:
  - id: C-1
    description: Policy approval and review are demonstrated.
    evaluation_state: met
    evidence_ids: [EV-1]
    failure_outcome: partial
```

Evidence IDs must refer to the **same** mapped control. A criterion marked `unmet` must declare a `failure_outcome` of `gap` or `partial`. A mapping without criteria does not establish coverage. Suggested mappings never count. Missing, stale, self-declared and changed artefacts are distinguished. A recorded observation may substantiate a direct gap or partial assessment, but cannot establish full coverage. Explicit complementary bundles honour declared roles and criteria; each bundle criterion binds its evidence through `evidence_refs: [{control_id: CTRL-1, evidence_id: EV-1}]` from the target role. Attributes from separate controls are not implicitly pooled.

Each assessment writes a non-overwritten JSON record under `.axora/runs/`, incorporating the exact workspace-byte digest, catalogue digest, reference date, declared assessor identity, candidate decisions and evidence register, together with a structured snapshot of the workspace inputs. JSON run records contain the full input snapshot, even for a scoped profile; review before sharing sensitive engagement data. Reports can be regenerated from that record.

### Statement of Applicability and treatment

```sh
bin/axora report --run assessment.json --format markdown
bin/axora soa --run assessment.json --format csv
bin/axora risk --run assessment.json --format markdown
bin/axora roadmap --run assessment.json --format csv
```

A full run represents all 93 controls. A scoped run generates a **scoped SoA view**, not an organisation-wide statement. The SoA retains the declared and effective applicability decisions, rationale, approval, independent verification, implementation status and assessment confidence. An invalid exclusion remains visible and is not accepted. The status is `incomplete` when mandatory decision information or an applicable implementation assessment is missing. A known gap does not itself make an applicability decision incomplete; `ready_for_review` is documentation readiness, never an approved or compliant organisation.

Risks and treatments are authored in `risks.yaml` and `treatments.yaml`. Link them explicitly with catalogue IDs through `annex_a_ids` and, optionally, `finding_ids` (stable catalogue finding IDs linked to that risk). The versioned policy provides ordinal inherent and declared residual scores. Treatment approval, execution and efficacy are distinct. A mitigation is effective only when approved by an authorised party, implemented and supported by a current effectiveness review and relevant verified evidence. Acceptance requires a justification, authorised approval, appetite alignment or a documented exception, and a valid review window. Transfer and avoidance require demonstrated implementation. Risk acceptance never increases control coverage or waives legal obligations. Unlinked gaps remain visible for analyst review.

The roadmap orders explicit treatments by ordinal priority and deadline, preserves justified consultant overrides, highlights unresolved prerequisites, missing owners and evidence expectations, and identifies risks lacking a treatment decision. It does not invent a risk score or treatment for an unlinked finding.

### History and comparison

![Axora terminal comparison showing the two assessment dates, run hashes and changes to individual control evaluations](doc/screenshots/comparison.png)

*Excerpt of the three-month reassessment: the same four controls are compared, and the verified improvement in A.8.25 is distinguished from other recorded changes.*

```sh
bin/axora assess --workspace ./client --profile secure-ai --actor "Reviewer" \
  --baseline assessment.json --format json > reassessment.json
bin/axora diff --before assessment.json --after reassessment.json --format markdown
bin/axora diff --before assessment.json --after reassessment.json --format json
bin/axora history --workspace ./client
bin/axora verify --run assessment.json
```

The diff compares recorded outcomes, confidence, applicability, criteria, evidence digests, risk projections and changed workspace records. Profile, catalogue, evidence policy and engine changes make comparison non-equivalent; added and removed scope rows are not improvements or regressions. A verified assessment improvement is a change in the recorded evaluation, not automatic proof of causation. JSON and CSV preserve exact before/after fields. The comparison also identifies unrecorded entity removals, reused closed IDs and altered or missing tombstones. An explicitly selected `--baseline` incorporates accountability findings into the new run; reuse of a closed ID blocks the run, and strict mode records other historical omissions before returning 3.

```sh
bin/axora checkpoint --workspace ./client > /path/outside/workspace/checkpoint.json
bin/axora verify-history --workspace ./client --checkpoint /path/outside/workspace/checkpoint.json
bin/axora verify --run assessment.json --expected REVIEWED_RUN_SHA256
```

A checkpoint is a manifest of known run digests, exported for retention outside the workspace. Verification permits newly added runs but detects missing or altered baseline runs. A local file digest can be recalculated by a person who controls the files; neither the checkpoint nor the declared actor is authenticated by Axora. Protect the external baseline independently. This is a lightweight historical integrity mechanism, not a signed append-only event ledger.

### CSV intake and export

```sh
bin/axora import --workspace ./client --kind assets --file inventory.csv
bin/axora import --workspace ./client --kind assets --file inventory.csv --apply
bin/axora export --workspace ./client --kind assets > inventory-export.csv
```

Import supports `assets`, `controls` and `evidence` (evidence associated with existing controls). The default is preview; `--apply` validates the merged workspace, checks that the original inputs have not changed, then replaces the single affected YAML file. New IDs only: existing records are never silently overwritten. YAML comments and formatting in the affected file may be rewritten; keep the workspace under version control. Export uses the same columns and includes active assets and controls. Spreadsheet-sensitive fields are escaped in CSV output; review the data before re-importing. Complex mapping, direct assessment and treatment decisions remain authored in YAML, not inferred from spreadsheets.

Required CSV headers:

| Kind | Headers |
|---|---|
| assets | `id,name,type,criticality,owner` |
| controls | `id,name,owner,documented,implemented` |
| evidence | `control_id,id,type,ref,verification_status` |

Optional columns use the corresponding YAML names; see `internal/workspace/import.go` for the exact accepted columns. `documented` and `implemented` accept `true` or `false`; list-valued asset control IDs are separated by semicolons.

## Runnable three-month reassessment

The synthetic [iterative AI case](examples/iterative-ai/) covers four control IDs. No real data or organisational evidence is used. It shows a verified gap improving to covered, changed file bytes invalidating a deletion assessment, unchanged but outdated secure-coding evidence reducing confidence, and an accepted risk that leaves a privacy control gap intact.

```sh
lab=$(mktemp -d)
mkdir "$lab/workspace" "$lab/results"
cp -R examples/iterative-ai/before/. "$lab/workspace/"
bin/axora assess --workspace "$lab/workspace" --profile secure-ai \
  --actor "Fictional assessor" --as-of 2027-01-01 --format json > "$lab/results/before.json"
bin/axora checkpoint --workspace "$lab/workspace" > "$lab/results/checkpoint.json"
cp -R examples/iterative-ai/after/. "$lab/workspace/"
bin/axora import --workspace "$lab/workspace" --kind assets \
  --file examples/iterative-ai/assets-import.csv --apply
bin/axora assess --workspace "$lab/workspace" --profile secure-ai \
  --actor "Fictional assessor" --as-of 2027-04-01 --baseline "$lab/results/before.json" \
  --format json > "$lab/results/after.json"
bin/axora diff --before "$lab/results/before.json" --after "$lab/results/after.json"
bin/axora soa --run "$lab/results/after.json"
bin/axora risk --run "$lab/results/after.json"
bin/axora roadmap --run "$lab/results/after.json"
bin/axora verify-history --workspace "$lab/workspace" --checkpoint "$lab/results/checkpoint.json"
```

The results directory is a separate location from the workspace for this demonstration; use independently protected storage for a real checkpoint. The original [SaaS example](examples/saas/) remains a full-catalogue regression fixture.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Evaluation, import, projection or validation completed; not a compliance pass |
| 2 | Invalid input, broken reference or command error |
| 3 | Strict assessment identified unresolved controls, weak confidence or accountability gaps; the run is saved. Alternatively, strict SoA output is incomplete |
| 4 | Run or external history integrity verification failed |

## Project scope and limitations

This executable MVP follows the focused assessment and reassessment workflow. The original [SPEC-00](doc/SPEC-00-founding.md) and [DESIGN-01](doc/DESIGN-01-architecture.md) describe a broader design; [DESIGN-02](doc/DESIGN-02-iterative-mvp.md) documents the narrower delivery contract. Automated mapping suggestions, a signed event-level audit ledger, further catalogues, a GUI and external integrations are deferred. Axora records review and accountability decisions, but does not authenticate identities, fetch evidence remotely, determine legal applicability or verify that a claimed risk treatment is true independently of its recorded supporting evidence.
