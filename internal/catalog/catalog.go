// Package catalog embeds and serves the versioned ISO/IEC 27001:2022 Annex A
// reference catalogue for Axora.
package catalog

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"

	"gopkg.in/yaml.v3"
)

//go:embed annex_a.yaml
var annexABytes []byte

// Domain identifies the Annex A chapter of a control.
type Domain string

const (
	DomainOrganizational Domain = "organizational"
	DomainPeople         Domain = "people"
	DomainPhysical       Domain = "physical"
	DomainTechnological  Domain = "technological"
)

// IsValid reports whether d is one of the four ISO/IEC 27001:2022 Annex A chapters.
func (d Domain) IsValid() bool {
	switch d {
	case DomainOrganizational, DomainPeople, DomainPhysical, DomainTechnological:
		return true
	default:
		return false
	}
}

// Control represents a reference entry in the Annex A catalogue.
type Control struct {
	ID       string   `yaml:"id" json:"id"`
	Name     string   `yaml:"name" json:"name"`
	Domain   Domain   `yaml:"domain" json:"domain"`
	Keywords []string `yaml:"keywords" json:"keywords"`
}

// Catalogue holds a versioned set of reference controls and its deterministic digest.
type Catalogue struct {
	CatalogueID      string    `yaml:"catalogue_id" json:"catalogue_id"`
	CatalogueVersion string    `yaml:"catalogue_version" json:"catalogue_version"`
	SHA256           string    `yaml:"-" json:"catalogue_sha256"`
	Controls         []Control `yaml:"controls" json:"controls"`

	byID map[string]Control
}

// LoadAnnexA loads and validates the embedded ISO/IEC 27001:2022 Annex A catalogue.
func LoadAnnexA() (*Catalogue, error) {
	dec := yaml.NewDecoder(bytes.NewReader(annexABytes))
	dec.KnownFields(true)

	var cat Catalogue
	if err := dec.Decode(&cat); err != nil {
		return nil, fmt.Errorf("catalog: decode embedded annex_a.yaml: %w", err)
	}
	if cat.CatalogueID == "" || cat.CatalogueVersion == "" {
		return nil, fmt.Errorf("catalog: missing catalogue_id or catalogue_version")
	}
	if len(cat.Controls) != 93 {
		return nil, fmt.Errorf("catalog: expected 93 Annex A controls, got %d", len(cat.Controls))
	}

	sum := sha256.Sum256(annexABytes)
	cat.SHA256 = "sha256:" + hex.EncodeToString(sum[:])

	cat.byID = make(map[string]Control, len(cat.Controls))
	for _, c := range cat.Controls {
		if c.ID == "" || c.Name == "" {
			return nil, fmt.Errorf("catalog: control missing id or name")
		}
		if !c.Domain.IsValid() {
			return nil, fmt.Errorf("catalog: control %s has invalid domain %q", c.ID, c.Domain)
		}
		if _, dup := cat.byID[c.ID]; dup {
			return nil, fmt.Errorf("catalog: duplicate control id %q", c.ID)
		}
		cat.byID[c.ID] = c
	}

	return &cat, nil
}

// Has reports whether id exists in the catalogue.
func (c *Catalogue) Has(id string) bool {
	if c == nil || c.byID == nil {
		return false
	}
	_, ok := c.byID[id]
	return ok
}

// ByID returns the control matching id, if present.
func (c *Catalogue) ByID(id string) (Control, bool) {
	if c == nil || c.byID == nil {
		return Control{}, false
	}
	ctrl, ok := c.byID[id]
	return ctrl, ok
}
