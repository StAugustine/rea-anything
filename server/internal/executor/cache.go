package executor

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

const (
	CacheDirName  = "cache"
	partialSuffix = ".part"
	cacheLifeCap  = 24 * time.Hour
)

var cacheName = regexp.MustCompile(`^[0-9a-f]{64}(\.part)?$`)

type sampleCache struct {
	dir   string
	limit int64
	now   func() time.Time
}

func (c sampleCache) whole(sha string) string   { return filepath.Join(c.dir, sha) }
func (c sampleCache) partial(sha string) string { return filepath.Join(c.dir, sha+partialSuffix) }

func (c sampleCache) usable(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.ModTime().After(c.now())
}

func (c sampleCache) claim(req RunRequest, path string) (bool, error) {
	if c.dir == "" {
		return false, nil
	}
	if c.usable(c.whole(req.SampleSHA256)) {
		if err := os.Link(c.whole(req.SampleSHA256), path); err != nil {
			return false, err
		}
		if verifySample(path, req) == nil {
			return true, nil
		}
		return false, c.drop(req.SampleSHA256)
	}
	if c.usable(c.partial(req.SampleSHA256)) {
		return false, os.Rename(c.partial(req.SampleSHA256), path)
	}
	return false, nil
}

func (c sampleCache) until(req RunRequest) (time.Time, bool) {
	if c.dir == "" || req.SampleExpires <= 0 {
		return time.Time{}, false
	}
	until := time.Unix(req.SampleExpires, 0)
	if latest := c.now().Add(cacheLifeCap); until.After(latest) {
		until = latest
	}
	return until, until.After(c.now())
}

func (c sampleCache) keepWhole(req RunRequest, path string) error {
	until, ok := c.until(req)
	if !ok {
		return nil
	}
	whole := c.whole(req.SampleSHA256)
	if err := os.Remove(c.partial(req.SampleSHA256)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Link(path, whole); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return os.Chtimes(whole, until, until)
}

func (c sampleCache) keepPartial(req RunRequest, path string) error {
	until, ok := c.until(req)
	if !ok || sizeOf(path) <= 0 || sizeOf(path) >= req.SampleBytes {
		return nil
	}
	part := c.partial(req.SampleSHA256)
	if err := os.Rename(path, part); err != nil {
		return err
	}
	return os.Chtimes(part, until, until)
}

func (c sampleCache) drop(sha string) error {
	if c.dir == "" {
		return nil
	}
	var failed []error
	for _, path := range []string{c.whole(sha), c.partial(sha)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

type cached struct {
	path    string
	size    int64
	expires time.Time
}

func (c sampleCache) sweep() (int, error) {
	if c.dir == "" {
		return 0, nil
	}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return 0, err
	}
	var kept []cached
	var failed []error
	removed := 0
	remove := func(path string) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = append(failed, err)
			return
		}
		removed++
	}
	for _, entry := range entries {
		path := filepath.Join(c.dir, entry.Name())
		info, err := os.Lstat(path)
		switch {
		case err != nil:
			failed = append(failed, err)
		case !cacheName.MatchString(entry.Name()) || !info.Mode().IsRegular() || !info.ModTime().After(c.now()):
			remove(path)
		default:
			kept = append(kept, cached{path: path, size: info.Size(), expires: info.ModTime()})
		}
	}
	slices.SortFunc(kept, func(a, b cached) int { return b.expires.Compare(a.expires) })
	var total int64
	for _, entry := range kept {
		total += entry.size
		if c.limit > 0 && total > c.limit {
			remove(entry.path)
		}
	}
	return removed, errors.Join(failed...)
}
