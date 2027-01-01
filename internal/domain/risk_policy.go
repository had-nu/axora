package domain

import "fmt"

// ImpactAggregationRule defines how Impact is resolved when ImpactDimensions are supplied.
// Both inherent_score, residual_score, and risk_appetite_max comparisons depend on using
// one consistent aggregation rule across the workspace.
type ImpactAggregationRule string

const (
	// ImpactAggMaxDimension derives impact as the maximum of supplied ImpactDimensions,
	// or validates that an explicitly supplied impact equals that maximum.
	ImpactAggMaxDimension ImpactAggregationRule = "max_dimension"
	// ImpactAggExplicit requires impact to be supplied directly (dimensions are advisory).
	ImpactAggExplicit ImpactAggregationRule = "explicit"
)

func (r ImpactAggregationRule) IsValid() bool {
	return r == ImpactAggMaxDimension || r == ImpactAggExplicit
}

// RiskBand defines a named ordinal band over the likelihood x impact product.
type RiskBand struct {
	Name string `yaml:"name" json:"name"`
	Min  int    `yaml:"min" json:"min"`
	Max  int    `yaml:"max" json:"max"`
}

// RiskMatrixPolicy models the versioned ordinal risk matrix and governance appetite
// threshold for a workspace. All inherent scores, residual scores, and appetite
// comparisons must reference the same matrix scale and impact aggregation rule.
type RiskMatrixPolicy struct {
	MatrixID           string                `yaml:"matrix_id" json:"matrix_id"`
	MatrixVersion      string                `yaml:"matrix_version" json:"matrix_version"`
	LikelihoodMax      int                   `yaml:"likelihood_max" json:"likelihood_max"`
	ImpactMax          int                   `yaml:"impact_max" json:"impact_max"`
	ImpactAggregation  ImpactAggregationRule `yaml:"impact_aggregation" json:"impact_aggregation"`
	LikelihoodCriteria map[int]string        `yaml:"likelihood_criteria" json:"likelihood_criteria"`
	ImpactCriteria     map[string]string     `yaml:"impact_criteria" json:"impact_criteria"`
	Bands              []RiskBand            `yaml:"bands" json:"bands"`
	RiskAppetiteMax    int                   `yaml:"risk_appetite_max" json:"risk_appetite_max"`
}

// DefaultRiskMatrixPolicy returns the standard 5x5 ordinal matrix policy.
func DefaultRiskMatrixPolicy() RiskMatrixPolicy {
	return RiskMatrixPolicy{
		MatrixID:          "ordinal-5x5-default",
		MatrixVersion:     "1.0",
		LikelihoodMax:     5,
		ImpactMax:         5,
		ImpactAggregation: ImpactAggMaxDimension,
		LikelihoodCriteria: map[int]string{
			1: "Rare",
			2: "Unlikely",
			3: "Possible",
			4: "Likely",
			5: "Almost certain",
		},
		ImpactCriteria: map[string]string{
			"confidentiality": "Unauthorised disclosure impact (1-5)",
			"integrity":       "Unauthorised modification impact (1-5)",
			"availability":    "Service or data disruption impact (1-5)",
			"legal":           "Regulatory or contractual liability impact (1-5)",
			"operational":     "Operational delivery impact (1-5)",
		},
		Bands: []RiskBand{
			{Name: "low", Min: 1, Max: 4},
			{Name: "medium", Min: 5, Max: 9},
			{Name: "high", Min: 10, Max: 16},
			{Name: "critical", Min: 17, Max: 25},
		},
		RiskAppetiteMax: 9,
	}
}

// MaxScore returns the upper bound of the ordinal matrix product.
func (p RiskMatrixPolicy) MaxScore() int {
	return p.LikelihoodMax * p.ImpactMax
}

// Validate checks internal consistency of the versioned risk matrix policy.
func (p RiskMatrixPolicy) Validate() error {
	if p.MatrixID == "" || p.MatrixVersion == "" {
		return fmt.Errorf("risk_matrix must specify matrix_id and matrix_version")
	}
	if p.LikelihoodMax != 5 || p.ImpactMax != 5 {
		return fmt.Errorf("risk_matrix MVP requires 5x5 scales (got %dx%d)", p.LikelihoodMax, p.ImpactMax)
	}
	if !p.ImpactAggregation.IsValid() {
		return fmt.Errorf("invalid impact_aggregation %q", p.ImpactAggregation)
	}
	if p.RiskAppetiteMax < 1 || p.RiskAppetiteMax > p.MaxScore() {
		return fmt.Errorf("risk_appetite_max %d out of matrix range 1..%d", p.RiskAppetiteMax, p.MaxScore())
	}
	if len(p.Bands) == 0 {
		return fmt.Errorf("risk_matrix must define ordinal bands")
	}
	covered := make([]bool, p.MaxScore()+1)
	for _, b := range p.Bands {
		if b.Name == "" {
			return fmt.Errorf("risk band missing name")
		}
		if b.Min < 1 || b.Max > p.MaxScore() || b.Min > b.Max {
			return fmt.Errorf("risk band %q has invalid range %d..%d", b.Name, b.Min, b.Max)
		}
		for s := b.Min; s <= b.Max; s++ {
			if covered[s] {
				return fmt.Errorf("risk band %q overlaps score %d", b.Name, s)
			}
			covered[s] = true
		}
	}
	for s := 1; s <= p.MaxScore(); s++ {
		if !covered[s] {
			return fmt.Errorf("risk_matrix bands do not cover score %d", s)
		}
	}
	return nil
}

// ClassifyScore resolves the ordinal band name for a score under this matrix.
func (p RiskMatrixPolicy) ClassifyScore(score int) (string, error) {
	if score < 1 || score > p.MaxScore() {
		return "", fmt.Errorf("score %d out of matrix range 1..%d", score, p.MaxScore())
	}
	for _, b := range p.Bands {
		if score >= b.Min && score <= b.Max {
			return b.Name, nil
		}
	}
	return "", fmt.Errorf("no risk band covers score %d", score)
}

// AuthorityDelegation explicitly defines a formal competence delegation where
// Authority is authorised to act in place of any role in CanApproveFor.
type AuthorityDelegation struct {
	Authority     string   `yaml:"authority" json:"authority"`
	CanApproveFor []string `yaml:"can_approve_for" json:"can_approve_for"`
}

// AuthorityPolicy defines the competent approval authorities and optional
// explicit delegations. It never assumes an exception authority automatically
// replaces standard approval authorities unless explicitly delegated.
type AuthorityPolicy struct {
	StandardApprovalAuthority  string                `yaml:"standard_approval_authority" json:"standard_approval_authority"`
	ExceptionApprovalAuthority string                `yaml:"exception_approval_authority" json:"exception_approval_authority"`
	AllowedAuthorities         []string              `yaml:"allowed_authorities,omitempty" json:"allowed_authorities,omitempty"`
	Delegations                []AuthorityDelegation `yaml:"delegations,omitempty" json:"delegations,omitempty"`
}

// Validate checks that required authority definitions are coherent.
func (a AuthorityPolicy) Validate() error {
	if a.StandardApprovalAuthority == "" || a.ExceptionApprovalAuthority == "" {
		return fmt.Errorf("authority_policy must declare standard_approval_authority and exception_approval_authority")
	}
	if len(a.AllowedAuthorities) > 0 {
		allowed := make(map[string]bool, len(a.AllowedAuthorities))
		for _, auth := range a.AllowedAuthorities {
			if auth != "" {
				allowed[auth] = true
			}
		}
		if !allowed[a.StandardApprovalAuthority] {
			return fmt.Errorf("standard_approval_authority %q not in allowed_authorities", a.StandardApprovalAuthority)
		}
		if !allowed[a.ExceptionApprovalAuthority] {
			return fmt.Errorf("exception_approval_authority %q not in allowed_authorities", a.ExceptionApprovalAuthority)
		}
		for _, d := range a.Delegations {
			if !allowed[d.Authority] {
				return fmt.Errorf("delegation authority %q not in allowed_authorities", d.Authority)
			}
			for _, target := range d.CanApproveFor {
				if !allowed[target] {
					return fmt.Errorf("delegation target %q not in allowed_authorities", target)
				}
			}
		}
	}
	return nil
}

// Authorises reports whether declared matches required directly or via an
// explicitly configured delegation. Absent any configured delegation, exact
// equality is required.
func (a AuthorityPolicy) Authorises(declared, required string) bool {
	if declared == "" || required == "" {
		return false
	}
	if declared == required {
		return true
	}
	for _, d := range a.Delegations {
		if d.Authority == declared {
			for _, target := range d.CanApproveFor {
				if target == required {
					return true
				}
			}
		}
	}
	return false
}
