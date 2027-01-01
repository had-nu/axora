# axora

An offline, evidence-based control assessment instrument for security consultants. Axora organises assessment inputs, validates mappings and evaluates declared evidence-backed criteria. It does not certify an organisation, establish legal compliance or replace professional judgement.

The first executable increment focuses on ISO/IEC 27001:2022 Annex A (93 controls). The assessment engine iterates over the reference catalogue; it is not a collection of hard-coded control tests. Clauses 4–10 are outside this increment.

## Build and use

Requires Go 1.24 or later. No service, database or API is required at runtime.

```sh
go build -trimpath -o bin/axora ./cmd/axora
go test ./...
bin/axora init --workspace ./client --organisation "Example Ltd" --scope "Cloud SaaS operations"
bin/axora validate --workspace ./client
bin/axora assess --workspace ./client --actor "Reviewer" --format markdown
```

The workspace must be new or empty for initialisation. Review the illustrative risk matrix, authority policy and evidence freshness defaults before entering engagement data. All 93 SoA entries begin unassessed. The tool does not silently infer applicability.

### A runnable fictional example

```sh
bin/axora validate --workspace examples/saas
bin/axora assess --workspace examples/saas --actor "Fictional assessor" --as-of 2027-01-01 --format markdown
```

The example intentionally includes a verified covered control, partially implemented controls, self-declared and stale records, an unsupported mapping, direct observations and an accountability gap. The other controls remain unassessed. The synthetic evidence files are for demonstration only. The tool prints the saved run file path to stderr; pass that exact path to:

```sh
bin/axora report --run PATH_TO_RUN.json --format csv
```

Formats: `text`, `markdown`, `json`, `csv`. The output separates applicability, implementation and assessment confidence. The `text` and Markdown renderings share an intentionally simple, readable table. JSON and CSV retain provenance. Every report states its scope.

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
```

Evidence IDs must refer to the **same** mapped control. A criterion marked `unmet` must declare a `failure_outcome` of `gap` or `partial`. A mapping without criteria does not establish coverage. Suggested mappings never count. Missing, stale and self-declared evidence are distinguished. A recorded observation may substantiate a direct gap or partial assessment, but cannot establish full coverage. Explicit complementary bundles honour declared roles and criteria. Each bundle criterion binds its evidence through `evidence_refs: [{control_id: CTRL-1, evidence_id: EV-1}]` from the target role; attributes from separate controls are not implicitly pooled.

Each assessment writes a non-overwritten JSON record under `.axora/runs/`, incorporating the exact workspace-byte digest, catalogue digest, reference date, assessor identity, candidate decisions and evidence references, together with a structured snapshot of the workspace inputs. JSON run records may contain sensitive engagement data; review before sharing. Reports can be regenerated from that record. Its SHA-256 detects accidental modification, but a person able to rewrite the file can also recalculate the digest; external anchoring is not implemented. Evidence references are not opened or authenticated by Axora. Verification metadata records the assessor's judgement.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | Evaluation or validation completed; not a compliance pass |
| 2 | Invalid input, broken reference or command error |
| 3 | Strict assessment identified an unassessed control, insufficient or self-declared confidence, or an accountability gap; the run is still saved |
| 4 | Historical run could not be read or its integrity check failed |

## Project scope

This is the initial functional core, not the complete founding MVP. Risk/treatment declarations are structurally validated by the existing domain code but are not used to increase coverage or determine risk disposition. Suggestion generation, dedicated SoA/risk/roadmap exports, historical snapshot comparison and external audit-ledger checkpoints remain planned.

See [SPEC-00](doc/SPEC-00-founding.md) and [DESIGN-01](doc/DESIGN-01-architecture.md) for the broader intended MVP. The criteria addition in this increment makes the original requirement for human-reviewed sufficiency explicit in YAML.
