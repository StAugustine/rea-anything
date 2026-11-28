package backup

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

const (
	KeyBytes    = 32
	magic       = "REABACKUP1\n"
	chunkBytes  = 64 << 10
	noncePrefix = 8
	lastChunk   = "last"
	middleChunk = "more"
	privateFile = 0o600
)

var (
	ErrKey       = errors.New("the backup key must be 64 hexadecimal characters")
	ErrCorrupt   = errors.New("the backup is damaged, truncated, or was made with a different key")
	ErrNotBackup = errors.New("the file is not a backup made by this tool")
	ErrExists    = errors.New("the destination already exists")
)

func ParseKey(text string) ([]byte, error) {
	key, err := hex.DecodeString(text)
	if err != nil || len(key) != KeyBytes {
		return nil, ErrKey
	}
	return key, nil
}

func sealer(key []byte) (cipher.AEAD, error) {
	if len(key) != KeyBytes {
		return nil, ErrKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func nonceFor(prefix []byte, counter uint32) []byte {
	nonce := make([]byte, noncePrefix+4)
	copy(nonce, prefix)
	binary.BigEndian.PutUint32(nonce[noncePrefix:], counter)
	return nonce
}

func Encrypt(key []byte, plain io.Reader, out io.Writer) error {
	aead, err := sealer(key)
	if err != nil {
		return err
	}
	prefix := make([]byte, noncePrefix)
	if _, err := rand.Read(prefix); err != nil {
		return err
	}
	if _, err := out.Write(append([]byte(magic), prefix...)); err != nil {
		return err
	}
	current := make([]byte, chunkBytes)
	next := make([]byte, chunkBytes)
	filled, err := io.ReadFull(plain, current)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}
	for counter := uint32(0); ; counter++ {
		ahead, readErr := io.ReadFull(plain, next)
		if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
			return readErr
		}
		label := middleChunk
		if ahead == 0 {
			label = lastChunk
		}
		sealed := aead.Seal(nil, nonceFor(prefix, counter), current[:filled], []byte(label))
		if err := binary.Write(out, binary.BigEndian, uint32(len(sealed))); err != nil {
			return err
		}
		if _, err := out.Write(sealed); err != nil {
			return err
		}
		if ahead == 0 {
			return nil
		}
		if counter == ^uint32(0) {
			return errors.New("the database is too large for one backup")
		}
		current, next, filled = next, current, ahead
	}
}

func Decrypt(key []byte, sealed io.Reader, out io.Writer) error {
	aead, err := sealer(key)
	if err != nil {
		return err
	}
	header := make([]byte, len(magic)+noncePrefix)
	if _, err := io.ReadFull(sealed, header); err != nil || string(header[:len(magic)]) != magic {
		return ErrNotBackup
	}
	prefix := header[len(magic):]
	limit := uint32(chunkBytes + aead.Overhead())
	for counter := uint32(0); ; counter++ {
		var size uint32
		if err := binary.Read(sealed, binary.BigEndian, &size); err != nil || size > limit || size < uint32(aead.Overhead()) {
			return ErrCorrupt
		}
		chunk := make([]byte, size)
		if _, err := io.ReadFull(sealed, chunk); err != nil {
			return ErrCorrupt
		}
		nonce := nonceFor(prefix, counter)
		if plain, err := aead.Open(nil, nonce, chunk, []byte(lastChunk)); err == nil {
			if _, err := out.Write(plain); err != nil {
				return err
			}
			if extra, _ := sealed.Read(make([]byte, 1)); extra != 0 {
				return ErrCorrupt
			}
			return nil
		}
		plain, err := aead.Open(nil, nonce, chunk, []byte(middleChunk))
		if err != nil {
			return ErrCorrupt
		}
		if _, err := out.Write(plain); err != nil {
			return err
		}
	}
}

func snapshot(ctx context.Context, dbPath, into string) (err error) {
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, into); err != nil {
		return fmt.Errorf("snapshot database: %w", err)
	}
	return nil
}

func Create(ctx context.Context, key []byte, dbPath, outPath string) (err error) {
	if _, err := sealer(key); err != nil {
		return err
	}
	if _, err := os.Stat(dbPath); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	scratch, err := os.MkdirTemp(filepath.Dir(outPath), ".backup-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(scratch)) }()
	plainPath := filepath.Join(scratch, "snapshot.db")
	if err := snapshot(ctx, dbPath, plainPath); err != nil {
		return err
	}
	plain, err := os.Open(plainPath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, plain.Close()) }()
	out, err := os.OpenFile(outPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateFile)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%w: %s", ErrExists, outPath)
	}
	if err != nil {
		return err
	}
	if err := errors.Join(Encrypt(key, plain, out), out.Sync(), out.Close()); err != nil {
		return errors.Join(err, os.Remove(outPath))
	}
	return nil
}

func verify(ctx context.Context, dbPath string) (err error) {
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	var result string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result); err != nil {
		return errors.Join(ErrCorrupt, err)
	}
	if result != "ok" {
		return fmt.Errorf("%w: integrity check says %q", ErrCorrupt, result)
	}
	return nil
}

func Restore(ctx context.Context, key []byte, backupPath, dbPath string) (err error) {
	if _, statErr := os.Stat(dbPath); statErr == nil {
		return fmt.Errorf("%w: %s", ErrExists, dbPath)
	}
	sealed, err := os.Open(backupPath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, sealed.Close()) }()
	partial := dbPath + ".restoring"
	out, err := os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, privateFile)
	if err != nil {
		return err
	}
	if err := errors.Join(Decrypt(key, sealed, out), out.Sync(), out.Close()); err != nil {
		return errors.Join(err, os.Remove(partial))
	}
	if err := verify(ctx, partial); err != nil {
		return errors.Join(err, os.Remove(partial))
	}
	return os.Rename(partial, dbPath)
}
