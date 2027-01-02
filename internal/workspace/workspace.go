package workspace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/domain"
	"gopkg.in/yaml.v3"
)

const maxInputBytes = 16 << 20

type input struct {
	name   string
	target any
}

func inputs(ws *domain.Workspace) []input {
	return []input{
		{"axora.yaml", &ws.Config}, {"assets.yaml", &ws.Assets},
		{"controls.yaml", &ws.Controls}, {"mappings.yaml", &ws.Mappings},
		{"bundles.yaml", &ws.Bundles}, {"assessments.yaml", &ws.DirectAssessments},
		{"soa.yaml", &ws.SoA}, {"risks.yaml", &ws.Risks},
		{"treatments.yaml", &ws.Treatments}, {"tombstones.yaml", &ws.Tombstones},
	}
}

// Load decodes each input once and hashes the exact bytes used for assessment.
func Load(dir string) (domain.Workspace, string, error) {
	var ws domain.Workspace
	hash := sha256.New()
	for _, in := range inputs(&ws) {
		path := filepath.Join(dir, in.name)
		info, err := os.Lstat(path)
		if err != nil {
			return ws, "", fmt.Errorf("%s: %w", in.name, err)
		}
		if !info.Mode().IsRegular() || info.Size() > maxInputBytes {
			return ws, "", fmt.Errorf("%s: expected a regular file of at most 16 MiB", in.name)
		}
		f, err := os.Open(path)
		if err != nil {
			return ws, "", err
		}
		data, err := io.ReadAll(io.LimitReader(f, maxInputBytes+1))
		closeErr := f.Close()
		if err != nil {
			return ws, "", err
		}
		if closeErr != nil {
			return ws, "", closeErr
		}
		if len(data) > maxInputBytes {
			return ws, "", fmt.Errorf("%s: exceeds size limit", in.name)
		}
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(in.target); err != nil {
			return ws, "", fmt.Errorf("%s: %w", in.name, err)
		}
		// Reject trailing YAML documents instead of silently ignoring them.
		var extra any
		if err := dec.Decode(&extra); err != io.EOF {
			return ws, "", fmt.Errorf("%s: exactly one YAML document required", in.name)
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", in.name, len(data))
		hash.Write(data)
	}
	return ws, "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}

// Init requires an empty directory (or a new one) and never overwrites inputs.
func Init(dir, organisation, scope string, cat *catalog.Catalogue) error {
	if organisation == "" || scope == "" {
		return fmt.Errorf("organisation and scope are required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("workspace directory must be empty")
	}
	ws := domain.Workspace{Config: domain.WorkspaceConfig{
		Organisation: domain.OrganisationContext{Name: organisation, ScopeStatement: scope},
		Framework:    cat.CatalogueID, RiskMatrix: domain.DefaultRiskMatrixPolicy(),
		AuthorityPolicy: domain.AuthorityPolicy{StandardApprovalAuthority: "risk_owner", ExceptionApprovalAuthority: "executive"},
		EvidencePolicy:  domain.EvidencePolicy{DefaultMaxAgeDays: 90},
	}}
	for _, c := range cat.Controls {
		ws.SoA = append(ws.SoA, domain.SoAEntry{AnnexAID: c.ID, Applicability: domain.ApplicabilityUnassessed})
	}
	var created []string
	for _, in := range inputs(&ws) {
		data, err := yaml.Marshal(in.target)
		if err != nil {
			return err
		}
		path := filepath.Join(dir, in.name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err == nil {
			created = append(created, path)
			_, err = f.Write(data)
			if e := f.Close(); err == nil {
				err = e
			}
		}
		if err != nil {
			for _, p := range created {
				_ = os.Remove(p)
			}
			return fmt.Errorf("%s: %w", in.name, err)
		}
	}
	return nil
}
