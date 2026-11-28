package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type entry struct {
	name   string
	body   string
	kind   byte
	target string
	mode   fs.FileMode
}

func tarOf(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	for _, e := range entries {
		kind := e.kind
		if kind == 0 {
			kind = tar.TypeReg
		}
		header := &tar.Header{Name: e.name, Typeflag: kind, Linkname: e.target, Mode: 0o644, Size: int64(len(e.body))}
		if err := writer.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func zipOf(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, e := range entries {
		header := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			header.SetMode(e.mode)
		}
		out, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func gz(t *testing.T, data []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func small() Limits {
	return Limits{MaxTotalBytes: 4096, MaxFileBytes: 1024, MaxFiles: 8, MaxPathDepth: 4, MaxLayers: 2}
}

func unpack(t *testing.T, data []byte, limits Limits) (Manifest, string, error) {
	t.Helper()
	dir := t.TempDir()
	archive := filepath.Join(dir, "archive")
	if err := os.WriteFile(archive, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	manifest, err := Extract(archive, out, limits)
	return manifest, out, err
}

func filesUnder(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			found = append(found, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestUnpacksOrdinaryArchives(t *testing.T) {
	content := []entry{{name: "app/", kind: tar.TypeDir}, {name: "app/bin/tool", body: "binary"}, {name: "app/readme.txt", body: "hello"}}
	zipped := zipOf(t, entry{name: "app/", mode: fs.ModeDir | 0o755}, entry{name: "app/bin/tool", body: "binary", mode: 0o755}, entry{name: "app/readme.txt", body: "hello"})
	cases := map[string]struct {
		data   []byte
		format string
		layers string
	}{
		"zip":     {zipped, FormatZIP, "zip"},
		"tar":     {tarOf(t, content...), FormatTAR, "tar"},
		"tar.gz":  {gz(t, tarOf(t, content...)), FormatGZIP, "gzip,tar"},
		"gz file": {gz(t, []byte("just one file")), FormatGZIP, "gzip"},
	}
	for name, tc := range cases {
		manifest, out, err := unpack(t, tc.data, small())
		if err != nil || manifest.Format != tc.format || strings.Join(manifest.Layers, ",") != tc.layers {
			t.Errorf("%s: %+v %v", name, manifest, err)
			continue
		}
		if name == "gz file" {
			if got, err := os.ReadFile(filepath.Join(out, "data")); err != nil || string(got) != "just one file" || manifest.TotalBytes != 13 {
				t.Errorf("%s: %q %v %+v", name, got, err, manifest)
			}
			continue
		}
		got, err := os.ReadFile(filepath.Join(out, "app", "bin", "tool"))
		if err != nil || string(got) != "binary" || len(manifest.Files) != 2 || manifest.TotalBytes != 11 || manifest.Directories < 1 {
			t.Errorf("%s: %q %v %+v", name, got, err, manifest)
		}
		info, err := os.Stat(filepath.Join(out, "app", "bin", "tool"))
		if err != nil || info.Mode().Perm() != 0o644 {
			t.Errorf("%s: unpacked files must never be executable: %v %v", name, info, err)
		}
	}
}

func TestRejectsHostileArchivesAndLeavesNothingBehind(t *testing.T) {
	bomb := strings.Repeat("0", 1<<20)
	long := strings.Repeat("a/", 9) + "x"
	cases := map[string]struct {
		data []byte
		want error
	}{
		"zip bomb over the per-file limit":    {zipOf(t, entry{name: "bomb", body: bomb}), ErrFileTooLarge},
		"gzip bomb over the per-file limit":   {gz(t, []byte(bomb)), ErrFileTooLarge},
		"tar.gz bomb over the per-file limit": {gz(t, tarOf(t, entry{name: "bomb", body: bomb})), ErrFileTooLarge},
		"many small files over the total":     {zipOf(t, entry{name: "1", body: strings.Repeat("a", 1000)}, entry{name: "2", body: strings.Repeat("a", 1000)}, entry{name: "3", body: strings.Repeat("a", 1000)}, entry{name: "4", body: strings.Repeat("a", 1000)}, entry{name: "5", body: strings.Repeat("a", 1000)}), ErrTotalTooBig},
		"too many entries in a zip":           {zipOf(t, entry{name: "1"}, entry{name: "2"}, entry{name: "3"}, entry{name: "4"}, entry{name: "5"}, entry{name: "6"}, entry{name: "7"}, entry{name: "8"}, entry{name: "9"}), ErrTooManyFiles},
		"too many entries in a tar":           {tarOf(t, entry{name: "1"}, entry{name: "2"}, entry{name: "3"}, entry{name: "4"}, entry{name: "5"}, entry{name: "6"}, entry{name: "7"}, entry{name: "8"}, entry{name: "9"}), ErrTooManyFiles},
		"path nested too deeply":              {tarOf(t, entry{name: long, body: "x"}), ErrTooDeep},
		"gzip inside gzip inside gzip":        {gz(t, gz(t, gz(t, []byte("deep")))), ErrTooManyWraps},
		"zip traversal":                       {zipOf(t, entry{name: "../escape", body: "x"}), ErrUnsafePath},
		"zip traversal in the middle":         {zipOf(t, entry{name: "a/../../escape", body: "x"}), ErrUnsafePath},
		"tar traversal":                       {tarOf(t, entry{name: "ok", body: "x"}, entry{name: "../../escape", body: "x"}), ErrUnsafePath},
		"absolute path":                       {tarOf(t, entry{name: "/etc/cron.d/job", body: "x"}), ErrUnsafePath},
		"windows drive path":                  {zipOf(t, entry{name: "C:/Windows/x", body: "x"}), ErrUnsafePath},
		"backslash traversal":                 {zipOf(t, entry{name: "..\\..\\escape", body: "x"}), ErrUnsafePath},
		"nul in name":                         {zipOf(t, entry{name: "a\x00b", body: "x"}), ErrUnsafePath},
		"dot only":                            {zipOf(t, entry{name: ".", body: "x"}), ErrUnsafePath},
		"symlink to an absolute path":         {tarOf(t, entry{name: "link", kind: tar.TypeSymlink, target: "/etc/passwd"}), ErrUnsafeLink},
		"symlink climbing out":                {tarOf(t, entry{name: "a/link", kind: tar.TypeSymlink, target: "../../outside"}), ErrUnsafeLink},
		"hard link climbing out":              {tarOf(t, entry{name: "a/b/link", kind: tar.TypeLink, target: "../outside"}), ErrUnsafeLink},
		"zip symlink climbing out":            {zipOf(t, entry{name: "link", body: "../outside", mode: fs.ModeSymlink | 0o777}), ErrUnsafeLink},
		"write through a link":                {tarOf(t, entry{name: "dir", kind: tar.TypeSymlink, target: "real"}, entry{name: "dir/file", body: "x"}), ErrThroughLink},
		"device node":                         {tarOf(t, entry{name: "dev", kind: tar.TypeChar}), ErrUnsafeType},
		"fifo":                                {tarOf(t, entry{name: "pipe", kind: tar.TypeFifo}), ErrUnsafeType},
		"same file twice":                     {tarOf(t, entry{name: "a", body: "1"}, entry{name: "a", body: "2"}), ErrDuplicate},
		"same file twice after cleaning":      {tarOf(t, entry{name: "a", body: "1"}, entry{name: "./a", body: "2"}), ErrDuplicate},
		"not an archive":                      {[]byte("plain text, not an archive"), ErrUnsupported},
		"empty":                               {nil, ErrUnsupported},
	}
	for name, tc := range cases {
		_, out, err := unpack(t, tc.data, small())
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
		if escaped := filesUnder(t, filepath.Dir(out)); len(escaped) != 1 {
			t.Errorf("%s: something was written outside the output directory: %v", name, escaped)
		}
	}
}

func TestDamagedArchivesFail(t *testing.T) {
	whole := tarOf(t, entry{name: "a", body: strings.Repeat("x", 600)})
	lying := tarOf(t, entry{name: "a", body: "short"})
	copy(lying[124:136], []byte("00000001000\x00"))
	cases := map[string][]byte{
		"truncated tar":           whole[:700],
		"tar header size lies":    lying[:1024],
		"truncated gzip":          gz(t, whole)[:40],
		"truncated zip":           zipOf(t, entry{name: "a", body: "x"})[:30],
		"zip with a broken entry": corruptZip(t),
	}
	for name, data := range cases {
		_, out, err := unpack(t, data, small())
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
}

func corruptZip(t *testing.T) []byte {
	t.Helper()
	data := zipOf(t, entry{name: "a", body: strings.Repeat("payload ", 40)})
	position := bytes.Index(data, []byte("a")) + 8
	data[position] ^= 0xff
	data[position+1] ^= 0xff
	return data
}

func TestLinksInsideTheArchiveAreRecordedNotCreated(t *testing.T) {
	data := tarOf(t,
		entry{name: "Versions/A/lib", body: "library"},
		entry{name: "Versions/Current", kind: tar.TypeSymlink, target: "A"},
		entry{name: "lib", kind: tar.TypeSymlink, target: "Versions/Current/lib"},
		entry{name: "copy", kind: tar.TypeLink, target: "Versions/A/lib"},
	)
	manifest, out, err := unpack(t, data, small())
	if err != nil || strings.Join(manifest.SkippedLinks, ",") != "Versions/Current,lib,copy" || len(manifest.Files) != 1 {
		t.Fatalf("%+v %v", manifest, err)
	}
	for _, name := range manifest.SkippedLinks {
		if _, err := os.Lstat(filepath.Join(out, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s exists on disk: %v", name, err)
		}
	}
}

func TestLimitsAreExactAtTheBoundary(t *testing.T) {
	limits := small()
	exact := strings.Repeat("a", int(limits.MaxFileBytes))
	if _, _, err := unpack(t, zipOf(t, entry{name: "a", body: exact}), limits); err != nil {
		t.Fatalf("a file exactly at the limit: %v", err)
	}
	if _, _, err := unpack(t, zipOf(t, entry{name: "a", body: exact + "a"}), limits); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("one byte over: %v", err)
	}
	four := []entry{{name: "1", body: exact}, {name: "2", body: exact}, {name: "3", body: exact}, {name: "4", body: exact}}
	if manifest, _, err := unpack(t, zipOf(t, four...), limits); err != nil || manifest.TotalBytes != limits.MaxTotalBytes {
		t.Fatalf("total exactly at the limit: %+v %v", manifest, err)
	}
	if _, _, err := unpack(t, zipOf(t, append(four, entry{name: "5", body: "a"})...), limits); !errors.Is(err, ErrTotalTooBig) {
		t.Fatalf("one byte over the total: %v", err)
	}
	deep := strings.Repeat("d/", limits.MaxPathDepth-1) + "f"
	if _, _, err := unpack(t, tarOf(t, entry{name: deep, body: "x"}), limits); err != nil {
		t.Fatalf("path exactly at the depth limit: %v", err)
	}
	if _, _, err := unpack(t, gz(t, gz(t, []byte("two layers"))), limits); err != nil {
		t.Fatalf("layers exactly at the limit: %v", err)
	}
}

func TestRefusesANonEmptyOutputAndBadLimits(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.zip")
	if err := os.WriteFile(archive, zipOf(t, entry{name: "a", body: "x"}), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "keep"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Extract(archive, out, small()); !errors.Is(err, ErrOutputExists) {
		t.Fatalf("%v", err)
	}
	if kept, err := os.ReadFile(filepath.Join(out, "keep")); err != nil || string(kept) != "mine" {
		t.Fatalf("existing content was touched: %q %v", kept, err)
	}
	if _, err := Extract(archive, filepath.Join(dir, "fresh"), Limits{}); err == nil {
		t.Fatal("zero limits accepted")
	}
}

func TestCommandPrintsAManifestOrFails(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.tar")
	if err := os.WriteFile(archive, tarOf(t, entry{name: "bin/tool", body: "binary"}), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := run([]string{"-in", archive, "-out", filepath.Join(dir, "out")}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	var manifest Manifest
	if err := json.Unmarshal(stdout.Bytes(), &manifest); err != nil || manifest.Format != FormatTAR || manifest.Files[0].Path != "bin/tool" {
		t.Fatalf("%s %v", stdout.String(), err)
	}
	if err := run([]string{"-in", archive, "-out", filepath.Join(dir, "tiny"), "-max-file-bytes", "2"}, &stdout, &stderr); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("%v", err)
	}
	if err := run([]string{"-in", archive}, &stdout, &stderr); err == nil {
		t.Fatal("missing output directory accepted")
	}
}
