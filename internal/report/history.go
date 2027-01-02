package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type HistoryEntry struct {
	RunSHA256       string `json:"run_sha256"`
	WorkspaceSHA256 string `json:"workspace_sha256"`
	CatalogueSHA256 string `json:"catalogue_sha256"`
	AsOf            string `json:"as_of"`
	ProfileID       string `json:"profile_id"`
	ControlCount    int    `json:"control_count"`
}
type HistoryCheckpoint struct {
	Version int            `json:"version"`
	Entries []HistoryEntry `json:"entries"`
}

func History(root string) (HistoryCheckpoint, error) {
	h := HistoryCheckpoint{Version: 1, Entries: []HistoryEntry{}}
	dir := root
	for _, part := range []string{".axora", "runs"} {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			return h, nil
		}
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return h, fmt.Errorf("unsafe run history directory")
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return h, err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			return h, fmt.Errorf("invalid history entry %s", e.Name())
		}
		r, err := Read(filepath.Join(dir, e.Name()))
		if err != nil {
			return h, err
		}
		if e.Name() != strings.TrimPrefix(r.RunHash, "sha256:")+".json" {
			return h, fmt.Errorf("history filename differs from run digest: %s", e.Name())
		}
		h.Entries = append(h.Entries, HistoryEntry{r.RunHash, r.WorkspaceHash, r.CatalogueSHA256, r.AsOf, profileID(r), len(r.Findings)})
	}
	sort.Slice(h.Entries, func(i, j int) bool { return h.Entries[i].RunSHA256 < h.Entries[j].RunSHA256 })
	return h, nil
}

// VerifyHistory checks the externally retained baseline is still an exact subset
// of history; new runs may have been added. It does not authenticate the checkpoint.
func VerifyHistory(current, checkpoint HistoryCheckpoint) error {
	if checkpoint.Version != 1 {
		return fmt.Errorf("unsupported checkpoint version")
	}
	actual := map[string]HistoryEntry{}
	for _, e := range current.Entries {
		actual[e.RunSHA256] = e
	}
	seen := map[string]bool{}
	for _, e := range checkpoint.Entries {
		if seen[e.RunSHA256] {
			return fmt.Errorf("duplicate checkpoint run")
		}
		seen[e.RunSHA256] = true
		if got, ok := actual[e.RunSHA256]; !ok || got != e {
			return fmt.Errorf("checkpoint run missing or changed: %s", e.RunSHA256)
		}
	}
	return nil
}
func ReadCheckpoint(path string) (HistoryCheckpoint, error) {
	var h HistoryCheckpoint
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return h, fmt.Errorf("invalid checkpoint file")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return h, err
	}
	err = json.Unmarshal(b, &h)
	return h, err
}
