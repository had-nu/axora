package domain

import (
	"fmt"
	"time"
)

// DateLayout is the canonical ISO-8601 calendar date format used across Axora inputs.
const DateLayout = "2006-01-02"

// Evidence represents a concrete artefact referenced by an ExistingControl or a
// DirectAssessment's supporting_evidence_refs.
//
// Importantly, the mere presence of an Evidence reference never implies that the
// evidence has been verified; VerificationStatus must explicitly reach
// VerificationVerified with VerifiedBy and VerifiedAt populated.
type Evidence struct {
	ID                 string             `yaml:"id" json:"id"`
	Type               string             `yaml:"type" json:"type"`
	Ref                string             `yaml:"ref" json:"ref"`
	CollectedAt        string             `yaml:"collected_at,omitempty" json:"collected_at,omitempty"`
	MaxAgeDays         int                `yaml:"max_age_days,omitempty" json:"max_age_days,omitempty"`
	VerificationStatus VerificationStatus `yaml:"verification_status" json:"verification_status"`
	VerifiedBy         string             `yaml:"verified_by,omitempty" json:"verified_by,omitempty"`
	VerifiedAt         string             `yaml:"verified_at,omitempty" json:"verified_at,omitempty"`
	Notes              string             `yaml:"notes,omitempty" json:"notes,omitempty"`
	LocalPath          string             `yaml:"local_path,omitempty" json:"local_path,omitempty"`
	ExpectedSHA256     string             `yaml:"sha256,omitempty" json:"sha256,omitempty"`
	// Observed integrity fields are populated from local files, never accepted from YAML.
	IntegrityStatus string `yaml:"-" json:"-"`
	ObservedSHA256  string `yaml:"-" json:"-"`
	IntegrityReason string `yaml:"-" json:"-"`
}

// EvidencePolicy configures default freshness expectations in axora.yaml.
type EvidencePolicy struct {
	DefaultMaxAgeDays int            `yaml:"default_max_age_days" json:"default_max_age_days"`
	ByControlMaxAge   map[string]int `yaml:"by_control_max_age,omitempty" json:"by_control_max_age,omitempty"`
	ByTypeMaxAge      map[string]int `yaml:"by_type_max_age,omitempty" json:"by_type_max_age,omitempty"`
}

// IsVerified reports whether the evidence has been independently verified rather
// than merely self-declared or referenced.
func (e Evidence) IsVerified() bool {
	return e.VerificationStatus == VerificationVerified && e.VerifiedBy != "" && e.VerifiedAt != ""
}

// EffectiveMaxAgeDays resolves the applicable age threshold for this evidence item
// in precedence order: evidence override > per-control policy > per-type policy > workspace default.
func (e Evidence) EffectiveMaxAgeDays(annexAID string, policy EvidencePolicy) int {
	if e.MaxAgeDays > 0 {
		return e.MaxAgeDays
	}
	if annexAID != "" && policy.ByControlMaxAge != nil {
		if days, ok := policy.ByControlMaxAge[annexAID]; ok && days > 0 {
			return days
		}
	}
	if e.Type != "" && policy.ByTypeMaxAge != nil {
		if days, ok := policy.ByTypeMaxAge[e.Type]; ok && days > 0 {
			return days
		}
	}
	return policy.DefaultMaxAgeDays
}

// CheckFreshness evaluates whether the evidence has a valid collection date and
// falls within its applicable freshness window as of refTime.
func (e Evidence) CheckFreshness(asOf time.Time, annexAID string, policy EvidencePolicy) (bool, string) {
	if e.CollectedAt == "" {
		return false, "missing collected_at date"
	}
	collected, err := time.Parse(DateLayout, e.CollectedAt)
	if err != nil {
		return false, fmt.Sprintf("invalid collected_at date %q", e.CollectedAt)
	}
	if collected.After(asOf) {
		return false, fmt.Sprintf("collected_at %s is in the future", e.CollectedAt)
	}
	maxAge := e.EffectiveMaxAgeDays(annexAID, policy)
	if maxAge <= 0 {
		return true, ""
	}
	ageDays := int(asOf.Sub(collected).Hours() / 24)
	if ageDays > maxAge {
		return false, fmt.Sprintf("evidence is stale (%d days old; max %d days)", ageDays, maxAge)
	}
	return true, ""
}
