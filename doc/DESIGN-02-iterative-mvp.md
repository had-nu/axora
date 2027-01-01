# DESIGN-02 — Iterative assessment MVP

This increment implements the focused workflow agreed after the foundational specification. It preserves the separation of implementation, applicability, confidence and risk disposition.

## Design decisions

- **Assessment unit:** an optional, explicitly named profile defines a subset of catalogue controls. The default continues to assess the full catalogue. Profiles do not grant exclusions. The run carries the profile definition, catalogue count, input digest and scope statement.
- **Evidence identity:** evidence IDs are qualified by owner type and ID. Local artefacts are explicitly declared and hashed once per assessment, bounded to local workspace files. Expected digests are entered by the assessor, and mismatch/unavailability lowers evidential sufficiency. An observed unpinned digest is not verification. Reference-only evidence maintains its human-declared verification status.
- **History:** assessment records remain write-once at the application level. A comparison is an explicit operation between two verified run records; it preserves exact before/after values and identifies changed basis, scope, catalogue, confidence, criteria and artefact bytes. A prior baseline may be supplied during assessment to flag omissions and reject reuse of closed identifiers. External checkpoint manifests detect missing or changed previously anchored runs, but are not signed ledgers.
- **Risk and treatment:** separate read-only projections use the same historical workspace, ordinal risk policy, declared residual risk and evidence register. Neither a score nor an accepted risk manufactures implementation coverage. Effectiveness, authorisation, implementation, review dates and dependencies determine the derived disposition. The roadmap retains unresolved decisions and prioritises explicit actions; the analyst creates missing risk records.
- **CSV intake:** imports add assets, controls or control evidence with a strict header contract, preview and explicit apply. They do not update existing identities or invent mappings. Exports retain the active inventory and remain spreadsheet-safe. The source YAML is versionable and the single updated YAML file is replaced after validation.

## Acceptance case

The fictional AI assistant engagement under `examples/iterative-ai` uses identical profile and catalogue across two assessments separated by three months. The expected second run contains:

| Control | Before | After | Evidence/context |
|---|---|---|---|
| A.8.25 | gap, verified | covered, verified | Updated security-review record, explicitly pinned and reviewed |
| A.8.10 | covered, verified | unassessed, insufficient | Local artefact bytes changed without a matching expected digest |
| A.8.28 | covered, verified | partial, insufficient | Same bytes, stale collected evidence |
| A.5.34 | gap, observation only | gap, observation only | Renewed assessor observation; accepted risk does not change control state |

The comparison is directly comparable under the same scope and engine. A fixture treatment progresses from approved/unimplemented to implemented/effective using a reviewed evidence record. The risk remains distinct from the covered control. An imported asset is recorded as an inventory addition, not a control improvement. A checkpoint of the initial run is verifiable after adding the second run, and deleting the initial run is detected.

## Explicit boundaries

The initial executable core is complete for this defined subset of the founding specification. The engine is not an evidence collection service, a legal compliance calculator or a platform for automatic approvals. Full normative text, additional control catalogues, automatic suggestion generation, signed event-level ledgers and integrations remain deferred. The full snapshots may contain sensitive client data; assessors must protect them and retain the actual evidence separately. A locally stored hash without an independently protected baseline is not tamper-proof.
