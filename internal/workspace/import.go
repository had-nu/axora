package workspace

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/had-nu/axora/internal/domain"
	"gopkg.in/yaml.v3"
)

type ImportPlan struct {
	Kind     string   `json:"kind"`
	Target   string   `json:"target"`
	AddedIDs []string `json:"added_ids"`
	YAML     string   `json:"proposed_yaml"`
}

var schemas = map[string][]string{
	"assets":   {"id", "name", "type", "criticality", "data_classification", "owner", "applicable_controls"},
	"controls": {"id", "name", "description", "owner", "documented", "document_ref", "last_reviewed", "implemented", "maturity", "effectiveness"},
	"evidence": {"control_id", "id", "type", "ref", "collected_at", "max_age_days", "verification_status", "verified_by", "verified_at", "notes", "local_path", "sha256"},
}
var requiredHeaders = map[string][]string{
	"assets":   {"id", "name", "type", "criticality", "owner"},
	"controls": {"id", "name", "owner", "documented", "implemented"},
	"evidence": {"control_id", "id", "type", "ref", "verification_status"},
}

func csvRows(path, kind string) ([]map[string]string, error) {
	expected, ok := schemas[kind]
	if !ok {
		return nil, fmt.Errorf("unknown import kind %q", kind)
	}
	fileInfo, err := os.Lstat(path)
	if err != nil || !fileInfo.Mode().IsRegular() || fileInfo.Size() > maxInputBytes {
		return nil, fmt.Errorf("CSV must be a regular file of at most 16 MiB")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxInputBytes {
		return nil, fmt.Errorf("CSV must be a regular file of at most 16 MiB")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxInputBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxInputBytes {
		return nil, fmt.Errorf("CSV exceeds limit")
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})))
	header, err := reader.Read()
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, h := range expected {
		allowed[h] = true
	}
	seen := map[string]bool{}
	for i, h := range header {
		h = strings.TrimSpace(h)
		if !allowed[h] || seen[h] {
			return nil, fmt.Errorf("unknown or duplicate CSV header %q", h)
		}
		seen[h] = true
		header[i] = h
	}
	for _, h := range requiredHeaders[kind] {
		if !seen[h] {
			return nil, fmt.Errorf("required CSV header %q missing", h)
		}
	}
	var rows []map[string]string
	for line := 2; ; line++ {
		values, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("CSV record %d: %w", line, err)
		}
		row := map[string]string{}
		for i, h := range header {
			row[h] = strings.TrimSpace(values[i])
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("CSV contains no data rows")
	}
	return rows, nil
}
func intField(s string, required bool) (int, error) {
	if s == "" && !required {
		return 0, nil
	}
	return strconv.Atoi(s)
}
func boolField(s string) (bool, error) {
	if s == "true" {
		return true, nil
	}
	if s == "false" {
		return false, nil
	}
	return false, fmt.Errorf("expected true or false, got %q", s)
}
func labels(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for _, v := range strings.Split(s, ";") {
		out = append(out, strings.TrimSpace(v))
	}
	return out
}

// PrepareImport only adds records. It never silently overwrites previous
// evidence, controls or assets. The caller validates the merged workspace.
func PrepareImport(ws domain.Workspace, kind, path string) (domain.Workspace, ImportPlan, error) {
	plan := ImportPlan{Kind: kind}
	rows, err := csvRows(path, kind)
	if err != nil {
		return ws, plan, err
	}
	fail := func(i int, e error) (domain.Workspace, ImportPlan, error) {
		return ws, plan, fmt.Errorf("CSV record %d: %w", i+2, e)
	}
	ids := map[string]bool{}
	switch kind {
	case "assets":
		plan.Target = "assets.yaml"
		ws.Assets = append([]domain.Asset(nil), ws.Assets...)
		for _, x := range ws.Assets {
			ids[x.ID] = true
		}
		for i, row := range rows {
			id := row["id"]
			if id == "" || ids[id] {
				return fail(i, fmt.Errorf("empty or existing asset ID %q", id))
			}
			ids[id] = true
			criticality, err := intField(row["criticality"], true)
			if err != nil {
				return fail(i, err)
			}
			ws.Assets = append(ws.Assets, domain.Asset{ID: id, Name: row["name"], Type: domain.AssetType(row["type"]), Criticality: criticality, DataClassification: row["data_classification"], Owner: row["owner"], ApplicableControls: labels(row["applicable_controls"]), LifecycleStatus: domain.LifecycleActive})
			plan.AddedIDs = append(plan.AddedIDs, id)
		}
	case "controls":
		plan.Target = "controls.yaml"
		ws.Controls = append([]domain.ExistingControl(nil), ws.Controls...)
		for _, x := range ws.Controls {
			ids[x.ID] = true
		}
		for i, row := range rows {
			id := row["id"]
			if id == "" || ids[id] {
				return fail(i, fmt.Errorf("empty or existing control ID %q", id))
			}
			ids[id] = true
			documented, err := boolField(row["documented"])
			if err != nil {
				return fail(i, err)
			}
			implemented, err := boolField(row["implemented"])
			if err != nil {
				return fail(i, err)
			}
			maturity, err := intField(row["maturity"], false)
			if err != nil {
				return fail(i, err)
			}
			ws.Controls = append(ws.Controls, domain.ExistingControl{ID: id, Name: row["name"], Description: row["description"], Owner: row["owner"], Documented: domain.DocumentedState{Exists: documented, Ref: row["document_ref"], LastReviewed: row["last_reviewed"]}, Implemented: domain.ImplementedState{Exists: implemented, Maturity: maturity, Effectiveness: domain.ControlEffectiveness(row["effectiveness"])}, LifecycleStatus: domain.LifecycleActive})
			plan.AddedIDs = append(plan.AddedIDs, id)
		}
	case "evidence":
		plan.Target = "controls.yaml"
		ws.Controls = append([]domain.ExistingControl(nil), ws.Controls...)
		byID := map[string]int{}
		for i, c := range ws.Controls {
			byID[c.ID] = i
			ws.Controls[i].Evidences = append([]domain.Evidence(nil), c.Evidences...)
		}
		for i, row := range rows {
			control, ok := byID[row["control_id"]]
			if !ok {
				return fail(i, fmt.Errorf("unknown control %q", row["control_id"]))
			}
			c := &ws.Controls[control]
			id := row["id"]
			if id == "" {
				return fail(i, fmt.Errorf("empty evidence ID"))
			}
			for _, e := range c.Evidences {
				if e.ID == id {
					return fail(i, fmt.Errorf("evidence already exists: %s/%s", c.ID, id))
				}
			}
			age, err := intField(row["max_age_days"], false)
			if err != nil {
				return fail(i, err)
			}
			c.Evidences = append(c.Evidences, domain.Evidence{ID: id, Type: row["type"], Ref: row["ref"], CollectedAt: row["collected_at"], MaxAgeDays: age, VerificationStatus: domain.VerificationStatus(row["verification_status"]), VerifiedBy: row["verified_by"], VerifiedAt: row["verified_at"], Notes: row["notes"], LocalPath: row["local_path"], ExpectedSHA256: row["sha256"]})
			plan.AddedIDs = append(plan.AddedIDs, c.ID+"/"+id)
		}
	}
	var target any
	if kind == "assets" {
		target = ws.Assets
	} else {
		target = ws.Controls
	}
	data, err := yaml.Marshal(target)
	if err != nil {
		return ws, plan, err
	}
	if len(data) > maxInputBytes {
		return ws, plan, fmt.Errorf("resulting YAML exceeds size limit")
	}
	plan.YAML = string(data)
	return ws, plan, nil
}

// ApplyImport rechecks the full workspace digest and atomically replaces just
// the target YAML file. Local users must not edit the workspace concurrently.
func ApplyImport(root, expectedHash string, plan ImportPlan) error {
	_, actual, err := Load(root)
	if err != nil {
		return err
	}
	if actual != expectedHash {
		return fmt.Errorf("workspace changed; regenerate import preview")
	}
	if plan.Target != "assets.yaml" && plan.Target != "controls.yaml" {
		return fmt.Errorf("invalid import target")
	}
	path := filepath.Join(root, plan.Target)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("invalid target file")
	}
	f, err := os.CreateTemp(root, ".axora-import-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	_, err = f.WriteString(plan.YAML)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(temp, path)
}

// ExportRows supplies the same columns as the import contract. Lifecycle fields
// are included in JSON assessment snapshots, not imported automatically.
func ExportRows(ws domain.Workspace, kind string) ([]string, [][]string, error) {
	headers, ok := schemas[kind]
	if !ok {
		return nil, nil, fmt.Errorf("unknown export kind %q", kind)
	}
	var rows [][]string
	switch kind {
	case "assets":
		for _, a := range ws.Assets {
			if a.LifecycleStatus == domain.LifecycleActive {
				rows = append(rows, []string{a.ID, a.Name, string(a.Type), strconv.Itoa(a.Criticality), a.DataClassification, a.Owner, strings.Join(a.ApplicableControls, ";")})
			}
		}
	case "controls":
		for _, c := range ws.Controls {
			if c.LifecycleStatus == domain.LifecycleActive {
				rows = append(rows, []string{c.ID, c.Name, c.Description, c.Owner, strconv.FormatBool(c.Documented.Exists), c.Documented.Ref, c.Documented.LastReviewed, strconv.FormatBool(c.Implemented.Exists), strconv.Itoa(c.Implemented.Maturity), string(c.Implemented.Effectiveness)})
			}
		}
	case "evidence":
		for _, c := range ws.Controls {
			if c.LifecycleStatus == domain.LifecycleActive {
				for _, e := range c.Evidences {
					rows = append(rows, []string{c.ID, e.ID, e.Type, e.Ref, e.CollectedAt, strconv.Itoa(e.MaxAgeDays), string(e.VerificationStatus), e.VerifiedBy, e.VerifiedAt, e.Notes, e.LocalPath, e.ExpectedSHA256})
				}
			}
		}
	}
	return headers, rows, nil
}
