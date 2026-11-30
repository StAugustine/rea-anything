package upload

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"rea-anything/server/internal/store"
)

const (
	StrayAge       = time.Hour
	incomingPrefix = "incoming-"
)

func (s *Service) SweepStrays(ctx context.Context) (int, error) {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("list upload directory: %w", err)
	}
	cutoff := s.Now().Add(-StrayAge)
	removed := 0
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return removed, fmt.Errorf("inspect %s: %w", entry.Name(), err)
		}
		if info.ModTime().After(cutoff) {
			continue
		}
		stray, err := s.stray(ctx, entry.Name())
		if err != nil {
			return removed, err
		}
		if !stray {
			continue
		}
		if err := removeIfPresent(filepath.Join(s.Dir, entry.Name())); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

func (s *Service) stray(ctx context.Context, name string) (bool, error) {
	switch {
	case strings.HasPrefix(name, incomingPrefix):
		return true, nil
	case strings.HasPrefix(name, sessionPrefix) && sessionID.MatchString(strings.TrimPrefix(name, sessionPrefix)):
		exists, err := s.Store.UploadSessionExists(ctx, strings.TrimPrefix(name, sessionPrefix))
		return !exists, err
	case sessionID.MatchString(name):
		saved, err := s.Store.GetUpload(ctx, name)
		if errors.Is(err, store.ErrNotFound) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		return saved.DeletedAt != nil, nil
	}
	return false, nil
}
