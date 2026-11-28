package upload

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"rea-anything/server/internal/filekind"
	"rea-anything/server/internal/store"
)

const (
	maxFilenameRunes = 200
	fallbackFilename = "upload"
	sandboxReadable  = 0o644
)

var (
	ErrTooLarge        = errors.New("upload exceeds the size limit")
	ErrEmpty           = errors.New("upload is empty")
	ErrUnsupportedType = errors.New("unsupported file type")
	ErrStorageFull     = errors.New("storage is too full to accept an upload")
)

type Service struct {
	Store    *store.Store
	Dir      string
	MaxBytes int64
	Accept   filekind.Set
	TTL      time.Duration
	Now      func() time.Time

	MinFreeBytes int64
	FreeBytes    func(dir string) (int64, error)
	PartBytes    int64

	locks sessionLocks
}

func (s *Service) roomFor(incoming int64) error {
	if s.MinFreeBytes <= 0 || s.FreeBytes == nil {
		return nil
	}
	free, err := s.FreeBytes(s.Dir)
	if err != nil {
		return fmt.Errorf("measure free space: %w", err)
	}
	if free-incoming < s.MinFreeBytes {
		return fmt.Errorf("%w: %d bytes free, %d must stay free after an upload of up to %d", ErrStorageFull, free, s.MinFreeBytes, incoming)
	}
	return nil
}

func NewID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

func DisplayName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = name[strings.LastIndex(name, "/")+1:]
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, name)
	cleaned = strings.TrimSpace(cleaned)
	if runes := []rune(cleaned); len(runes) > maxFilenameRunes {
		cleaned = string(runes[:maxFilenameRunes])
	}
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return fallbackFilename
	}
	return cleaned
}

type UnsupportedError struct {
	Kind filekind.Kind
}

func (e *UnsupportedError) Error() string {
	if e.Kind == "" {
		return ErrUnsupportedType.Error() + ": not recognized"
	}
	return ErrUnsupportedType.Error() + ": " + string(e.Kind) + " is recognized but not accepted"
}

func (e *UnsupportedError) Is(target error) bool {
	return target == ErrUnsupportedType
}

func (s *Service) accepted(path string) (filekind.Kind, error) {
	kind, err := filekind.Detect(path)
	if errors.Is(err, filekind.ErrUnknown) {
		return "", &UnsupportedError{}
	}
	if err != nil {
		return "", err
	}
	if !s.Accept[kind] {
		return "", &UnsupportedError{Kind: kind}
	}
	return kind, nil
}

func (s *Service) spool(body io.Reader) (path, digest string, size int64, err error) {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return "", "", 0, fmt.Errorf("prepare storage: %w", err)
	}
	if err := s.roomFor(s.MaxBytes); err != nil {
		return "", "", 0, err
	}
	file, err := os.CreateTemp(s.Dir, "incoming-*")
	if err != nil {
		return "", "", 0, fmt.Errorf("create upload file: %w", err)
	}
	hash := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(body, s.MaxBytes+1))
	closeErr := file.Close()
	switch {
	case copyErr != nil:
		err = fmt.Errorf("receive upload: %w", copyErr)
	case closeErr != nil:
		err = fmt.Errorf("store upload: %w", closeErr)
	case size > s.MaxBytes:
		err = ErrTooLarge
	case size == 0:
		err = ErrEmpty
	}
	if err != nil {
		return "", "", 0, errors.Join(err, removeIfPresent(file.Name()))
	}
	return file.Name(), hex.EncodeToString(hash.Sum(nil)), size, nil
}

func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", filepath.Base(path), err)
	}
	return nil
}

func (s *Service) adopt(ctx context.Context, temp, digest string, size int64, owner, filename string) (store.Upload, error) {
	kind, err := s.accepted(temp)
	if err != nil {
		return store.Upload{}, errors.Join(err, removeIfPresent(temp))
	}
	id, err := NewID()
	if err != nil {
		return store.Upload{}, errors.Join(err, removeIfPresent(temp))
	}
	final := filepath.Join(s.Dir, id)
	if err := os.Chmod(temp, sandboxReadable); err != nil {
		return store.Upload{}, errors.Join(fmt.Errorf("store upload: %w", err), removeIfPresent(temp))
	}
	if err := os.Rename(temp, final); err != nil {
		return store.Upload{}, errors.Join(fmt.Errorf("store upload: %w", err), removeIfPresent(temp))
	}
	now := s.Now()
	record := store.Upload{
		ID: id, Owner: owner, SHA256: digest, Filename: DisplayName(filename), Kind: string(kind),
		Size: size, Path: final, CreatedAt: now, ExpiresAt: now.Add(s.TTL),
	}
	if err := s.Store.CreateUpload(ctx, record); err != nil {
		return store.Upload{}, errors.Join(err, removeIfPresent(final))
	}
	return record, nil
}

func (s *Service) Receive(ctx context.Context, owner, filename string, body io.Reader) (store.Upload, error) {
	temp, digest, size, err := s.spool(body)
	if err != nil {
		return store.Upload{}, err
	}
	return s.adopt(ctx, temp, digest, size, owner, filename)
}

func (s *Service) Present(item store.Upload) bool {
	if filepath.Dir(item.Path) != filepath.Clean(s.Dir) {
		return false
	}
	info, err := os.Stat(item.Path)
	return err == nil && info.Mode().IsRegular()
}

func (s *Service) removeFile(item store.Upload) error {
	if filepath.Dir(item.Path) != filepath.Clean(s.Dir) {
		return fmt.Errorf("upload %s is stored outside the upload directory", item.ID)
	}
	return removeIfPresent(item.Path)
}

func (s *Service) Discard(ctx context.Context, item store.Upload) error {
	if err := s.removeFile(item); err != nil {
		return err
	}
	return s.Store.DeleteUpload(ctx, item.ID)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	expired, err := s.Store.ExpiredUploads(ctx, s.Now())
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, item := range expired {
		if err := s.removeFile(item); err != nil {
			return removed, err
		}
		if err := s.Store.MarkUploadDeleted(ctx, item.ID, s.Now()); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}
