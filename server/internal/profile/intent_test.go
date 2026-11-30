package profile

import (
	"reflect"
	"strings"
	"testing"
)

func assembledTheOldWay(t *testing.T, intent Intent) Profile {
	t.Helper()
	if !intent.InsideArchive {
		found, ok := For(intent.Kind)
		if !ok {
			t.Fatalf("no profile for %q", intent.Kind)
		}
		return found
	}
	found, ok := InsideArchive(intent.Kind)
	if !ok {
		t.Fatalf("no inside profile for %q", intent.Kind)
	}
	switch intent.Origin {
	case FromIOS:
		found = found.FromIOSApp()
	case FromMac:
		found = found.FromMacApp()
	}
	if intent.Encrypted {
		found = found.WithEncryptedCode()
	}
	return found
}

func TestEveryIntentRebuildsTheSameProfileAsTheWorkerDid(t *testing.T) {
	for _, intent := range Intents() {
		got, err := intent.Profile()
		if err != nil {
			t.Fatalf("%+v: %v", intent, err)
		}
		if want := assembledTheOldWay(t, intent); !reflect.DeepEqual(got, want) {
			t.Fatalf("%+v:\n got %+v\nwant %+v", intent, got, want)
		}
	}
}

func TestEncryptedIntentKeepsTheDoNotDecompileInstruction(t *testing.T) {
	found, err := Intent{Kind: "macho", InsideArchive: true, Origin: FromIOS, Encrypted: true}.Profile()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(found.Task, "Do not try to decompile it") || !strings.Contains(strings.Join(found.Command(), " "), "Do not try to decompile it") {
		t.Fatalf("%q", found.Task)
	}
}

func TestIntentsThatCannotHappenAreRefused(t *testing.T) {
	cases := map[string]Intent{
		"unknown kind":              {Kind: "gameboy"},
		"unknown kind in archive":   {Kind: "gameboy", InsideArchive: true},
		"archive kind not unpacked": {Kind: "zip", InsideArchive: true},
		"origin outside archive":    {Kind: "macho", Origin: FromMac},
		"encrypted outside archive": {Kind: "macho", Encrypted: true},
		"unknown origin":            {Kind: "macho", InsideArchive: true, Origin: "android_app"},
	}
	for name, intent := range cases {
		if _, err := intent.Profile(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDigestIsStableAndFollowsEveryProfileDetail(t *testing.T) {
	first, err := Digest()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Digest()
	if err != nil || again != first || len(first) != 64 {
		t.Fatalf("%q %q %v", first, again, err)
	}
	elf := profiles["elf"]
	t.Cleanup(func() { profiles["elf"] = elf })
	changed := elf
	changed.Tools = append(append([]string{}, elf.Tools...), "one_more_tool")
	profiles["elf"] = changed
	widened, err := Digest()
	if err != nil {
		t.Fatal(err)
	}
	if widened == first {
		t.Fatal("a wider tool allowlist must change the digest")
	}
}
