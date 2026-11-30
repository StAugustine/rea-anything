package filekind

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"runtime"
	"testing"
)

func entryFlood(entries int) []byte {
	var data bytes.Buffer
	data.WriteString("PK\x03\x04")
	data.Write(make([]byte, 26))
	start := data.Len()
	record := make([]byte, zipHeaderLen+1)
	binary.LittleEndian.PutUint32(record, zipHeaderSignature)
	binary.LittleEndian.PutUint16(record[28:], 1)
	record[zipHeaderLen] = 'a'
	for range entries {
		data.Write(record)
	}
	end := make([]byte, zipEndLen)
	binary.LittleEndian.PutUint32(end, zipEndSignature)
	binary.LittleEndian.PutUint16(end[8:], uint16(entries))
	binary.LittleEndian.PutUint16(end[10:], uint16(entries))
	binary.LittleEndian.PutUint32(end[12:], uint32(data.Len()-start))
	binary.LittleEndian.PutUint32(end[16:], uint32(start))
	data.Write(end)
	return data.Bytes()
}

func TestEntryFloodIsRefusedWithoutHoldingEveryEntry(t *testing.T) {
	data := entryFlood(1_000_000)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	got, err := detect(t, data)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ErrUnknown) {
		t.Fatalf("a million entries: %q %v", got, err)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 64<<20 {
		t.Fatalf("detection allocated %d bytes for a %d byte directory", grew, len(data))
	}
}

func TestEntryCountAtTheLimitIsAccepted(t *testing.T) {
	got, err := detect(t, entryFlood(MaxArchiveEntries))
	if err != nil || got != ZIP {
		t.Fatalf("%q %v", got, err)
	}
}

func TestRecordCountMustMatchTheDirectoryEnd(t *testing.T) {
	data := entryFlood(3)
	binary.LittleEndian.PutUint16(data[len(data)-zipEndLen+10:], 4)
	if got, err := detect(t, data); !errors.Is(err, ErrUnknown) {
		t.Fatalf("%q %v", got, err)
	}
}

func asZip64(t *testing.T, data []byte) []byte {
	t.Helper()
	endAt := len(data) - zipEndLen
	classic := data[endAt:]
	records := uint64(binary.LittleEndian.Uint16(classic[10:]))
	end64 := make([]byte, zipEnd64Len)
	binary.LittleEndian.PutUint32(end64, zipEnd64Signature)
	binary.LittleEndian.PutUint64(end64[4:], zipEnd64Len-12)
	binary.LittleEndian.PutUint64(end64[24:], records)
	binary.LittleEndian.PutUint64(end64[32:], records)
	binary.LittleEndian.PutUint64(end64[40:], uint64(binary.LittleEndian.Uint32(classic[12:])))
	binary.LittleEndian.PutUint64(end64[48:], uint64(binary.LittleEndian.Uint32(classic[16:])))
	locator := make([]byte, zipEnd64LocLen)
	binary.LittleEndian.PutUint32(locator, zipEnd64LocSignature)
	binary.LittleEndian.PutUint64(locator[8:], uint64(endAt))
	binary.LittleEndian.PutUint32(locator[16:], 1)
	result := append([]byte{}, data[:endAt]...)
	result = append(result, end64...)
	result = append(result, locator...)
	tail := append([]byte{}, classic...)
	for _, field := range []int{8, 10} {
		binary.LittleEndian.PutUint16(tail[field:], 0xffff)
	}
	binary.LittleEndian.PutUint32(tail[12:], 0xffffffff)
	binary.LittleEndian.PutUint32(tail[16:], 0xffffffff)
	return append(result, tail...)
}

func TestZip64ArchiveIsRead(t *testing.T) {
	data := asZip64(t, zipOf(t, "AndroidManifest.xml", "classes.dex"))
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatalf("standard reader rejects the fixture: %v", err)
	}
	if got, err := detect(t, data); err != nil || got != APK {
		t.Fatalf("%q %v", got, err)
	}
}

func TestPrefixedArchiveIsRead(t *testing.T) {
	inner := zipOf(t, "Payload/Demo.app/Info.plist")
	prefix := []byte("PK\x03\x04 self extracting stub ")
	if got, err := detect(t, append(prefix, inner...)); err != nil || got != IPA {
		t.Fatalf("%q %v", got, err)
	}
}

func TestDirectoryAgreesWithTheStandardReader(t *testing.T) {
	archives := [][]byte{
		zipOf(t),
		zipOf(t, "a", "b/c.class", "META-INF/MANIFEST.MF"),
		entryFlood(70_000),
	}
	for index, data := range archives {
		standard, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		if err := walkZipDirectory(bytes.NewReader(data), int64(len(data)), MaxArchiveEntries, func(name string) { names = append(names, name) }); err != nil {
			t.Fatalf("archive %d: %v", index, err)
		}
		if len(names) != len(standard.File) {
			t.Fatalf("archive %d: %d names, standard reader has %d", index, len(names), len(standard.File))
		}
		for i, file := range standard.File {
			if names[i] != file.Name {
				t.Fatalf("archive %d entry %d: %q vs %q", index, i, names[i], file.Name)
			}
		}
	}
}
