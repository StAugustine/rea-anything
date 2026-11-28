package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func derive(t *testing.T, apk []byte) []byte {
	t.Helper()
	dir := t.TempDir()
	source, out := filepath.Join(dir, "in.apk"), filepath.Join(dir, "out.xapk")
	if err := os.WriteFile(source, apk, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"xapk", "-apk", source, "-out", out, "-package", "org.example.app", "-name", "Example", "-version-code", "7", "-version-name", "1.7"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestXAPKWrapsTheAPKUnchangedAndIsReproducible(t *testing.T) {
	apk := []byte("PK\x03\x04 pretend apk bytes " + strings.Repeat("x", 500))
	first, second := derive(t, apk), derive(t, apk)
	if sha256.Sum256(first) != sha256.Sum256(second) {
		t.Fatal("two runs on the same input produced different files")
	}
	archive, err := zip.NewReader(bytes.NewReader(first), int64(len(first)))
	if err != nil || len(archive.File) != 2 || archive.File[0].Name != "manifest.json" || archive.File[1].Name != "base.apk" {
		t.Fatalf("%v %v", archive, err)
	}
	inner, err := archive.File[1].Open()
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(inner)
	if err != nil || !bytes.Equal(got, apk) {
		t.Fatalf("the wrapped APK differs: %v", err)
	}
	manifest, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(manifest)
	if err != nil || !strings.Contains(string(text), `"package_name":"org.example.app"`) || !strings.Contains(string(text), `"file":"base.apk"`) {
		t.Fatalf("%s %v", text, err)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{nil, {"ipa"}, {"xapk"}, {"xapk", "-apk", "/nonexistent", "-out", filepath.Join(t.TempDir(), "o"), "-package", "a", "-name", "b", "-version-code", "1", "-version-name", "1"}} {
		if err := run(args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}
