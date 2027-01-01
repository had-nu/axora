// Package assess evaluates declared assessment criteria, not legal conformity.
package assess

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/domain"
)

type EvidenceRef struct {
	ID              string                    `json:"id"`
	Ref             string                    `json:"ref"`
	Verification    domain.VerificationStatus `json:"verification_status"`
	Current         bool                      `json:"current"`
	VerifiedBy      string                    `json:"verified_by,omitempty"`
	VerifiedAt      string                    `json:"verified_at,omitempty"`
	CollectedAt     string                    `json:"collected_at,omitempty"`
	Limitation      string                    `json:"limitation,omitempty"`
	IntegrityStatus string                    `json:"integrity_status,omitempty"`
	ObservedSHA256  string                    `json:"observed_sha256,omitempty"`
}

type Candidate struct {
	Source          string                      `json:"source"`
	Status          domain.ImplementationStatus `json:"implementation_status"`
	Confidence      domain.AssessmentConfidence `json:"assessment_confidence"`
	Reason          string                      `json:"reason"`
	Reviewer        string                      `json:"reviewer,omitempty"`
	ReviewedAt      string                      `json:"reviewed_at,omitempty"`
	ReviewRationale string                      `json:"review_rationale,omitempty"`
	Evidence        []EvidenceRef               `json:"evidence,omitempty"`
}

type Finding struct {
	ID                         string                         `json:"id"`
	Name                       string                         `json:"name"`
	Applicability              domain.ApplicabilityStatus     `json:"applicability"`
	ApplicabilityConfidence    domain.ApplicabilityConfidence `json:"applicability_confidence"`
	ApplicabilityApprovedBy    string                         `json:"applicability_approved_by,omitempty"`
	ApplicabilityReviewedAt    string                         `json:"applicability_reviewed_at,omitempty"`
	ApplicabilityVerifiedBy    string                         `json:"applicability_verified_by,omitempty"`
	ApplicabilityVerifiedAt    string                         `json:"applicability_verified_at,omitempty"`
	ApplicabilityJustification string                         `json:"applicability_justification,omitempty"`
	Status                     domain.ImplementationStatus    `json:"implementation_status"`
	Confidence                 domain.AssessmentConfidence    `json:"assessment_confidence"`
	Reason                     string                         `json:"reason"`
	Candidates                 []Candidate                    `json:"candidates,omitempty"`
}

func unknown(source, reason string) Candidate {
	return Candidate{Source: source, Status: domain.StatusUnassessed, Confidence: domain.ConfidenceInsufficient, Reason: reason}
}

func result(source string, status domain.ImplementationStatus, confidence domain.AssessmentConfidence, reason string, refs []EvidenceRef) Candidate {
	return Candidate{Source: source, Status: status, Confidence: confidence, Reason: reason, Evidence: refs}
}

func dateValid(date string, asOf time.Time) bool {
	t, err := time.Parse(domain.DateLayout, date)
	return err == nil && !t.After(asOf)
}

// grades: 0 missing/invalid, 1 stale, 2 self-declared, 3 verified/current.
func evidence(ev domain.Evidence, id string, policy domain.EvidencePolicy, asOf time.Time) (EvidenceRef, int) {
	fresh, reason := ev.CheckFreshness(asOf, id, policy)
	ref := EvidenceRef{ID: ev.ID, Ref: ev.Ref, Verification: ev.VerificationStatus, Current: fresh, VerifiedBy: ev.VerifiedBy, VerifiedAt: ev.VerifiedAt, CollectedAt: ev.CollectedAt, Limitation: reason}
	ref.IntegrityStatus = ev.IntegrityStatus
	ref.ObservedSHA256 = ev.ObservedSHA256
	if ev.IntegrityStatus == "mismatch" || ev.IntegrityStatus == "unavailable" {
		ref.Limitation = ev.IntegrityReason
		return ref, 0
	}
	if strings.HasPrefix(reason, "evidence is stale") {
		return ref, 1
	}
	if !fresh {
		return ref, 0
	}
	if ev.LocalPath != "" && ev.IntegrityStatus != "matched" {
		ref.Limitation = "local evidence does not have a verified pinned digest"
		return ref, 1
	}
	if ev.IsVerified() {
		if !dateValid(ev.VerifiedAt, asOf) || ev.VerifiedAt < ev.CollectedAt {
			ref.Limitation = "invalid verification chronology"
			return ref, 0
		}
		return ref, 3
	}
	return ref, 2
}

// An explicit criterion can depend on multiple records; all referenced records
// must be current and verified before the criterion receives verified confidence.
func criterionEvidence(ids []string, evs []domain.Evidence, id string, policy domain.EvidencePolicy, asOf time.Time) ([]EvidenceRef, int) {
	if len(ids) == 0 {
		return nil, 0
	}
	refs := []EvidenceRef{}
	grade := 3
	for _, eid := range ids {
		found := false
		for _, ev := range evs {
			if ev.ID == eid {
				r, g := evidence(ev, id, policy, asOf)
				refs = append(refs, r)
				if g < grade {
					grade = g
				}
				found = true
				break
			}
		}
		if !found {
			grade = 0
		}
	}
	return refs, grade
}
func allEvidence(evs []domain.Evidence, id string, policy domain.EvidencePolicy, asOf time.Time) ([]EvidenceRef, int) {
	refs := []EvidenceRef{}
	grade := 0
	for _, ev := range evs {
		r, g := evidence(ev, id, policy, asOf)
		refs = append(refs, r)
		if g > grade {
			grade = g
		}
	}
	return refs, grade
}
func confidence(g int) domain.AssessmentConfidence {
	switch g {
	case 3:
		return domain.ConfidenceVerified
	case 2:
		return domain.ConfidenceSelfDeclared
	default:
		return domain.ConfidenceInsufficient
	}
}
func mappingReview(m domain.ControlMapping, asOf time.Time) bool {
	return m.Status == domain.MappingConfirmed && m.ReviewedBy != "" && strings.TrimSpace(m.Rationale) != "" && dateValid(m.ReviewedAt, asOf)
}
func single(m domain.ControlMapping, c domain.ExistingControl, policy domain.EvidencePolicy, asOf time.Time) Candidate {
	src := "mapping " + m.MappingID + " / control " + c.ID
	if !mappingReview(m, asOf) || c.LifecycleStatus != domain.LifecycleActive {
		return unknown(src, "mapping review incomplete or control inactive")
	}
	if len(m.Criteria) == 0 {
		return unknown(src, "no explicit sufficiency criteria reviewed for this mapping")
	}
	grade := 3
	var refs []EvidenceRef
	var explanations []string
	var verifiedFailure domain.ImplementationStatus
	for _, cr := range m.Criteria {
		rs, g := criterionEvidence(cr.EvidenceIDs, c.Evidences, m.AnnexAID, policy, asOf)
		refs = append(refs, rs...)
		explanations = append(explanations, fmt.Sprintf("%s: %s (%s)", cr.ID, cr.Description, cr.EvaluationState))
		if cr.EvaluationState == domain.CriterionInsufficient {
			g = 0
		}
		if g < grade {
			grade = g
		}
		if cr.EvaluationState == domain.CriterionUnmet {
			if g == 3 {
				if cr.FailureOutcome == domain.FailureOutcomeGap {
					verifiedFailure = domain.StatusGap
				} else if verifiedFailure == "" {
					verifiedFailure = domain.StatusPartial
				}
			} else if g > 0 {
				if grade > 2 {
					grade = 2
				}
			} else {
				grade = 0
			}
		}
	}
	details := strings.Join(explanations, "; ")
	if verifiedFailure != "" {
		return result(src, verifiedFailure, domain.ConfidenceVerified, "verified unmet criterion: "+details, refs)
	}
	if grade == 0 {
		return result(src, domain.StatusUnassessed, domain.ConfidenceInsufficient, "missing or insufficient evidence: "+details, refs)
	}
	if grade < 3 {
		return result(src, domain.StatusPartial, confidence(grade), "criteria not independently verified/current: "+details, refs)
	}
	if !c.Implemented.Exists {
		return result(src, domain.StatusUnassessed, domain.ConfidenceInsufficient, "assessment_conflict: met criteria but implementation recorded absent: "+details, refs)
	}
	// Low/medium effectiveness is not silently treated as full implementation.
	if c.Implemented.Effectiveness == domain.EffectivenessLow || c.Implemented.Effectiveness == domain.EffectivenessMedium {
		return result(src, domain.StatusPartial, domain.ConfidenceVerified, "implementation effectiveness not demonstrated as high: "+details, refs)
	}
	return result(src, domain.StatusCovered, domain.ConfidenceVerified, "all explicit criteria met with current verified evidence: "+details, refs)
}
func direct(d domain.DirectAssessment, policy domain.EvidencePolicy, asOf time.Time) Candidate {
	src := "direct assessment " + d.ID
	if d.AssessedBy == "" || !dateValid(d.AssessedAt, asOf) {
		return unknown(src, "observation lacks valid reviewer or date")
	}
	expires := d.ValidUntil
	if expires == "" && policy.DefaultMaxAgeDays > 0 {
		t, _ := time.Parse(domain.DateLayout, d.AssessedAt)
		expires = t.AddDate(0, 0, policy.DefaultMaxAgeDays).Format(domain.DateLayout)
	}
	if expires != "" && (expires < asOf.Format(domain.DateLayout) || expires < d.AssessedAt) {
		return unknown(src, "stale direct assessment")
	}
	refs, grade := allEvidence(d.SupportingEvidenceRefs, d.AnnexAID, policy, asOf)
	status := domain.StatusGap
	if d.Conclusion == domain.DirectPartial {
		status = domain.StatusPartial
	}
	conf := domain.ConfidenceObservationOnly
	if grade == 3 {
		conf = domain.ConfidenceVerified
	}
	return result(src, status, conf, d.Observation, refs)
}

func bundle(b domain.ControlImplementationBundle, controls map[string]domain.ExistingControl, mappings map[string]bool, policy domain.EvidencePolicy, asOf time.Time) Candidate {
	src := "bundle " + b.BundleID
	if b.Owner == "" || b.ConfirmedBy == "" || b.Rationale == "" || !dateValid(b.ConfirmedAt, asOf) {
		return unknown(src, "bundle review incomplete")
	}
	byRole := map[domain.BundleRole][]domain.ExistingControl{}
	var refs []EvidenceRef
	for _, member := range b.Members {
		c := controls[member.ControlID]
		if c.LifecycleStatus == domain.LifecycleActive && mappings[c.ID] {
			byRole[member.Role] = append(byRole[member.Role], c)
		}
	}
	grade := 3
	best := 0
	var failure domain.ImplementationStatus
	var notes []string
	for _, role := range b.RequiredRoles {
		hasCriterion := false
		for _, cr := range b.BundleCriteria {
			if cr.TargetRole == role {
				hasCriterion = true
			}
		}
		if len(byRole[role]) == 0 || !hasCriterion {
			grade = 0
			notes = append(notes, "missing active member or criterion for "+string(role))
		}
	}
	for _, cr := range b.BundleCriteria {
		g := 3
		if len(cr.EvidenceRefs) == 0 {
			g = 0
		}
		for _, ref := range cr.EvidenceRefs {
			found := false
			for _, c := range byRole[cr.TargetRole] {
				if c.ID != ref.ControlID {
					continue
				}
				rs, cg := criterionEvidence([]string{ref.EvidenceID}, c.Evidences, b.AnnexAID, policy, asOf)
				refs = append(refs, rs...)
				if cr.EvaluationState != domain.CriterionUnmet && !c.Implemented.Exists {
					cg = 0
				}
				if cg < g {
					g = cg
				}
				found = true
			}
			if !found {
				g = 0
			}
		}
		if cr.EvaluationState == domain.CriterionInsufficient {
			g = 0
		}
		notes = append(notes, cr.CriterionID+": "+cr.Description+" ("+string(cr.TargetRole)+", "+string(cr.EvaluationState)+")")
		if g > best {
			best = g
		}
		if g < grade {
			grade = g
		}
		if cr.EvaluationState == domain.CriterionUnmet && g == 3 {
			outcome := cr.FailureOutcome
			if outcome == "" {
				outcome = b.FailureOutcome
			}
			if outcome == domain.FailureOutcomeGap {
				failure = domain.StatusGap
			} else if failure == "" {
				failure = domain.StatusPartial
			}
		} else if cr.EvaluationState == domain.CriterionUnmet && g > 0 && grade > 2 {
			grade = 2
		}
	}
	reason := strings.Join(notes, "; ")
	if failure != "" {
		return result(src, failure, domain.ConfidenceVerified, "verified unmet bundle criterion: "+reason, refs)
	}
	if grade == 3 {
		return result(src, domain.StatusCovered, domain.ConfidenceVerified, "explicit bundle criteria met: "+reason, refs)
	}
	if best == 0 {
		return result(src, domain.StatusUnassessed, domain.ConfidenceInsufficient, "bundle degraded; evidence insufficient: "+reason, refs)
	}
	if grade == 0 {
		return result(src, domain.StatusPartial, domain.ConfidenceInsufficient, "bundle degraded; required role or criterion unresolved: "+reason, refs)
	}
	return result(src, domain.StatusPartial, confidence(grade), "bundle degraded; evidence stale or unverified: "+reason, refs)
}

// Evaluate is catalogue-driven and deterministic for a fixed workspace and date.
// The caller must reject structural validation errors first.
func Evaluate(ws domain.Workspace, cat *catalog.Catalogue, asOf time.Time) []Finding {
	controls := map[string]domain.ExistingControl{}
	soa := map[string]domain.SoAEntry{}
	for _, c := range ws.Controls {
		controls[c.ID] = c
	}
	for _, s := range ws.SoA {
		soa[s.AnnexAID] = s
	}
	out := make([]Finding, 0, len(cat.Controls))
	for _, req := range cat.Controls {
		s := soa[req.ID]
		f := Finding{ID: req.ID, Name: req.Name, Applicability: s.Applicability, ApplicabilityConfidence: domain.ApplicabilityConfUnassessed, ApplicabilityJustification: s.Justification, ApplicabilityApprovedBy: s.ApprovedBy, ApplicabilityReviewedAt: s.ReviewedAt, ApplicabilityVerifiedBy: s.VerifiedBy, ApplicabilityVerifiedAt: s.VerifiedAt, Status: domain.StatusUnassessed, Confidence: domain.ConfidenceInsufficient}
		if f.Applicability == "" {
			f.Applicability = domain.ApplicabilityUnassessed
		}
		if f.Applicability == domain.ApplicabilityUnassessed {
			f.Reason = "applicability not assessed"
			out = append(out, f)
			continue
		}
		approved := strings.TrimSpace(s.ApprovedBy) != "" && dateValid(s.ReviewedAt, asOf) && strings.TrimSpace(s.Justification) != ""
		if approved {
			f.ApplicabilityConfidence = domain.ApplicabilityConfApprovedUnverif
		}
		if approved && strings.TrimSpace(s.VerifiedBy) != "" && !strings.EqualFold(strings.TrimSpace(s.VerifiedBy), strings.TrimSpace(s.ApprovedBy)) && dateValid(s.VerifiedAt, asOf) && s.VerifiedAt >= s.ReviewedAt {
			f.ApplicabilityConfidence = domain.ApplicabilityConfDecisionVerified
		}
		if f.Applicability == domain.ApplicabilityExcluded {
			if approved {
				f.Status = domain.StatusNotApplicable
				f.Confidence = domain.ConfidenceNotApplicable
				f.Reason = "exclusion approved; independent verification recorded separately"
			} else {
				f.Applicability = domain.ApplicabilityApplicable
				f.Reason = "unjustified exclusion: assessment required"
			}
			out = append(out, f)
			continue
		}
		confirmed := map[string]bool{}
		mappingCount := 0
		directCount := 0
		bundleCount := 0
		bundleMembers := map[string]bool{}
		for _, b := range ws.Bundles {
			if b.AnnexAID == req.ID && b.LifecycleStatus == domain.LifecycleActive {
				for _, m := range b.Members {
					bundleMembers[m.ControlID] = true
				}
			}
		}
		for _, m := range ws.Mappings {
			if m.AnnexAID == req.ID && m.Status == domain.MappingConfirmed {
				mappingCount++
				if mappingReview(m, asOf) {
					confirmed[m.ControlID] = true
				}
				// A declared complementary bundle cannot be bypassed through one of its members.
				if !bundleMembers[m.ControlID] {
					candidate := single(m, controls[m.ControlID], ws.Config.EvidencePolicy, asOf)
					candidate.Reviewer = m.ReviewedBy
					candidate.ReviewedAt = m.ReviewedAt
					candidate.ReviewRationale = m.Rationale
					f.Candidates = append(f.Candidates, candidate)
				}
			}
		}
		for _, b := range ws.Bundles {
			if b.AnnexAID == req.ID && b.LifecycleStatus == domain.LifecycleActive {
				bundleCount++
				candidate := bundle(b, controls, confirmed, ws.Config.EvidencePolicy, asOf)
				candidate.Reviewer = b.ConfirmedBy
				candidate.ReviewedAt = b.ConfirmedAt
				candidate.ReviewRationale = b.Rationale
				f.Candidates = append(f.Candidates, candidate)
			}
		}
		for _, d := range ws.DirectAssessments {
			if d.AnnexAID == req.ID && d.LifecycleStatus == domain.LifecycleActive {
				directCount++
				candidate := direct(d, ws.Config.EvidencePolicy, asOf)
				candidate.Reviewer = d.AssessedBy
				candidate.ReviewedAt = d.AssessedAt
				f.Candidates = append(f.Candidates, candidate)
			}
		}
		sort.SliceStable(f.Candidates, func(i, j int) bool { return f.Candidates[i].Source < f.Candidates[j].Source })
		f.Reason = "insufficient information to conclude: no confirmed assessment or mapping"
		if directCount > 1 || (directCount > 0 && mappingCount+bundleCount > 0) {
			f.Reason = "assessment_conflict: resolve active contradictory assessment paths"
		} else {
			// Verified complete candidates are sufficient per the founding design;
			// retain all candidate results and never pool attributes implicitly.
			rank := map[domain.ImplementationStatus]int{domain.StatusUnassessed: 0, domain.StatusGap: 1, domain.StatusPartial: 2, domain.StatusCovered: 3}
			confRank := map[domain.AssessmentConfidence]int{domain.ConfidenceInsufficient: 0, domain.ConfidenceSelfDeclared: 1, domain.ConfidenceObservationOnly: 2, domain.ConfidenceVerified: 3}
			best := -1
			for i, c := range f.Candidates {
				if best < 0 || (c.Status == domain.StatusCovered && f.Candidates[best].Status != domain.StatusCovered) || (f.Candidates[best].Status != domain.StatusCovered && (confRank[c.Confidence] > confRank[f.Candidates[best].Confidence] || (confRank[c.Confidence] == confRank[f.Candidates[best].Confidence] && rank[c.Status] > rank[f.Candidates[best].Status]))) {
					best = i
				}
			}
			if best >= 0 {
				c := f.Candidates[best]
				f.Status = c.Status
				f.Confidence = c.Confidence
				f.Reason = c.Source + ": " + c.Reason
			}
		}
		out = append(out, f)
	}
	return out
}
