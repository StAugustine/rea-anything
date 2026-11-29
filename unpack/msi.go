package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	msiTableMark       = 0x4840
	msiPairBase        = 0x3800
	msiSingleBase      = 0x4800
	msiMaxPoolBytes    = 16 << 20
	msiMaxTextBytes    = 64 << 20
	msiMaxTableBytes   = 32 << 20
	msiMaxRows         = 1 << 20
	msiMaxColumns      = 64
	msiMaxCells        = 2 << 20
	msiMaxStrings      = 1 << 20
	msiWideStrings     = 0x80000000
	msiColumnString    = 0x800
	msiColumnValid     = 0x100
	msiColumnNullable  = 0x1000
	msiStringPoolTable = "_StringPool"
	msiStringDataTable = "_StringData"
	msiColumnsTable    = "_Columns"
)

var ErrBadMSI = errors.New("malformed installer database")

type msiColumn struct {
	name  string
	kind  uint16
	order int
}

type msiValue struct {
	text   string
	number int64
	null   bool
}

type msiTable struct {
	columns map[string]int
	rows    [][]msiValue
}

type msiDatabase struct {
	file    *cfbFile
	tables  map[string]cfbEntry
	streams map[string]cfbEntry
	strings []string
	wide    bool
	columns map[string][]msiColumn
}

func msiLetter(value uint16) byte {
	switch {
	case value < 10:
		return '0' + byte(value)
	case value < 36:
		return 'A' + byte(value-10)
	case value < 62:
		return 'a' + byte(value-36)
	case value == 62:
		return '.'
	}
	return '_'
}

func msiName(units []uint16) (name string, table bool) {
	var out strings.Builder
	for i, unit := range units {
		switch {
		case i == 0 && unit == msiTableMark:
			table = true
		case unit >= msiPairBase && unit < msiSingleBase:
			pair := unit - msiPairBase
			out.WriteByte(msiLetter(pair & 0x3f))
			out.WriteByte(msiLetter(pair >> 6))
		case unit >= msiSingleBase && unit < msiTableMark:
			out.WriteByte(msiLetter(unit - msiSingleBase))
		default:
			out.WriteRune(rune(unit))
		}
	}
	return out.String(), table
}

func (m *msiDatabase) raw(table string, most int64) ([]byte, error) {
	entry, ok := m.tables[table]
	if !ok {
		return nil, nil
	}
	return m.file.bytesOf(entry, most)
}

func (m *msiDatabase) loadStrings() error {
	pool, err := m.raw(msiStringPoolTable, msiMaxPoolBytes)
	if err != nil {
		return err
	}
	text, err := m.raw(msiStringDataTable, msiMaxTextBytes)
	if err != nil {
		return err
	}
	if _, present := m.tables[msiStringPoolTable]; !present {
		return fmt.Errorf("%w: a compound document that is not an installer database", ErrUnsupported)
	}
	if len(pool) < 4 {
		return fmt.Errorf("%w: no string pool", ErrBadMSI)
	}
	m.wide = binary.LittleEndian.Uint32(pool)&msiWideStrings != 0
	m.strings = []string{""}
	at := 0
	for slot := 4; slot+4 <= len(pool); slot += 4 {
		length := int(binary.LittleEndian.Uint16(pool[slot:]))
		references := int(binary.LittleEndian.Uint16(pool[slot+2:]))
		if length == 0 && references != 0 && slot+8 <= len(pool) {
			length = references<<16 | int(binary.LittleEndian.Uint16(pool[slot+4:]))
			slot += 4
		}
		if length > len(text)-at {
			return fmt.Errorf("%w: the string pool runs past its text", ErrBadMSI)
		}
		if len(m.strings) > msiMaxStrings {
			return fmt.Errorf("%w: more than %d strings", ErrBadMSI, msiMaxStrings)
		}
		m.strings = append(m.strings, string(text[at:at+length]))
		at += length
	}
	return nil
}

func (m *msiDatabase) width(kind uint16) int {
	switch {
	case kind&^msiColumnNullable == msiColumnString|msiColumnValid:
		return 2
	case kind&msiColumnString != 0:
		if m.wide {
			return 3
		}
		return 2
	case kind&0xff > 2:
		return 4
	}
	return 2
}

func (m *msiDatabase) value(kind uint16, raw []byte) (msiValue, error) {
	number := int64(0)
	for i := len(raw) - 1; i >= 0; i-- {
		number = number<<8 | int64(raw[i])
	}
	if kind&msiColumnString != 0 && kind&^msiColumnNullable != msiColumnString|msiColumnValid {
		if number >= int64(len(m.strings)) {
			return msiValue{}, fmt.Errorf("%w: string %d of %d", ErrBadMSI, number, len(m.strings))
		}
		return msiValue{text: m.strings[number], null: number == 0}, nil
	}
	if number == 0 {
		return msiValue{null: true}, nil
	}
	return msiValue{number: number - int64(1)<<(8*len(raw)-1)}, nil
}

func (m *msiDatabase) rows(name string, columns []msiColumn) (*msiTable, error) {
	data, err := m.raw(name, msiMaxTableBytes)
	if err != nil {
		return nil, err
	}
	table := &msiTable{columns: map[string]int{}}
	size := 0
	for i, column := range columns {
		table.columns[column.name] = i
		size += m.width(column.kind)
	}
	if size == 0 || len(data)/size > msiMaxRows || len(data)/size*len(columns) > msiMaxCells {
		return nil, fmt.Errorf("%w: table %q is too large", ErrBadMSI, name)
	}
	count := len(data) / size
	table.rows = make([][]msiValue, count)
	for row := range table.rows {
		table.rows[row] = make([]msiValue, len(columns))
	}
	at := 0
	for i, column := range columns {
		width := m.width(column.kind)
		for row := range count {
			value, err := m.value(column.kind, data[at+row*width:at+(row+1)*width])
			if err != nil {
				return nil, err
			}
			table.rows[row][i] = value
		}
		at += count * width
	}
	return table, nil
}

func (m *msiDatabase) loadColumns() error {
	schema := []msiColumn{
		{name: "Table", kind: msiColumnString | msiColumnValid | 64}, {name: "Number", kind: msiColumnValid | 2},
		{name: "Name", kind: msiColumnString | msiColumnValid | 64}, {name: "Type", kind: msiColumnValid | 2},
	}
	listed, err := m.rows(msiColumnsTable, schema)
	if err != nil {
		return err
	}
	m.columns = map[string][]msiColumn{}
	for _, row := range listed.rows {
		table := row[0].text
		if len(m.columns[table]) >= msiMaxColumns {
			return fmt.Errorf("%w: table %q has too many columns", ErrBadMSI, table)
		}
		m.columns[table] = append(m.columns[table], msiColumn{name: row[2].text, kind: uint16(row[3].number + 1<<15), order: int(row[1].number)})
	}
	for name, columns := range m.columns {
		for i, column := range columns {
			if column.order != i+1 {
				return fmt.Errorf("%w: columns of %q are out of order", ErrBadMSI, name)
			}
		}
	}
	return nil
}

func (m *msiDatabase) table(name string) (*msiTable, error) {
	columns, ok := m.columns[name]
	if !ok {
		return &msiTable{columns: map[string]int{}}, nil
	}
	return m.rows(name, columns)
}

func (t *msiTable) field(row []msiValue, column string) msiValue {
	index, ok := t.columns[column]
	if !ok || index >= len(row) {
		return msiValue{null: true}
	}
	return row[index]
}

func openMSI(source io.ReaderAt, size int64) (*msiDatabase, error) {
	file, err := openCFB(source, size)
	if err != nil {
		return nil, err
	}
	m := &msiDatabase{file: file, tables: map[string]cfbEntry{}, streams: map[string]cfbEntry{}}
	for _, entry := range file.entries {
		if entry.kind != cfbStreamEntry {
			continue
		}
		name, table := msiName(entry.name)
		if table {
			m.tables[name] = entry
		} else {
			m.streams[name] = entry
		}
	}
	if err := m.loadStrings(); err != nil {
		return nil, err
	}
	if err := m.loadColumns(); err != nil {
		return nil, err
	}
	return m, nil
}
