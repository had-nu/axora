package report

import (
	"testing"
	"time"

	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/domain"
	"github.com/had-nu/axora/internal/validate"
)

func TestHistoryOmissionAndTombstone(t *testing.T) {
	cat, err := catalog.LoadAnnexA()
	if err != nil {
		t.Fatal(err)
	}
	date, _ := time.Parse(domain.DateLayout, "2027-01-01")
	ws := domain.Workspace{Config: domain.WorkspaceConfig{Organisation: domain.OrganisationContext{Name: "Synthetic client"}, EngagementID: "E", RiskMatrix: domain.DefaultRiskMatrixPolicy()}, Controls: []domain.ExistingControl{{ID: "C", Name: "record", LifecycleStatus: domain.LifecycleActive}}}
	a := New(ws, cat, "sha256:a", "reviewer", date, validate.Report{}, false)
	ws.Controls = nil
	b := New(ws, cat, "sha256:b", "reviewer", date, validate.Report{}, false)
	r, err := WithBaseline(b, a, true)
	if err != nil || !r.StrictFailed || !r.Verify() || r.BaselineRunSHA256 != a.RunHash || len(r.Validation.AccountabilityGaps) == 0 || r.Validation.AccountabilityGaps[0].Code != "silent_removal_detected" {
		t.Fatalf("removal hidden %v %+v", err, r.Validation)
	}
	ws.Tombstones = []domain.LifecycleTombstone{{EntityType: domain.EntityControl, EntityID: "C", FinalStatus: domain.LifecycleRetired, Reason: "retired", Actor: "reviewer", TransitionedAt: "2026-12-01"}}
	c := New(ws, cat, "sha256:c", "reviewer", date, validate.Report{}, false)
	d, err := Compare(a, c)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range d.Changes {
		if x.Classification == "removal_with_recorded_tombstone" {
			found = true
		}
	}
	if !found {
		t.Fatal("legitimate retirement missing")
	}
	ws.Controls = []domain.ExistingControl{{ID: "C", Name: "reused", LifecycleStatus: domain.LifecycleActive}}
	ws.Tombstones = nil
	e := New(ws, cat, "sha256:e", "reviewer", date, validate.Report{}, false)
	if _, err := WithBaseline(e, c, true); err == nil {
		t.Fatal("closed identity reused")
	}
}
