package activity

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

func NewWatchedService(dir string, templates *TemplateRegistry, states *StateRegistry, validateAsset AssetValidator,
	repo Repository, ledger AssetLedger, now func() time.Time) (*Service, func(context.Context) error, error) {
	path := filepath.Join(dir, "activities.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	catalog, err := parseCatalog(raw, templates, states, validateAsset)
	if err != nil {
		return nil, nil, err
	}
	service := NewService(catalog, repo, ledger, now)
	initial := sha256.Sum256(raw)
	run := func(ctx context.Context) error {
		service.watchCatalog(ctx, path, initial, 2*time.Second, func(raw []byte) (*Catalog, error) {
			return parseCatalog(raw, templates, states, validateAsset)
		})
		return nil
	}
	return service, run, nil
}

func (s *Service) publishCatalog(catalog *Catalog) error {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	for id, rule := range catalog.rules {
		if previous, known := s.knownRules[id]; known && rule != previous {
			return fmt.Errorf("activity %q changes existing rules; publish with a new ID", id)
		}
	}
	for id, rule := range catalog.rules {
		s.knownRules[id] = rule
	}
	s.catalog.Store(catalog)
	return nil
}

func (s *Service) watchCatalog(ctx context.Context, path string, last [32]byte, interval time.Duration,
	compile func([]byte) (*Catalog, error)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var readFailed bool
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			if !readFailed {
				slog.Warn("activity catalog read failed", "err", err)
				readFailed = true
			}
			continue
		}
		readFailed = false
		digest := sha256.Sum256(raw)
		if digest == last {
			continue
		}
		last = digest
		candidate, err := compile(raw)
		if err == nil {
			err = s.publishCatalog(candidate)
		}
		if err != nil {
			slog.Warn("activity catalog change rejected", "sha256", fmt.Sprintf("%x", digest), "err", err)
			continue
		}
		slog.Info("activity catalog loaded", "sha256", fmt.Sprintf("%x", digest), "activities", len(candidate.activities))
	}
}
