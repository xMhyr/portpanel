package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"portpanel/internal/events"
	"portpanel/internal/model"
)

// BackupFormat is bumped when the file layout changes incompatibly.
const BackupFormat = 1

// Backup is the exported file.
type Backup struct {
	App       string          `json:"app"`
	Format    int             `json:"format"`
	Version   string          `json:"version"`
	CreatedAt time.Time       `json:"created_at"`
	Hostname  string          `json:"hostname,omitempty"`
	Forwards  []model.Forward `json:"forwards"`
	// Extensions holds data of future modules (telegram, quotas, nodes...).
	Extensions map[string]json.RawMessage `json:"extensions,omitempty"`
}

// RestoreResult describes what a restore did (or would do, on dry run).
type RestoreResult struct {
	Mode     string   `json:"mode"`
	Total    int      `json:"total"`
	Added    int      `json:"added"`
	Skipped  int      `json:"skipped"`
	Replaced int      `json:"replaced"`
	Problems []string `json:"problems"`
	DryRun   bool     `json:"dry_run"`
	AutoSave string   `json:"auto_backup,omitempty"`
}

// Export builds a backup of the current state.
func (s *Service) Export(ctx context.Context, version string) (Backup, error) {
	fwds, err := s.List(ctx)
	if err != nil {
		return Backup{}, err
	}
	h, _ := os.Hostname()
	return Backup{App: "portpanel", Format: BackupFormat, Version: version,
		CreatedAt: time.Now().UTC(), Hostname: h, Forwards: fwds}, nil
}

// ParseBackup decodes and sanity-checks a backup file.
func ParseBackup(raw []byte) (Backup, error) {
	var b Backup
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if err := dec.Decode(&b); err != nil {
		return b, verr("bad_backup", "not a valid backup file: %v", err)
	}
	if b.App != "portpanel" {
		return b, verr("bad_backup", "not a PortPanel backup file")
	}
	if b.Format < 1 || b.Format > BackupFormat {
		return b, verr("bad_backup_version", "backup format %d is not supported by this version", b.Format)
	}
	if len(b.Forwards) > 10000 {
		return b, verr("bad_backup", "too many forwards in backup")
	}
	return b, nil
}

// Restore imports a backup. mode is "replace" (wipe and import) or "merge"
// (add forwards whose port is free). With dryRun nothing is changed.
// Existing traffic totals in the file are kept when keepTraffic is set.
func (s *Service) Restore(ctx context.Context, b Backup, mode string, keepTraffic, dryRun bool, version string) (RestoreResult, error) {
	res := RestoreResult{Mode: mode, Total: len(b.Forwards), DryRun: dryRun, Problems: []string{}}
	if mode != "replace" && mode != "merge" {
		return res, verr("bad_mode", "mode must be replace or merge")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	current, err := s.db.ListForwards(ctx)
	if err != nil {
		return res, err
	}
	var accepted []model.Forward
	if mode == "merge" {
		accepted = append(accepted, current...)
	} else {
		res.Replaced = len(current)
	}
	existing := len(accepted)
	for i, f := range b.Forwards {
		f.ID = -int64(i + 1) // temporary unique id for conflict checks
		if !keepTraffic {
			f.Upload, f.Download = 0, 0
			f.TrafficResetAt = time.Time{}
		}
		if f.Upload < 0 || f.Download < 0 {
			f.Upload, f.Download = 0, 0
		}
		// Restored forwards may target ports that look busy here only
		// because the old server ran them: skip the listener check.
		if err := s.validateLocked(&f, accepted, true); err != nil {
			res.Skipped++
			what := fmt.Sprintf("%s %d", f.Protocol, f.ListenPort)
			if f.Name != "" { // unnamed rows only have a temporary id, which means nothing to the user
				what = fmt.Sprintf("%s (%s)", f.Name, what)
			}
			res.Problems = append(res.Problems, fmt.Sprintf("%s: %v", what, err))
			continue
		}
		accepted = append(accepted, f)
		res.Added++
	}
	if dryRun {
		return res, nil
	}
	if mode == "replace" && res.Skipped > 0 {
		return res, verr("backup_conflicts", "backup has %d invalid or conflicting forwards; fix the file or use merge", res.Skipped)
	}

	// Safety net: save the current state before touching anything.
	if path, err := s.autoBackupLocked(ctx, version); err != nil {
		s.log.Warn("auto backup before restore", "err", err)
	} else {
		res.AutoSave = path
	}

	newOnes := accepted[existing:]
	if err := s.col.Checkpoint(func() error { return nil }); err != nil {
		return res, err
	}
	s.col.Flush(ctx)
	if err := s.db.ReplaceForwards(ctx, newOnes, mode == "replace"); err != nil {
		return res, err
	}
	all, err := s.db.ListForwards(ctx)
	if err != nil {
		return res, err
	}
	s.col.SetForwards(all)
	if err := s.applyLocked(ctx, all); err != nil {
		s.setEngine(err)
		return res, fmt.Errorf("apply: %w", err)
	}
	if mode == "replace" {
		for _, f := range current {
			if f.Enabled {
				_ = s.mgr.DropConnections(ctx, f)
			}
		}
	}
	s.bus.Publish(events.Event{Type: events.BackupRestored, Message: fmt.Sprintf("%s: %d added", mode, res.Added)})
	return res, nil
}

func (s *Service) autoBackupLocked(ctx context.Context, version string) (string, error) {
	fwds, err := s.db.ListForwards(ctx)
	if err != nil {
		return "", err
	}
	tot := s.col.Totals()
	for i := range fwds {
		if t, ok := tot[fwds[i].ID]; ok {
			fwds[i].Upload, fwds[i].Download = int64(t.Up), int64(t.Down)
		}
	}
	h, _ := os.Hostname()
	b := Backup{App: "portpanel", Format: BackupFormat, Version: version,
		CreatedAt: time.Now().UTC(), Hostname: h, Forwards: fwds}
	dir := filepath.Join(s.data, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "auto-"+time.Now().Format("20060102-150405")+".json")
	raw, _ := json.MarshalIndent(b, "", "  ")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", err
	}
	// keep the 10 newest automatic backups
	ents, _ := filepath.Glob(filepath.Join(dir, "auto-*.json"))
	sort.Strings(ents)
	for len(ents) > 10 {
		_ = os.Remove(ents[0])
		ents = ents[1:]
	}
	return path, nil
}
