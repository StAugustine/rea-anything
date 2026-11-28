package main

import (
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"unicode/utf16"
)

type plistWriter struct {
	objects [][]byte
}

func (w *plistWriter) add(object []byte) int {
	w.objects = append(w.objects, object)
	return len(w.objects) - 1
}

func (w *plistWriter) text(value string) int {
	if len(value) < 15 {
		return w.add(append([]byte{0x50 | byte(len(value))}, value...))
	}
	return w.add(append([]byte{0x5f, 0x10, byte(len(value))}, value...))
}

func (w *plistWriter) wide(value string) int {
	units := utf16.Encode([]rune(value))
	object := []byte{0x60 | byte(len(units))}
	for _, unit := range units {
		object = binary.BigEndian.AppendUint16(object, unit)
	}
	return w.add(object)
}

func (w *plistWriter) flag(value bool) int {
	if value {
		return w.add([]byte{0x09})
	}
	return w.add([]byte{0x08})
}

func (w *plistWriter) number(value uint16) int {
	return w.add([]byte{0x11, byte(value >> 8), byte(value)})
}

func (w *plistWriter) list(items ...int) int {
	object := []byte{0xa0 | byte(len(items))}
	for _, item := range items {
		object = append(object, byte(item))
	}
	return w.add(object)
}

func (w *plistWriter) dictionary(pairs ...int) int {
	object := []byte{0xd0 | byte(len(pairs)/2)}
	for i := 0; i < len(pairs); i += 2 {
		object = append(object, byte(pairs[i]))
	}
	for i := 1; i < len(pairs); i += 2 {
		object = append(object, byte(pairs[i]))
	}
	return w.add(object)
}

func (w *plistWriter) bytes(top int) []byte {
	out := []byte(plistMagic)
	offsets := make([]int, len(w.objects))
	for i, object := range w.objects {
		offsets[i] = len(out)
		out = append(out, object...)
	}
	table := len(out)
	for _, offset := range offsets {
		out = binary.BigEndian.AppendUint16(out, uint16(offset))
	}
	trailer := make([]byte, plistTrailer)
	trailer[6], trailer[7] = 2, 1
	binary.BigEndian.PutUint64(trailer[8:], uint64(len(w.objects)))
	binary.BigEndian.PutUint64(trailer[16:], uint64(top))
	binary.BigEndian.PutUint64(trailer[24:], uint64(table))
	return append(out, trailer...)
}

func demoInfo() []byte {
	w := &plistWriter{}
	schemes := w.dictionary(w.text("CFBundleURLSchemes"), w.list(w.text("demo"), w.text("demo-auth")))
	transport := w.dictionary(w.text("NSAllowsArbitraryLoads"), w.flag(true))
	top := w.dictionary(
		w.text("CFBundleIdentifier"), w.text("org.example.demo"),
		w.text("CFBundleDisplayName"), w.wide("演示"),
		w.text("CFBundleShortVersionString"), w.text("2.1"),
		w.text("CFBundleVersion"), w.text("77"),
		w.text("MinimumOSVersion"), w.text("15.0"),
		w.text("CFBundleExecutable"), w.text("Demo"),
		w.text("NSCameraUsageDescription"), w.text("scan codes"),
		w.text("NSMadeUpUsageDescription"), w.text("because"),
		w.text("CFBundleURLTypes"), w.list(schemes),
		w.text("UIBackgroundModes"), w.list(w.text("audio")),
		w.text("NSAppTransportSecurity"), transport,
		w.text("LSRequiresIPhoneOS"), w.number(1),
	)
	return w.bytes(top)
}

func TestBinaryPropertyListIsReadIntoPlainValues(t *testing.T) {
	info, err := parsePlist(demoInfo())
	if err != nil {
		t.Fatal(err)
	}
	if info["CFBundleIdentifier"] != "org.example.demo" || info["CFBundleDisplayName"] != "演示" || info["LSRequiresIPhoneOS"] != int64(1) {
		t.Fatalf("%+v", info)
	}
	types := info["CFBundleURLTypes"].([]any)
	if got := texts(types[0].(map[string]any)["CFBundleURLSchemes"]); strings.Join(got, ",") != "demo,demo-auth" {
		t.Fatalf("%v", got)
	}
	if info["NSAppTransportSecurity"].(map[string]any)["NSAllowsArbitraryLoads"] != true {
		t.Fatal("nested boolean lost")
	}
}

func TestXMLPropertyListIsReadTheSameWay(t *testing.T) {
	source := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>application-identifier</key><string>TEAM.org.example.demo</string>
  <key>get-task-allow</key><true/>
  <key>aps-environment</key><string>development</string>
  <key>keychain-access-groups</key><array><string>TEAM.one</string><string>TEAM.two</string></array>
  <key>count</key><integer>3</integer>
  <key>off</key><false/>
  <key>when</key><date>2024-01-01T00:00:00Z</date>
</dict></plist>`
	entries, err := parsePlist([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if entries["get-task-allow"] != true || entries["off"] != false || entries["count"] != int64(3) || entries["application-identifier"] != "TEAM.org.example.demo" {
		t.Fatalf("%+v", entries)
	}
	if got := texts(entries["keychain-access-groups"]); len(got) != 2 || got[1] != "TEAM.two" {
		t.Fatalf("%v", got)
	}
}

func TestMalformedAndHostilePropertyListsAreRefused(t *testing.T) {
	good := demoInfo()
	selfReferring := &plistWriter{}
	selfReferring.add([]byte{0xa1, 0x00})
	wide := &plistWriter{}
	var leaves []int
	for i := 0; i < 14; i++ {
		leaves = append(leaves, wide.text("x"))
	}
	level := wide.list(leaves...)
	for depth := 0; depth < 5; depth++ {
		repeated := make([]int, 14)
		for i := range repeated {
			repeated[i] = level
		}
		level = wide.list(repeated...)
	}
	notADictionary := &plistWriter{}
	numericKey := &plistWriter{}
	trailer := func(change func([]byte)) []byte {
		copied := append([]byte(nil), good...)
		change(copied[len(copied)-plistTrailer:])
		return copied
	}
	cases := map[string][]byte{
		"empty":                        nil,
		"magic only":                   []byte(plistMagic),
		"truncated":                    good[:len(good)-5],
		"array containing itself":      selfReferring.bytes(0),
		"shared subtrees that blow up": wide.bytes(level),
		"top level is a string":        notADictionary.bytes(notADictionary.text("hello")),
		"number as a key":              numericKey.bytes(numericKey.dictionary(numericKey.number(1), numericKey.text("v"))),
		"zero offset size":             trailer(func(t []byte) { t[6] = 0 }),
		"huge reference size":          trailer(func(t []byte) { t[7] = 200 }),
		"object count beyond file":     trailer(func(t []byte) { binary.BigEndian.PutUint64(t[8:], 15000) }),
		"top object out of range":      trailer(func(t []byte) { binary.BigEndian.PutUint64(t[16:], 9999) }),
		"offset table past the end":    trailer(func(t []byte) { binary.BigEndian.PutUint64(t[24:], 1<<40) }),
		"xml without a value":          []byte(`<?xml version="1.0"?><plist version="1.0"></plist>`),
		"xml key without value":        []byte(`<plist><dict><key>a</key></dict></plist>`),
		"xml value without key":        []byte(`<plist><dict><string>a</string></dict></plist>`),
		"xml cut off":                  []byte(`<plist><dict><key>a</key><string>b`),
		"xml nested too deep":          []byte("<plist>" + strings.Repeat("<array>", 40) + strings.Repeat("</array>", 40) + "</plist>"),
		"xml top level array":          []byte(`<plist><array><string>a</string></array></plist>`),
		"xml in another charset":       []byte(`<?xml version="1.0" encoding="UTF-16"?><plist><dict/></plist>`),
		"too large":                    []byte("<plist><dict><key>a</key><string>" + strings.Repeat("x", plistMaxBytes) + "</string></dict></plist>"),
	}
	for name, data := range cases {
		if parsed, err := parsePlist(data); !errors.Is(err, ErrBadPlist) {
			t.Errorf("%s: %v %v", name, parsed, err)
		}
	}
	for cut := len(plistMagic); cut < len(good); cut += 7 {
		damaged := append([]byte(nil), good...)
		damaged[cut] ^= 0xff
		if _, err := parsePlist(damaged); err != nil && !errors.Is(err, ErrBadPlist) {
			t.Fatalf("flipping byte %d: %v", cut, err)
		}
	}
}
