package report

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/had-nu/axora/internal/ui"
	"io"
	"reflect"
	"sort"
	"strings"

	"github.com/had-nu/axora/internal/assess"
	"github.com/had-nu/axora/internal/domain"
	"github.com/had-nu/axora/internal/workspace"
)

type Change struct {
	Kind           string          `json:"kind"`
	ID             string          `json:"id"`
	Classification string          `json:"classification"`
	Fields         []string        `json:"changed_fields,omitempty"`
	Before         json.RawMessage `json:"before,omitempty"`
	After          json.RawMessage `json:"after,omitempty"`
}
type Comparison struct {
	BeforeRun          string   `json:"before_run_sha256"`
	AfterRun           string   `json:"after_run_sha256"`
	BeforeDate         string   `json:"before_date"`
	AfterDate          string   `json:"after_date"`
	Comparable         bool     `json:"directly_comparable"`
	Limitations        []string `json:"limitations"`
	BeforeControlCount int      `json:"before_control_count"`
	AfterControlCount  int      `json:"after_control_count"`
	Changes            []Change `json:"changes"`
}

func raw(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return b
}
func fields(a, b any) []string {
	var x, y map[string]json.RawMessage
	_ = json.Unmarshal(raw(a), &x)
	_ = json.Unmarshal(raw(b), &y)
	seen := map[string]bool{}
	var out []string
	for k, v := range x {
		seen[k] = true
		if !reflect.DeepEqual(v, y[k]) {
			out = append(out, k)
		}
	}
	for k := range y {
		if !seen[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
func change(kind, id, classification string, a, b any) Change {
	return Change{Kind: kind, ID: id, Classification: classification, Fields: fields(a, b), Before: raw(a), After: raw(b)}
}
func unionKeys[V any](a, b map[string]V) []string {
	set := map[string]bool{}
	for k := range a {
		set[k] = true
	}
	for k := range b {
		set[k] = true
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
func findings(r Run) map[string]assess.Finding {
	m := map[string]assess.Finding{}
	for _, f := range r.Findings {
		m[f.ID] = f
	}
	return m
}
func evidenceRecords(r Run) map[string]workspace.EvidenceRecord {
	m := map[string]workspace.EvidenceRecord{}
	for _, e := range r.EvidenceRegister {
		// Encode the tuple unambiguously, even if a consultant uses punctuation in IDs.
		key, _ := json.Marshal([]string{e.OwnerType, e.OwnerID, e.EvidenceID})
		m[string(key)] = e
	}
	return m
}
func criterionBasis(w domain.Workspace, id string) []string {
	var rows []string
	for _, m := range w.Mappings {
		if m.AnnexAID == id && m.Status == domain.MappingConfirmed {
			for _, c := range m.Criteria {
				rows = append(rows, fmt.Sprintf("mapping/%s/%s/%s/%s/%s", m.MappingID, m.ControlID, c.ID, c.Description, c.FailureOutcome))
			}
		}
	}
	for _, b := range w.Bundles {
		if b.AnnexAID == id && b.LifecycleStatus == domain.LifecycleActive {
			for _, c := range b.BundleCriteria {
				rows = append(rows, fmt.Sprintf("bundle/%s/%s/%s/%s/%s", b.BundleID, c.CriterionID, c.Description, c.TargetRole, c.FailureOutcome))
			}
		}
	}
	for _, a := range w.DirectAssessments {
		if a.AnnexAID == id && a.LifecycleStatus == domain.LifecycleActive {
			rows = append(rows, "direct_assessment/"+a.ID)
		}
	}
	sort.Strings(rows)
	return rows
}

func profileID(r Run) string {
	if r.Profile == nil {
		return "all"
	}
	return r.Profile.ID
}

type lifecycleEntity struct {
	Kind       string
	ID         string
	Status     domain.LifecycleStatus
	Record     any
	Transition *domain.LifecycleTransition
}

func entityKey(kind, id string) string { b, _ := json.Marshal([]string{kind, id}); return string(b) }
func entities(w domain.Workspace) map[string]lifecycleEntity {
	m := map[string]lifecycleEntity{}
	add := func(kind, id string, status domain.LifecycleStatus, v any, tr *domain.LifecycleTransition) {
		m[entityKey(kind, id)] = lifecycleEntity{kind, id, status, v, tr}
	}
	for _, x := range w.Assets {
		add("asset", x.ID, x.LifecycleStatus, x, x.Transition)
	}
	for _, x := range w.Controls {
		add("control", x.ID, x.LifecycleStatus, x, x.Transition)
	}
	for _, x := range w.Bundles {
		add("bundle", x.BundleID, x.LifecycleStatus, x, x.Transition)
	}
	for _, x := range w.Risks {
		add("risk", x.ID, x.LifecycleStatus, x, x.Transition)
	}
	for _, x := range w.DirectAssessments {
		add("direct_assessment", x.ID, x.LifecycleStatus, x, x.Transition)
	}
	for _, x := range w.Mappings {
		add("mapping", x.MappingID, domain.LifecycleStatus(x.Status), x, nil)
	}
	for _, x := range w.Treatments {
		add("treatment", x.ID, domain.LifecycleStatus(x.DecisionStatus), x, nil)
	}
	return m
}
func tombstones(w domain.Workspace) map[string]domain.LifecycleTombstone {
	m := map[string]domain.LifecycleTombstone{}
	for _, x := range w.Tombstones {
		m[entityKey(string(x.EntityType), x.EntityID)] = x
	}
	return m
}
func active(s domain.LifecycleStatus) bool {
	return s == domain.LifecycleActive || s == domain.LifecycleOpen
}
func validTombstone(t domain.LifecycleTombstone, asOf string) bool {
	if strings.TrimSpace(t.Reason) == "" || strings.TrimSpace(t.Actor) == "" || !decisionDate(t.TransitionedAt, asOf) || active(t.FinalStatus) {
		return false
	}
	tr := domain.LifecycleTransition{Reason: t.Reason, Actor: t.Actor, TransitionedAt: t.TransitionedAt}
	return domain.ValidateEntityLifecycle(t.EntityType, t.FinalStatus, &tr) == nil
}

// Compare runs without recomputing either assessment. Scope or engine changes
// are reported separately and never labelled progress towards coverage.
func Compare(a, b Run) (Comparison, error) {
	if !a.Verify() || !b.Verify() {
		return Comparison{}, fmt.Errorf("source run hash mismatch")
	}
	if a.AsOf > b.AsOf {
		return Comparison{}, fmt.Errorf("after assessment precedes before assessment")
	}
	if a.Organisation.Name != b.Organisation.Name {
		return Comparison{}, fmt.Errorf("organisation names differ; not the same engagement")
	}
	ae, be := a.Inputs.Config.EngagementID, b.Inputs.Config.EngagementID
	if ae != be && ae != "" && be != "" {
		return Comparison{}, fmt.Errorf("engagement identifiers differ")
	}
	d := Comparison{BeforeRun: a.RunHash, AfterRun: b.RunHash, BeforeDate: a.AsOf, AfterDate: b.AsOf, BeforeControlCount: len(a.Findings), AfterControlCount: len(b.Findings), Comparable: true}
	limit := func(msg string) { d.Comparable = false; d.Limitations = append(d.Limitations, msg) }
	if ae == "" || be == "" {
		d.Limitations = append(d.Limitations, "Engagement identity is based on the declared organisation name; no stable engagement ID in at least one source.")
	}
	if a.CatalogueID != b.CatalogueID || a.CatalogueSHA256 != b.CatalogueSHA256 || a.CatalogueVersion != b.CatalogueVersion {
		limit("Catalogue identity or version changed; control rows are not directly comparable.")
	}
	if a.EngineVersion != b.EngineVersion || a.SchemaVersion != b.SchemaVersion {
		limit("Assessment engine or schema changed; result classifications may reflect changed semantics.")
	}
	if profileID(a) != profileID(b) || !reflect.DeepEqual(a.Profile, b.Profile) || a.Organisation.ScopeStatement != b.Organisation.ScopeStatement {
		limit("Profile or organisation scope changed; additions and removals are scope changes, not implementation progress.")
		d.Changes = append(d.Changes, change("configuration", "profile", "assessment_scope_changed", a.Profile, b.Profile))
	}
	if !reflect.DeepEqual(a.Inputs.Config.EvidencePolicy, b.Inputs.Config.EvidencePolicy) {
		limit("Evidence freshness policy changed; changes may reflect revised confidence rules.")
	}
	av, bv := findings(a), findings(b)
	if len(av) != len(a.Findings) || len(bv) != len(b.Findings) {
		return Comparison{}, fmt.Errorf("duplicate finding IDs")
	}
	keys := unionKeys(av, bv)
	for _, id := range keys {
		_, x := av[id]
		_, y := bv[id]
		if !x || !y {
			if d.Comparable {
				limit("Control set changed; added or removed rows are not coverage changes.")
			}
			break
		}
	}
	// Each changed result retains both complete source findings.
	for _, id := range keys {
		x, xok := av[id]
		y, yok := bv[id]
		if !xok {
			d.Changes = append(d.Changes, change("finding", id, "entered_assessment_scope", nil, y))
			continue
		}
		if !yok {
			d.Changes = append(d.Changes, change("finding", id, "left_assessment_scope", x, nil))
			continue
		}
		if reflect.DeepEqual(x, y) {
			continue
		}
		classification := "assessment_record_changed"
		if !d.Comparable {
			classification = "changed_under_different_basis"
		} else if !reflect.DeepEqual(criterionBasis(a.Inputs, id), criterionBasis(b.Inputs, id)) {
			classification = "assessment_criteria_changed"
		} else if x.Applicability != y.Applicability {
			classification = "applicability_changed"
		} else if x.Status != y.Status {
			classification = "implementation_assessment_changed"
			ranks := map[domain.ImplementationStatus]int{domain.StatusGap: 1, domain.StatusPartial: 2, domain.StatusCovered: 3}
			if x.Confidence == domain.ConfidenceVerified && y.Confidence == domain.ConfidenceVerified && ranks[x.Status] > 0 && ranks[y.Status] > 0 {
				if ranks[y.Status] > ranks[x.Status] {
					classification = "verified_assessment_improved"
				} else {
					classification = "verified_assessment_regressed"
				}
			}
		} else if x.Confidence != y.Confidence {
			classification = "confidence_changed"
		}
		d.Changes = append(d.Changes, change("finding", id, classification, x, y))
	}
	if a.EvidenceRegister == nil && a.CatalogueTotal == 0 {
		d.Limitations = append(d.Limitations, "Earlier run has no file-integrity register; a recorded digest is not evidence that bytes changed before this baseline.")
	}
	em1, em2 := evidenceRecords(a), evidenceRecords(b)
	for _, id := range unionKeys(em1, em2) {
		x, xok := em1[id]
		y, yok := em2[id]
		if !xok {
			d.Changes = append(d.Changes, change("evidence", id, "evidence_record_added_or_newly_observed", nil, y))
			continue
		}
		if !yok {
			d.Changes = append(d.Changes, change("evidence", id, "evidence_record_removed_or_out_of_scope", x, nil))
			continue
		}
		if reflect.DeepEqual(x, y) {
			continue
		}
		label := "evidence_metadata_changed"
		if x.ObservedSHA256 != "" && y.ObservedSHA256 != "" && x.ObservedSHA256 != y.ObservedSHA256 {
			label = "observed_evidence_bytes_changed"
		}
		if x.IntegrityStatus != y.IntegrityStatus && label == "evidence_metadata_changed" {
			label = "evidence_integrity_status_changed"
		}
		d.Changes = append(d.Changes, change("evidence", id, label, x, y))
	}
	if !reflect.DeepEqual(a.Inputs.Config.RiskMatrix, b.Inputs.Config.RiskMatrix) {
		d.Changes = append(d.Changes, change("configuration", "risk_matrix", "risk_policy_changed", a.Inputs.Config.RiskMatrix, b.Inputs.Config.RiskMatrix))
	}
	if !reflect.DeepEqual(a.Inputs.Config.EvidencePolicy, b.Inputs.Config.EvidencePolicy) {
		d.Changes = append(d.Changes, change("configuration", "evidence_policy", "evidence_policy_changed", a.Inputs.Config.EvidencePolicy, b.Inputs.Config.EvidencePolicy))
	}
	old, new := entities(a.Inputs), entities(b.Inputs)
	tOld, tNew := tombstones(a.Inputs), tombstones(b.Inputs)
	for _, k := range unionKeys(old, new) {
		x, xok := old[k]
		y, yok := new[k]
		if !xok {
			label := "record_added"
			if _, closed := tOld[k]; closed && active(y.Status) {
				label = "closed_id_reused_detected"
			}
			d.Changes = append(d.Changes, change(y.Kind, y.ID, label, nil, y.Record))
			continue
		}
		if !yok {
			label := "silent_removal_detected"
			if t, ok := tNew[k]; ok && validTombstone(t, b.AsOf) {
				label = "removal_with_recorded_tombstone"
			}
			d.Changes = append(d.Changes, change(x.Kind, x.ID, label, x.Record, nil))
			continue
		}
		if reflect.DeepEqual(x.Record, y.Record) {
			continue
		}
		label := "record_changed"
		if _, closed := tOld[k]; (closed || (!active(x.Status) && x.Kind != "mapping" && x.Kind != "treatment")) && active(y.Status) {
			label = "closed_id_reused_detected"
		} else if active(x.Status) && !active(y.Status) {
			if y.Transition != nil && strings.TrimSpace(y.Transition.Reason) != "" && strings.TrimSpace(y.Transition.Actor) != "" && decisionDate(y.Transition.TransitionedAt, b.AsOf) {
				label = "recorded_lifecycle_transition"
			} else if y.Kind != "mapping" && y.Kind != "treatment" {
				label = "unsubstantiated_lifecycle_transition"
			}
		}
		d.Changes = append(d.Changes, change(y.Kind, y.ID, label, x.Record, y.Record))
	}
	for _, k := range unionKeys(tOld, tNew) {
		x, xok := tOld[k]
		y, yok := tNew[k]
		if !xok {
			d.Changes = append(d.Changes, change("tombstone", k, "tombstone_added", nil, y))
			continue
		}
		if !yok {
			d.Changes = append(d.Changes, change("tombstone", k, "tombstone_removed_detected", x, nil))
			continue
		}
		if !reflect.DeepEqual(x, y) {
			d.Changes = append(d.Changes, change("tombstone", k, "tombstone_altered_detected", x, y))
		}
	}
	riskBefore, e1 := BuildRisk(a)
	riskAfter, e2 := BuildRisk(b)
	if e1 == nil && e2 == nil {
		ar, br := map[string]RiskRow{}, map[string]RiskRow{}
		for _, x := range riskBefore.Rows {
			ar[x.Risk.ID] = x
		}
		for _, x := range riskAfter.Rows {
			br[x.Risk.ID] = x
		}
		for _, id := range unionKeys(ar, br) {
			x, xok := ar[id]
			y, yok := br[id]
			if !xok || !yok {
				continue
			}
			if x.Disposition != y.Disposition || x.InherentScore != y.InherentScore || x.InherentBand != y.InherentBand {
				d.Changes = append(d.Changes, change("risk_projection", id, "risk_disposition_or_score_changed", x, y))
			}
		}
		d.Limitations = append(d.Limitations, "Risk projections are derived from both source snapshots using the current treatment evaluation rules.")
	} else {
		d.Limitations = append(d.Limitations, "Risk projections unavailable for at least one source run.")
	}
	d.Limitations = append(d.Limitations, "A verified assessment change documents a change in the recorded evaluation, not proof of the cause or of remediation effectiveness. Source run hashes are locally verifiable; external checkpoints are needed to detect rewriting or deletion of history.")
	return d, nil
}

func RenderDiff(w io.Writer, d Comparison, format string) error {
	format = ui.Format(w, format, "markdown")
	if format == "text" {
		return renderDiffText(w, d)
	}
	switch format {
	case "json":
		e := json.NewEncoder(w)
		e.SetIndent("", "  ")
		return e.Encode(d)
	case "csv":
		c := csv.NewWriter(w)
		if err := c.Write([]string{"before_run", "after_run", "comparable", "kind", "id", "classification", "changed_fields", "before_json", "after_json", "limitations"}); err != nil {
			return err
		}
		for _, x := range d.Changes {
			row := []string{d.BeforeRun, d.AfterRun, fmt.Sprint(d.Comparable), x.Kind, x.ID, x.Classification, strings.Join(x.Fields, "; "), string(x.Before), string(x.After), strings.Join(d.Limitations, "; ")}
			for i := range row {
				row[i] = spreadsheet(row[i])
			}
			if err := c.Write(row); err != nil {
				return err
			}
		}
		c.Flush()
		return c.Error()
	case "text", "markdown":
		var b strings.Builder
		fmt.Fprintf(&b, "# Assessment comparison\n\nBefore: %s (%s)\n\nAfter: %s (%s)\n\nDirectly comparable: %t | Controls before: %d | Controls after: %d | Changed records: %d\n\n", d.BeforeDate, d.BeforeRun, d.AfterDate, d.AfterRun, d.Comparable, d.BeforeControlCount, d.AfterControlCount, len(d.Changes))
		for _, x := range d.Limitations {
			fmt.Fprintf(&b, "- %s\n", md(x))
		}
		fmt.Fprintln(&b, "\n| Record type | ID | Change classification | Changed fields |\n|---|---|---|---|")
		for _, x := range d.Changes {
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", md(x.Kind), md(x.ID), md(x.Classification), md(strings.Join(x.Fields, ", ")))
		}
		fmt.Fprintln(&b, "\n## Assessment, evidence and risk transitions")
		for _, x := range d.Changes {
			switch x.Kind {
			case "finding":
				var a, bf assess.Finding
				if json.Unmarshal(x.Before, &a) == nil && json.Unmarshal(x.After, &bf) == nil {
					fmt.Fprintf(&b, "- %s: %s (%s) → %s (%s). Before: %s. After: %s.\n", md(x.ID), a.Status, a.Confidence, bf.Status, bf.Confidence, md(a.Reason), md(bf.Reason))
					observed := map[string]bool{}
					for _, candidate := range bf.Candidates {
						for _, ev := range candidate.Evidence {
							if ev.Limitation != "" {
								key := ev.ID + " / " + ev.Limitation
								if !observed[key] {
									observed[key] = true
									fmt.Fprintf(&b, "  - %s: %s\n", md(ev.ID), md(ev.Limitation))
								}
							}
						}
					}
				}
			case "evidence":
				var a, bf workspace.EvidenceRecord
				if json.Unmarshal(x.Before, &a) == nil && json.Unmarshal(x.After, &bf) == nil {
					fmt.Fprintf(&b, "- %s/%s: integrity %s → %s; SHA-256 %s → %s. %s\n", md(bf.OwnerID), md(bf.EvidenceID), md(a.IntegrityStatus), md(bf.IntegrityStatus), md(a.ObservedSHA256), md(bf.ObservedSHA256), md(bf.Limitation))
				}
			case "risk_projection":
				var a, bf RiskRow
				if json.Unmarshal(x.Before, &a) == nil && json.Unmarshal(x.After, &bf) == nil {
					fmt.Fprintf(&b, "- %s: risk disposition %s → %s; inherent score %d → %d.\n", md(x.ID), a.Disposition, bf.Disposition, a.InherentScore, bf.InherentScore)
				}
			}
		}
		fmt.Fprintln(&b, "\nUse JSON or CSV for exact before/after record values.")
		_, err := io.WriteString(w, b.String())
		return err
	default:
		return fmt.Errorf("unsupported format %q", format)
	}
}
