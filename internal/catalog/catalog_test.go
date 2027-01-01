package catalog

import (
	"slices"
	"testing"
)

func TestLoadAnnexA_ValidAndClean(t *testing.T) {
	cat, err := LoadAnnexA()
	if err != nil {
		t.Fatalf("LoadAnnexA failed: %v", err)
	}
	if cat.CatalogueID != "iso27001-annex-a" {
		t.Errorf("unexpected catalogue_id %q", cat.CatalogueID)
	}
	if len(cat.Controls) != 93 {
		t.Fatalf("expected 93 controls, got %d", len(cat.Controls))
	}
	if cat.SHA256 == "" {
		t.Errorf("expected deterministic SHA256 digest")
	}

	// Verify deterministic SHA-256 across repeated loads.
	cat2, err := LoadAnnexA()
	if err != nil {
		t.Fatalf("second LoadAnnexA failed: %v", err)
	}
	if cat.SHA256 != cat2.SHA256 {
		t.Errorf("non-deterministic SHA256: %s vs %s", cat.SHA256, cat2.SHA256)
	}

	// Verify chapter counts (37 + 8 + 14 + 34 = 93) and absence of catch-all tokens.
	counts := map[Domain]int{}
	banned := []string{"general", "security", "control", "controls"}
	for _, c := range cat.Controls {
		counts[c.Domain]++
		for _, kw := range c.Keywords {
			if slices.Contains(banned, kw) {
				t.Errorf("control %s contains banned catch-all keyword %q", c.ID, kw)
			}
		}
	}
	if counts[DomainOrganizational] != 37 || counts[DomainPeople] != 8 ||
		counts[DomainPhysical] != 14 || counts[DomainTechnological] != 34 {
		t.Errorf("unexpected chapter counts: %+v", counts)
	}
	if !cat.Has("A.5.1") || !cat.Has("A.8.34") || cat.Has("A.9.1") {
		t.Errorf("unexpected Has() results")
	}
}
