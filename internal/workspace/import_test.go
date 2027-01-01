package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/had-nu/axora/internal/catalog"
	"github.com/had-nu/axora/internal/validate"
)

func TestControlAndEvidenceImport(t *testing.T) {
	cat, err := catalog.LoadAnnexA()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "client")
	if err := Init(dir, "Example", "Scope", cat); err != nil {
		t.Fatal(err)
	}
	writeCSV := func(name, data string) string {
		p := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(p, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ws, h, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	controls := writeCSV("controls.csv", "id,name,owner,documented,implemented\nC,Control,owner,true,true\n")
	merged, plan, err := PrepareImport(ws, "controls", controls)
	if err != nil || len(merged.Controls) != 1 || len(ws.Controls) != 0 {
		t.Fatal(err)
	}
	if vr := validate.ValidateWorkspace(merged, cat); vr.HasStructuralErrors() {
		t.Fatal(vr)
	}
	if err := ApplyImport(dir, h, plan); err != nil {
		t.Fatal(err)
	}
	if err := ApplyImport(dir, h, plan); err == nil {
		t.Fatal("stale import plan applied")
	}
	ws, h, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := writeCSV("evidence.csv", "control_id,id,type,ref,verification_status\nC,E,record,external,self_declared\n")
	merged, plan, err = PrepareImport(ws, "evidence", e)
	if err != nil || len(merged.Controls[0].Evidences) != 1 || len(ws.Controls[0].Evidences) != 0 {
		t.Fatal(err)
	}
	if vr := validate.ValidateWorkspace(merged, cat); vr.HasStructuralErrors() {
		t.Fatal(vr)
	}
	if err := ApplyImport(dir, h, plan); err != nil {
		t.Fatal(err)
	}
	ws, _, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, rows, err := ExportRows(ws, "evidence")
	if err != nil || len(rows) != 1 || rows[0][1] != "E" {
		t.Fatal(rows, err)
	}
	if _, _, err := PrepareImport(ws, "evidence", e); err == nil {
		t.Fatal("existing evidence overwritten")
	}
	bad := writeCSV("unknown.csv", "control_id,id,type,ref,verification_status,unknown\nC,E2,record,external,self_declared,foo\n")
	if _, _, err := PrepareImport(ws, "evidence", bad); err == nil {
		t.Fatal("unknown header accepted")
	}
}
