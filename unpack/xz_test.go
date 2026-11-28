package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulikunitz/xz"
)

func xzOf(t *testing.T, data []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer, err := xz.NewWriter(&buffer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestUnpacksXZ(t *testing.T) {
	content := tarOf(t, entry{name: "tool-1.0/tool", body: elfBytes(200)}, entry{name: "tool-1.0/README", body: "hello"})
	manifest, out, err := unpack(t, xzOf(t, content), small())
	if err != nil || manifest.Format != FormatXZ || strings.Join(manifest.Layers, ",") != "xz,tar" || len(manifest.Files) != 2 {
		t.Fatalf("%+v %v", manifest, err)
	}
	if got, err := os.ReadFile(filepath.Join(out, "tool-1.0", "tool")); err != nil || string(got) != elfBytes(200) {
		t.Fatalf("%v", err)
	}
	single, out, err := unpack(t, xzOf(t, []byte("just one file")), small())
	if err != nil || strings.Join(single.Layers, ",") != "xz" || single.TotalBytes != 13 {
		t.Fatalf("%+v %v", single, err)
	}
	if got, err := os.ReadFile(filepath.Join(out, "data")); err != nil || string(got) != "just one file" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestXZIsHeldToTheSameLimits(t *testing.T) {
	bomb := xzOf(t, []byte(strings.Repeat("0", 1<<20)))
	if len(bomb) > 4096 {
		t.Fatalf("the test bomb did not compress: %d bytes", len(bomb))
	}
	cases := map[string]struct {
		data []byte
		want error
	}{
		"xz bomb":                  {bomb, ErrFileTooLarge},
		"tar.xz bomb":              {xzOf(t, tarOf(t, entry{name: "bomb", body: strings.Repeat("0", 1<<20)})), ErrFileTooLarge},
		"traversal inside tar.xz":  {xzOf(t, tarOf(t, entry{name: "../escape", body: "x"})), ErrUnsafePath},
		"xz inside gzip inside xz": {xzOf(t, gz(t, xzOf(t, []byte("deep")))), ErrTooManyWraps},
	}
	for name, tc := range cases {
		_, out, err := unpack(t, tc.data, small())
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
}

func TestXZDictionarySizeIsCheckedBeforeDecoding(t *testing.T) {
	for code, want := range map[byte]uint64{0: 4 << 10, 1: 6 << 10, 18: 2 << 20, 30: 128 << 20, 31: 192 << 20, 39: 3 << 30, 40: 1 << 32} {
		if got := xzDictionarySize(code); got != want {
			t.Errorf("code %d: %d bytes, want %d", code, got, want)
		}
	}
	honest := xzOf(t, []byte("payload"))
	size, err := firstBlockDictionary(honest)
	if err != nil || size == 0 || size > xzMaxDictionary {
		t.Fatalf("a normal stream: %d %v", size, err)
	}
	const propsOffset = xzStreamHeaderSize + 4
	if honest[xzStreamHeaderSize+2] != xzFilterLZMA2 {
		t.Fatalf("the writer's block header is not laid out as this test assumes: % x", honest[:24])
	}
	for _, code := range []byte{31, 36, 40} {
		greedy := bytes.Clone(honest)
		greedy[propsOffset] = code
		_, out, err := unpack(t, greedy, small())
		if !errors.Is(err, ErrDictionaryTooLarge) {
			t.Errorf("dictionary code %d: %v", code, err)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("dictionary code %d: left %v", code, left)
		}
	}
	allowed := bytes.Clone(honest)
	allowed[propsOffset] = 30
	if _, _, err := unpack(t, allowed, small()); errors.Is(err, ErrDictionaryTooLarge) {
		t.Errorf("exactly at the limit was refused for its dictionary: %v", err)
	}
}

func TestDamagedXZFails(t *testing.T) {
	whole := xzOf(t, tarOf(t, entry{name: "a", body: strings.Repeat("x", 600)}))
	corrupted := bytes.Clone(whole)
	corrupted[len(corrupted)/2] ^= 0xff
	cases := map[string][]byte{
		"magic only":       []byte(xzMagic),
		"truncated header": whole[:14],
		"truncated body":   whole[:len(whole)-20],
		"flipped byte":     corrupted,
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
	if failureCode(ErrDictionaryTooLarge) != "too_large" {
		t.Error("a greedy xz stream is not reported as too large")
	}
}

func TestCompressedStreamsAreReadToTheirEnd(t *testing.T) {
	content := tarOf(t, entry{name: "a", body: strings.Repeat("x", 600)})
	padded := append(bytes.Clone(content), bytes.Repeat([]byte{0}, 2<<20)...)
	cases := map[string]struct {
		data []byte
		want error
	}{
		"tar.gz with its checksum cut off":   {gz(t, content)[:len(gz(t, content))-6], nil},
		"tar.xz with its footer cut off":     {xzOf(t, content)[:len(xzOf(t, content))-20], nil},
		"megabytes hidden after a tar in gz": {gz(t, padded), ErrTotalTooBig},
		"megabytes hidden after a tar in xz": {xzOf(t, padded), ErrTotalTooBig},
	}
	for name, tc := range cases {
		_, out, err := unpack(t, tc.data, small())
		if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: %v", name, err)
		}
		if left := filesUnder(t, out); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
	for name, data := range map[string][]byte{"tar.gz": gz(t, content), "tar.xz": xzOf(t, content), "empty xz": xzOf(t, nil)} {
		if _, _, err := unpack(t, data, small()); err != nil {
			t.Errorf("%s: a well-formed stream was refused: %v", name, err)
		}
	}
}
