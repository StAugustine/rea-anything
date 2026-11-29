package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"unicode/utf16"
)

const builtSector = 512

func tableName(name string) []uint16 {
	units := []uint16{msiTableMark}
	position := func(letter byte) uint16 {
		for value := uint16(0); value < 64; value++ {
			if msiLetter(value) == letter {
				return value
			}
		}
		return 0
	}
	for at := 0; at < len(name); at += 2 {
		if at+1 < len(name) {
			units = append(units, msiPairBase+position(name[at])+position(name[at+1])<<6)
		} else {
			units = append(units, msiSingleBase+position(name[at]))
		}
	}
	return units
}

type builtStream struct {
	name []uint16
	data []byte
}

func buildCompound(streams []builtStream) []byte {
	directorySectors := (len(streams) + 1 + 3) / 4
	small := []byte{}
	smallTable := []uint32{}
	type placed struct{ start, size uint32 }
	places := make([]placed, len(streams))
	for i, stream := range streams {
		if len(stream.data) >= cfbDefaultCutoff || len(stream.data) == 0 {
			continue
		}
		places[i] = placed{uint32(len(small) >> cfbMiniShift), uint32(len(stream.data))}
		count := (len(stream.data) + 63) / 64
		for k := range count {
			next := uint32(len(smallTable) + 1)
			if k == count-1 {
				next = cfbEndOfChain
			}
			smallTable = append(smallTable, next)
		}
		small = append(small, stream.data...)
		small = append(small, make([]byte, count*64-len(stream.data))...)
	}
	table := []uint32{0xfffffffd}
	body := [][]byte{nil}
	chain := func(data []byte) uint32 {
		start := uint32(len(table))
		count := (len(data) + builtSector - 1) / builtSector
		for k := range count {
			next := uint32(len(table) + 1)
			if k == count-1 {
				next = cfbEndOfChain
			}
			table = append(table, next)
			sector := make([]byte, builtSector)
			copy(sector, data[k*builtSector:])
			body = append(body, sector)
		}
		return start
	}
	directoryStart := chain(make([]byte, directorySectors*builtSector))
	smallTableBytes := make([]byte, builtSector)
	for i := range smallTableBytes {
		smallTableBytes[i] = 0xff
	}
	for i, value := range smallTable {
		binary.LittleEndian.PutUint32(smallTableBytes[4*i:], value)
	}
	smallTableStart := chain(smallTableBytes)
	rootStart := uint32(cfbEndOfChain)
	if len(small) > 0 {
		rootStart = chain(small)
	}
	for i, stream := range streams {
		if len(stream.data) >= cfbDefaultCutoff {
			places[i] = placed{chain(stream.data), uint32(len(stream.data))}
		}
	}
	entry := func(name []uint16, kind uint8, start, size uint32) []byte {
		raw := make([]byte, cfbEntryBytes)
		for i, unit := range name {
			binary.LittleEndian.PutUint16(raw[2*i:], unit)
		}
		binary.LittleEndian.PutUint16(raw[64:], uint16(2*len(name)+2))
		raw[66] = kind
		binary.LittleEndian.PutUint32(raw[116:], start)
		binary.LittleEndian.PutUint32(raw[120:], size)
		return raw
	}
	directory := entry(utf16.Encode([]rune("Root Entry")), cfbRootEntry, rootStart, uint32(len(small)))
	for i, stream := range streams {
		directory = append(directory, entry(stream.name, cfbStreamEntry, places[i].start, places[i].size)...)
	}
	for at := 0; at < len(directory); at += builtSector {
		copy(body[int(directoryStart)+at/builtSector], directory[at:min(len(directory), at+builtSector)])
	}
	allocation := make([]byte, builtSector)
	for i := range allocation {
		allocation[i] = 0xff
	}
	for i, value := range table {
		binary.LittleEndian.PutUint32(allocation[4*i:], value)
	}
	body[0] = allocation
	header := make([]byte, cfbHeaderBytes)
	copy(header, cfbMagic)
	binary.LittleEndian.PutUint16(header[26:], 3)
	binary.LittleEndian.PutUint16(header[28:], 0xfffe)
	binary.LittleEndian.PutUint16(header[30:], 9)
	binary.LittleEndian.PutUint16(header[32:], cfbMiniShift)
	binary.LittleEndian.PutUint32(header[44:], 1)
	binary.LittleEndian.PutUint32(header[48:], directoryStart)
	binary.LittleEndian.PutUint32(header[56:], cfbDefaultCutoff)
	binary.LittleEndian.PutUint32(header[60:], smallTableStart)
	binary.LittleEndian.PutUint32(header[64:], 1)
	binary.LittleEndian.PutUint32(header[68:], cfbEndOfChain)
	for slot := range cfbHeaderSlots {
		binary.LittleEndian.PutUint32(header[76+4*slot:], 0xffffffff)
	}
	binary.LittleEndian.PutUint32(header[76:], 0)
	return append(header, bytes.Join(body, nil)...)
}

type builtDatabase struct {
	strings []string
	columns [][4]uint16
	tables  map[string][]byte
}

func (b *builtDatabase) text(value string) uint16 {
	if value == "" {
		return 0
	}
	for i, known := range b.strings {
		if known == value {
			return uint16(i + 1)
		}
	}
	b.strings = append(b.strings, value)
	return uint16(len(b.strings))
}

func (b *builtDatabase) table(name string, columns []msiColumn, rows [][]any) {
	for i, column := range columns {
		b.columns = append(b.columns, [4]uint16{b.text(name), uint16(i+1) ^ 0x8000, b.text(column.name), column.kind ^ 0x8000})
	}
	data := []byte{}
	for i, column := range columns {
		for _, row := range rows {
			switch value := row[i].(type) {
			case string:
				data = binary.LittleEndian.AppendUint16(data, b.text(value))
			case int:
				if column.kind&0xff > 2 {
					data = binary.LittleEndian.AppendUint32(data, uint32(value)^0x80000000)
				} else {
					data = binary.LittleEndian.AppendUint16(data, uint16(value)^0x8000)
				}
			}
		}
	}
	b.tables[name] = data
}

func (b *builtDatabase) compound(extra ...builtStream) []byte {
	pool := []byte{0, 0, 0, 0}
	text := []byte{}
	for _, value := range b.strings {
		pool = binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(pool, uint16(len(value))), 1)
		text = append(text, value...)
	}
	listed := []byte{}
	for field := range 4 {
		for _, column := range b.columns {
			listed = binary.LittleEndian.AppendUint16(listed, column[field])
		}
	}
	streams := []builtStream{{tableName(msiStringPoolTable), pool}, {tableName(msiStringDataTable), text}, {tableName(msiColumnsTable), listed}}
	names := []string{}
	for name := range b.tables {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		streams = append(streams, builtStream{tableName(name), b.tables[name]})
	}
	return buildCompound(append(streams, extra...))
}

func builtInstaller() *builtDatabase {
	b := &builtDatabase{tables: map[string][]byte{}}
	text := func(name string) msiColumn {
		return msiColumn{name: name, kind: msiColumnString | msiColumnValid | 72}
	}
	b.table("File", []msiColumn{text("File"), text("Component_"), text("FileName"), {name: "FileSize", kind: msiColumnValid | 4}, {name: "Sequence", kind: msiColumnValid | 2}}, [][]any{
		{"exe0", "main", "TOOL~1.EXE|tool.exe", 70000, 1},
		{"doc0", "docs", "README", 12, 2},
	})
	b.table("Media", []msiColumn{{name: "DiskId", kind: msiColumnValid | 2}, {name: "LastSequence", kind: msiColumnValid | 4}, text("Cabinet")}, [][]any{{1, 2, "#files.cab"}})
	return b
}

func TestInstallerDatabaseTablesAreRead(t *testing.T) {
	big := bytes.Repeat([]byte("cabinet bytes. "), 600)
	data := builtInstaller().compound(builtStream{utf16.Encode([]rune("files.cab")), big})
	m, err := openMSI(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files, err := m.table("File")
	if err != nil || len(files.rows) != 2 {
		t.Fatalf("%+v %v", files, err)
	}
	first := files.rows[0]
	if files.field(first, "File").text != "exe0" || files.field(first, "FileName").text != "TOOL~1.EXE|tool.exe" || files.field(first, "FileSize").number != 70000 || files.field(files.rows[1], "Sequence").number != 2 {
		t.Fatalf("%+v", files.rows)
	}
	if missing := files.field(first, "Nope"); !missing.null {
		t.Fatalf("%+v", missing)
	}
	media, err := m.table("Media")
	if err != nil || len(media.rows) != 1 || media.field(media.rows[0], "Cabinet").text != "#files.cab" {
		t.Fatalf("%+v %v", media, err)
	}
	if absent, err := m.table("Registry"); err != nil || len(absent.rows) != 0 {
		t.Fatalf("a table the database lacks reads as empty: %+v %v", absent, err)
	}
	stream, ok := m.streams["files.cab"]
	if !ok {
		t.Fatalf("%v", m.streams)
	}
	reader, err := m.file.open(stream)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(reader); err != nil || !bytes.Equal(got, big) {
		t.Fatalf("a stream kept in whole sectors: %d bytes %v", len(got), err)
	}
	if name, table := msiName(tableName("_StringPool")); name != "_StringPool" || !table {
		t.Fatalf("%q %v", name, table)
	}
}

func TestHostileCompoundDocumentsAreRefused(t *testing.T) {
	big := bytes.Repeat([]byte("x"), 5000)
	good := builtInstaller().compound(builtStream{utf16.Encode([]rune("files.cab")), big})
	readAll := func(data []byte) error {
		m, err := openMSI(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return err
		}
		for name := range m.columns {
			if _, err := m.table(name); err != nil {
				return err
			}
		}
		for _, entry := range m.streams {
			reader, err := m.file.open(entry)
			if err != nil {
				return err
			}
			if _, err := io.Copy(io.Discard, reader); err != nil {
				return err
			}
		}
		return nil
	}
	if err := readAll(good); err != nil {
		t.Fatal(err)
	}
	table := cfbHeaderBytes
	cases := map[string]func(d []byte){
		"wrong signature":            func(d []byte) { d[0] = 0 },
		"sector size":                func(d []byte) { binary.LittleEndian.PutUint16(d[30:], 20) },
		"small sector size":          func(d []byte) { binary.LittleEndian.PutUint16(d[32:], 9) },
		"more tables than sectors":   func(d []byte) { binary.LittleEndian.PutUint32(d[44:], 1<<30) },
		"table outside the file":     func(d []byte) { binary.LittleEndian.PutUint32(d[76:], 1<<20) },
		"directory outside the file": func(d []byte) { binary.LittleEndian.PutUint32(d[48:], 1<<20) },
		"directory chain loops":      func(d []byte) { binary.LittleEndian.PutUint32(d[table+4:], 1) },
		"small table chain loops": func(d []byte) {
			start := binary.LittleEndian.Uint32(d[60:])
			binary.LittleEndian.PutUint32(d[table+4*int(start):], start)
		},
		"name longer than its field": func(d []byte) {
			directory := (int(binary.LittleEndian.Uint32(d[48:])) + 1) * builtSector
			binary.LittleEndian.PutUint16(d[directory+cfbEntryBytes+64:], 200)
		},
		"stream larger than the file": func(d []byte) {
			directory := (int(binary.LittleEndian.Uint32(d[48:])) + 1) * builtSector
			binary.LittleEndian.PutUint32(d[directory+cfbEntryBytes+120:], 1<<30)
		},
		"stream longer than its chain": func(d []byte) {
			directory := (int(binary.LittleEndian.Uint32(d[48:])) + 1) * builtSector
			binary.LittleEndian.PutUint32(d[directory+cfbEntryBytes+120:], 4000)
		},
		"no root entry": func(d []byte) {
			directory := (int(binary.LittleEndian.Uint32(d[48:])) + 1) * builtSector
			d[directory+66] = cfbStreamEntry
		},
	}
	for name, change := range cases {
		damaged := bytes.Clone(good)
		change(damaged)
		if err := readAll(damaged); !errors.Is(err, ErrBadCompound) && !errors.Is(err, ErrBadMSI) && !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
	metadata := int(binary.LittleEndian.Uint32(good[60:])+3) * builtSector
	for at := 8; at < metadata; at++ {
		for _, flip := range []byte{0x01, 0x80, 0xff} {
			good[at] ^= flip
			if err := readAll(good); err != nil && !errors.Is(err, ErrBadCompound) && !errors.Is(err, ErrBadMSI) && !errors.Is(err, ErrUnsupported) {
				t.Fatalf("byte %d: %v", at, err)
			}
			good[at] ^= flip
		}
	}
}

func TestDatabasesThatContradictThemselvesAreRefused(t *testing.T) {
	cases := map[string]func(b *builtDatabase) []byte{
		"a string the pool does not have": func(b *builtDatabase) []byte {
			binary.LittleEndian.PutUint16(b.tables["File"], 9999)
			return b.compound()
		},
		"columns out of order": func(b *builtDatabase) []byte {
			b.columns[0][1], b.columns[1][1] = b.columns[1][1], b.columns[0][1]
			return b.compound()
		},
		"a pool that runs past its text": func(b *builtDatabase) []byte {
			data := b.compound()
			at := bytes.Index(data, []byte{0, 0, 0, 0, 4, 0, 1, 0})
			binary.LittleEndian.PutUint16(data[at+4:], 60000)
			return data
		},
	}
	for name, build := range cases {
		data := build(builtInstaller())
		m, err := openMSI(bytes.NewReader(data), int64(len(data)))
		if err == nil {
			_, err = m.table("File")
		}
		if !errors.Is(err, ErrBadMSI) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRealInstallerListsItsFilesAndCabinet(t *testing.T) {
	sample := filepath.Join("..", "samples", "msi", "starship-i686-pc-windows-msvc.msi")
	file, err := os.Open(sample)
	if err != nil {
		t.Skip("sample not downloaded; run tools/fetch-samples.sh --only msi")
	}
	defer func() { _ = file.Close() }()
	m, err := openMSI(file, fileSize(file))
	if err != nil {
		t.Fatal(err)
	}
	files, err := m.table("File")
	if err != nil || len(files.rows) != 2 {
		t.Fatalf("%+v %v", files, err)
	}
	found := false
	for _, row := range files.rows {
		if files.field(row, "FileName").text == "starship.exe" && files.field(row, "FileSize").number == 10956576 {
			found = true
		}
	}
	media, err := m.table("Media")
	if err != nil || !found || len(media.rows) != 1 || media.field(media.rows[0], "Cabinet").text != "#media1.cab" || m.streams["media1.cab"].size != 3597727 {
		t.Fatalf("%v %+v %v", found, media, err)
	}
}
