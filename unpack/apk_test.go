package main

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func chunkOf(kind uint16, headerBytes int, header, body []byte) []byte {
	out := make([]byte, 8, 8+len(header)+len(body))
	binary.LittleEndian.PutUint16(out, kind)
	binary.LittleEndian.PutUint16(out[2:], uint16(headerBytes))
	out = append(append(out, header...), body...)
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)))
	return out
}

func u32(values ...uint32) []byte {
	out := make([]byte, 0, len(values)*4)
	for _, value := range values {
		out = binary.LittleEndian.AppendUint32(out, value)
	}
	return out
}

func manifestBytes(pkg, versionName string, versionCode uint32) []byte {
	strs := []string{"versionCode", "versionName", "package", "manifest", pkg, versionName}
	var data, offsets []byte
	for _, value := range strs {
		offsets = binary.LittleEndian.AppendUint32(offsets, uint32(len(data)))
		units := utf16.Encode([]rune(value))
		data = binary.LittleEndian.AppendUint16(data, uint16(len(units)))
		for _, unit := range units {
			data = binary.LittleEndian.AppendUint16(data, unit)
		}
		data = append(data, 0, 0)
	}
	poolHeader := u32(uint32(len(strs)), 0, 0, uint32(28+len(offsets)), 0)
	pool := chunkOf(axmlStringPoolType, 28, poolHeader, append(offsets, data...))
	resources := chunkOf(axmlResourceMap, 8, nil, u32(versionCodeID, versionNameID))
	attribute := func(namespace, name, raw uint32, kind byte, value uint32) []byte {
		out := u32(namespace, name, raw)
		out = append(out, 8, 0, 0, kind)
		return append(out, u32(value)...)
	}
	element := u32(axmlNoIndex, 3)
	element = append(element, 20, 0, 20, 0, 3, 0, 0, 0, 0, 0, 0, 0)
	element = append(element, attribute(0, 0, axmlNoIndex, axmlTypeDecimal, versionCode)...)
	element = append(element, attribute(0, 1, 5, axmlTypeString, 5)...)
	element = append(element, attribute(axmlNoIndex, 2, 4, axmlTypeString, 4)...)
	start := chunkOf(axmlStartElement, 16, u32(1, axmlNoIndex), element)
	body := append(append(pool, resources...), start...)
	return chunkOf(axmlFileType, 8, nil, body)
}

func prefixedBytes(value []byte) []byte {
	return append(u32(uint32(len(value))), value...)
}

func sequenceOf(parts ...[]byte) []byte {
	var body []byte
	for _, part := range parts {
		body = append(body, prefixedBytes(part)...)
	}
	return prefixedBytes(body)
}

type testKey struct {
	signer      crypto.Signer
	certificate []byte
	algorithm   uint32
}

func newKey(t *testing.T, rsaKey bool) testKey {
	t.Helper()
	var signer crypto.Signer
	var err error
	algorithm := uint32(0x0201)
	if rsaKey {
		signer, err = rsa.GenerateKey(rand.Reader, 2048)
		algorithm = 0x0103
	} else {
		signer, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test signer"}, NotBefore: time.Unix(0, 0), NotAfter: time.Unix(1<<31, 0)}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, signer.Public(), signer)
	if err != nil {
		t.Fatal(err)
	}
	return testKey{signer: signer, certificate: certificate, algorithm: algorithm}
}

func unsignedAPK(t *testing.T, manifest []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, body := range map[string][]byte{androidManifestPath: manifest, "classes.dex": bytes.Repeat([]byte("dex"), 700000)} {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

type signPlan struct {
	blockID     uint32
	algorithm   uint32
	certificate []byte
	outerRange  []uint32
	rawSigner   []byte
}

func embedBlock(t *testing.T, unsigned []byte, blockID uint32, value []byte) []byte {
	t.Helper()
	layout, err := findDirectory(bytes.NewReader(unsigned), int64(len(unsigned)))
	if err != nil {
		t.Fatal(err)
	}
	pair := binary.LittleEndian.AppendUint64(nil, uint64(4+len(value)))
	pair = append(append(pair, u32(blockID)...), value...)
	size := uint64(len(pair) + signingBlockFooter)
	block := binary.LittleEndian.AppendUint64(nil, size)
	block = append(block, pair...)
	block = binary.LittleEndian.AppendUint64(block, size)
	block = append(block, signingBlockMagic...)
	out := append([]byte{}, unsigned[:layout.directory]...)
	out = append(out, block...)
	out = append(out, unsigned[layout.directory:]...)
	binary.LittleEndian.PutUint32(out[int(layout.end)+len(block)+16:], uint32(int(layout.directory)+len(block)))
	return out
}

func signWith(t *testing.T, unsigned []byte, key testKey, how signPlan) []byte {
	t.Helper()
	if how.rawSigner != nil {
		return embedBlock(t, unsigned, how.blockID, sequenceOf(how.rawSigner))
	}
	algorithm := key.algorithm
	if how.algorithm != 0 {
		algorithm = how.algorithm
	}
	certificate := key.certificate
	if how.certificate != nil {
		certificate = how.certificate
	}
	layout, err := findDirectory(bytes.NewReader(unsigned), int64(len(unsigned)))
	if err != nil {
		t.Fatal(err)
	}
	digest, err := sectionDigest(bytes.NewReader(unsigned), layout, crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	signed := append(sequenceOf(append(u32(algorithm), prefixedBytes(digest)...)), sequenceOf(certificate)...)
	if how.blockID == schemeV3BlockID {
		signed = append(signed, u32(24, 0x7fffffff)...)
	}
	signed = append(signed, sequenceOf()...)
	sum := sha256.Sum256(signed)
	signature, err := key.signer.Sign(rand.Reader, sum[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := x509.MarshalPKIXPublicKey(key.signer.Public())
	if err != nil {
		t.Fatal(err)
	}
	signer := prefixedBytes(signed)
	if how.blockID == schemeV3BlockID {
		outer := []uint32{24, 0x7fffffff}
		if how.outerRange != nil {
			outer = how.outerRange
		}
		signer = append(signer, u32(outer...)...)
	}
	signer = append(signer, sequenceOf(append(u32(algorithm), prefixedBytes(signature)...))...)
	signer = append(signer, prefixedBytes(publicKey)...)
	return embedBlock(t, unsigned, how.blockID, sequenceOf(signer))
}

func signAPK(t *testing.T, unsigned []byte, key testKey, blockID uint32) []byte {
	t.Helper()
	return signWith(t, unsigned, key, signPlan{blockID: blockID})
}

func withComment(unsigned, comment []byte) []byte {
	out := append(bytes.Clone(unsigned), comment...)
	binary.LittleEndian.PutUint16(out[len(unsigned)-2:], uint16(len(comment)))
	return out
}

func inspectBytes(t *testing.T, data []byte) APK {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample.apk")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := InspectAPK(path)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestSamePackageSignedByDifferentKeysIsTwoIdentities(t *testing.T) {
	unsigned := unsignedAPK(t, manifestBytes("org.example.app", "1.2", 12))
	first, second := newKey(t, false), newKey(t, true)
	byFirst := inspectBytes(t, signAPK(t, unsigned, first, schemeV2BlockID))
	byFirstAgain := inspectBytes(t, signAPK(t, unsignedAPK(t, manifestBytes("org.example.app", "1.3", 13)), first, schemeV2BlockID))
	bySecond := inspectBytes(t, signAPK(t, unsigned, second, schemeV2BlockID))
	for _, found := range []APK{byFirst, byFirstAgain, bySecond} {
		if !found.Identity.Verified || found.Identity.Identifier != "org.example.app" || len(found.Identity.Signer) != 64 || found.Identity.Unverified != "" {
			t.Fatalf("%+v", found.Identity)
		}
	}
	if byFirst.Identity.Signer != byFirstAgain.Identity.Signer {
		t.Fatal("two versions signed by one key must share a signer")
	}
	if byFirst.Identity.Signer == bySecond.Identity.Signer {
		t.Fatal("the same package signed by another key must not share a signer")
	}
	if byFirst.Identity.Version != "1.2" || byFirst.Identity.Build != "12" || byFirstAgain.Identity.Version != "1.3" {
		t.Fatalf("%+v %+v", byFirst.Identity, byFirstAgain.Identity)
	}
	if !strings.Contains(byFirst.Finding.Summary, "同一把签名密钥") || strings.Contains(byFirst.Finding.Summary, "开发者") || len(byFirst.Finding.Evidence) != 2 {
		t.Fatalf("%+v", byFirst.Finding)
	}
}

func TestV3OnlySignatureVerifies(t *testing.T) {
	found := inspectBytes(t, signAPK(t, unsignedAPK(t, manifestBytes("org.example.app", "1", 1)), newKey(t, false), schemeV3BlockID))
	if !found.Identity.Verified || !strings.Contains(found.Finding.Summary, "v3 签名验证通过") {
		t.Fatalf("%+v", found)
	}
}

func TestAnythingShortOfAVerifiedSignatureIsUnverified(t *testing.T) {
	unsigned := unsignedAPK(t, manifestBytes("org.example.app", "1.2", 12))
	key := newKey(t, false)
	signed := signAPK(t, unsigned, key, schemeV2BlockID)
	changedContent := bytes.Clone(signed)
	changedContent[len(changedContent)/3] ^= 1
	directory := int(binary.LittleEndian.Uint32(signed[len(signed)-zipEndFixedBytes+16:]))
	changedDirectory := bytes.Clone(signed)
	changedDirectory[directory+12] ^= 1
	changedBlock := bytes.Clone(signed)
	changedBlock[directory-200] ^= 1
	otherKey := newKey(t, false)
	replacement := make([]byte, len(key.certificate))
	copy(replacement, otherKey.certificate)
	swapped := bytes.Replace(signed, key.certificate, replacement, 1)
	cases := map[string]struct {
		data []byte
		code string
	}{
		"never signed":              {unsigned, "no_v2_signature"},
		"content changed":           {changedContent, "mismatch"},
		"central directory changed": {changedDirectory, "mismatch"},
		"signing block changed":     {changedBlock, ""},
		"certificate swapped":       {swapped, ""},
	}
	for name, item := range cases {
		found := inspectBytes(t, item.data)
		if found.Identity.Verified || found.Identity.Signer != "" || found.Identity.Unverified == "" {
			t.Fatalf("%s: must not verify: %+v", name, found.Identity)
		}
		if item.code != "" && found.Identity.Unverified != item.code {
			t.Fatalf("%s: %s", name, found.Identity.Unverified)
		}
		if found.Identity.Identifier != "org.example.app" || !strings.Contains(found.Finding.Summary, "不能据此判断") || len(found.Finding.Evidence) != 1 {
			t.Fatalf("%s: %+v", name, found.Finding)
		}
	}
}

func TestManifestReaderRefusesWhatItCannotTrust(t *testing.T) {
	good := manifestBytes("org.example.app", "1.2", 12)
	if got, err := ParseAndroidManifest(good); err != nil || got != (AndroidManifest{Package: "org.example.app", VersionName: "1.2", VersionCode: 12}) {
		t.Fatalf("%+v %v", got, err)
	}
	for name, data := range map[string][]byte{
		"empty":            nil,
		"plain xml":        []byte(`<manifest package="org.example.app"/>`),
		"truncated":        good[:len(good)/2],
		"bad package":      manifestBytes("../../etc/passwd", "1", 1),
		"one segment":      manifestBytes("app", "1", 1),
		"script in name":   manifestBytes("org.<script>.app", "1", 1),
		"huge chunk size":  append(bytes.Clone(good[:12]), append([]byte{0xff, 0xff, 0xff, 0x7f}, good[16:]...)...),
		"too long package": manifestBytes("org."+strings.Repeat("a", 300), "1", 1),
	} {
		if got, err := ParseAndroidManifest(data); !errors.Is(err, ErrBadManifest) {
			t.Fatalf("%s: %+v %v", name, got, err)
		}
	}
	odd, err := ParseAndroidManifest(manifestBytes("org.example.app", "1.2\u0007<b>"+strings.Repeat("x", 200), 12))
	if err != nil || len([]rune(odd.VersionName)) > versionNameRunes || strings.ContainsRune(odd.VersionName, 7) {
		t.Fatalf("a version name is clipped and control characters never pass: %q %v", odd.VersionName, err)
	}
}

func TestVerifierRefusesMalformedBlocksWithoutPanicking(t *testing.T) {
	signed := signAPK(t, unsignedAPK(t, manifestBytes("org.example.app", "1", 1)), newKey(t, false), schemeV2BlockID)
	directory := int(binary.LittleEndian.Uint32(signed[len(signed)-zipEndFixedBytes+16:]))
	for at := directory - 400; at < directory; at += 7 {
		broken := bytes.Clone(signed)
		broken[at] = 0xff
		if signer, err := VerifyAPK(bytes.NewReader(broken), int64(len(broken))); err == nil {
			t.Fatalf("byte %d changed in the signing block and it still verified: %+v", at, signer)
		}
	}
	for _, size := range []int{0, 10, 22, 100} {
		if _, err := VerifyAPK(bytes.NewReader(make([]byte, size)), int64(size)); err == nil {
			t.Fatalf("%d zero bytes verified", size)
		}
	}
}

func TestACertificateTheSignerDoesNotHoldNeverBecomesTheIdentity(t *testing.T) {
	unsigned := unsignedAPK(t, manifestBytes("org.example.app", "1", 1))
	attacker, victim := newKey(t, false), newKey(t, false)
	forged := inspectBytes(t, signWith(t, unsigned, attacker, signPlan{blockID: schemeV2BlockID, certificate: victim.certificate}))
	if forged.Identity.Verified || forged.Identity.Signer != "" || forged.Identity.Unverified != "mismatch" {
		t.Fatalf("signed data naming someone else's certificate must not verify: %+v", forged.Identity)
	}
}

func TestTheManifestIsReadFromTheDirectoryTheSignatureCovers(t *testing.T) {
	decoy := unsignedAPK(t, manifestBytes("com.victim.bank", "9", 9))
	decoyLayout, err := findDirectory(bytes.NewReader(decoy), int64(len(decoy)))
	if err != nil {
		t.Fatal(err)
	}
	comment := append(bytes.Clone(decoy[decoyLayout.directory:]), 0)
	real := withComment(unsignedAPK(t, manifestBytes("org.real.app", "1", 1)), comment)
	found := inspectBytes(t, signAPK(t, real, newKey(t, false), schemeV2BlockID))
	if !found.Identity.Verified || found.Identity.Identifier != "org.real.app" {
		t.Fatalf("a second directory hidden in the archive comment must not supply the package name: %+v", found.Identity)
	}
	appended := append(signAPK(t, unsignedAPK(t, manifestBytes("org.real.app", "1", 1)), newKey(t, false), schemeV2BlockID), decoy...)
	path := filepath.Join(t.TempDir(), "sample.apk")
	if err := os.WriteFile(path, appended, 0o600); err != nil {
		t.Fatal(err)
	}
	if trailing, err := InspectAPK(path); err == nil && trailing.Identity.Verified {
		t.Fatalf("an archive appended after a signed one is not covered by that signature: %+v", trailing.Identity)
	}
}

func TestDuplicateManifestEntriesAreRefused(t *testing.T) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, pkg := range []string{"org.first.app", "org.second.app"} {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: androidManifestPath, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(manifestBytes(pkg, "1", 1)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "sample.apk")
	if err := os.WriteFile(path, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if found, err := InspectAPK(path); !errors.Is(err, ErrBadManifest) {
		t.Fatalf("%+v %v", found, err)
	}
}

func TestOversizedKeysAndOddAlgorithmsAreRefusedCheaply(t *testing.T) {
	unsigned := unsignedAPK(t, manifestBytes("org.example.app", "1", 1))
	huge := append(prefixedBytes(nil), sequenceOf(append(u32(0x0103), prefixedBytes(make([]byte, 4096))...))...)
	huge = append(huge, prefixedBytes(make([]byte, 1<<20))...)
	found := inspectBytes(t, signWith(t, unsigned, testKey{}, signPlan{blockID: schemeV2BlockID, rawSigner: huge}))
	if found.Identity.Verified || found.Identity.Unverified != "unsupported" {
		t.Fatalf("a megabyte of public key must be refused by its size, before any arithmetic: %+v", found.Identity)
	}
	rsaKey := newKey(t, true)
	wrongFamily := inspectBytes(t, signWith(t, unsigned, rsaKey, signPlan{blockID: schemeV2BlockID, algorithm: 0x0201}))
	if wrongFamily.Identity.Verified {
		t.Fatalf("an RSA key cannot sign under an ECDSA algorithm id: %+v", wrongFamily.Identity)
	}
	shifted := inspectBytes(t, signWith(t, unsigned, newKey(t, false), signPlan{blockID: schemeV3BlockID, outerRange: []uint32{1, 0x7fffffff}}))
	if shifted.Identity.Verified || shifted.Identity.Unverified != "mismatch" {
		t.Fatalf("a v3 platform range changed outside the signed data must not verify: %+v", shifted.Identity)
	}
}

func TestInvisibleCharactersNeverReachTheVersion(t *testing.T) {
	for _, hidden := range []string{"\u202e", "\u200b", "\u2028"} {
		got, err := ParseAndroidManifest(manifestBytes("org.example.app", "1.0"+hidden+"gpj.exe", 1))
		if err != nil || got.VersionName != "" {
			t.Fatalf("%q: %q %v", hidden, got.VersionName, err)
		}
	}
	first := manifestBytes("org.example.app", "1", 1)
	if got, err := ParseAndroidManifest(first); err != nil || got.VersionCode != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := ParseAndroidManifest(manifestBytes("org.example.app", "1", 0xffffffff)); err != nil || got.VersionCode != 0 {
		t.Fatalf("a version code that does not fit a signed integer is dropped, not shown as four billion: %+v %v", got, err)
	}
}

func TestAPKModeReportsIdentityAndEnforcesItsUsage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.apk")
	signed := signAPK(t, unsignedAPK(t, manifestBytes("org.example.app", "1.2", 12)), newKey(t, false), schemeV2BlockID)
	if err := os.WriteFile(path, signed, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := run([]string{"-apk", "-in", path}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	var found APK
	if err := json.Unmarshal(stdout.Bytes(), &found); err != nil {
		t.Fatal(err)
	}
	if !found.Identity.Verified || found.Identity.Platform != "android" || found.Identity.Identifier != "org.example.app" || found.Finding.Category != "identity" {
		t.Fatalf("%+v", found)
	}
	for _, args := range [][]string{{"-apk", "-in", path, "-out", t.TempDir()}, {"-apk"}, {"-apk", "-jar", "-in", path}, {"-apk", "-choose", "-in", path}} {
		if err := run(args, &stdout, &stderr); !errors.Is(err, errUsage) {
			t.Fatalf("%v: %v", args, err)
		}
	}
	var line bytes.Buffer
	if err := announceIdentity(&line, &found.Identity); err != nil {
		t.Fatal(err)
	}
	var event struct {
		Type     string   `json:"type"`
		Identity Identity `json:"identity"`
	}
	if err := json.Unmarshal(line.Bytes(), &event); err != nil || event.Type != "identity" || event.Identity != found.Identity || bytes.Count(line.Bytes(), []byte("\n")) != 1 {
		t.Fatalf("the identity goes out as one line of its own kind: %q %v", line.String(), err)
	}
	if err := announceIdentity(&line, nil); err != nil || bytes.Count(line.Bytes(), []byte("\n")) != 1 {
		t.Fatal("no identity, no line")
	}
}

func TestIPAIdentityIsAClaimWithATeamOnlyWhenItLooksLikeOne(t *testing.T) {
	for _, item := range []struct {
		entitlements map[string]any
		team         string
	}{
		{map[string]any{"com.apple.developer.team-identifier": "CK5SXRTBR7"}, "CK5SXRTBR7"},
		{map[string]any{"application-identifier": "CK5SXRTBR7.app.ish.iSH"}, "CK5SXRTBR7"},
		{map[string]any{"com.apple.developer.team-identifier": "not a team", "application-identifier": "short.app"}, ""},
		{map[string]any{"com.apple.developer.team-identifier": 7}, ""},
		{nil, ""},
	} {
		if got := teamIn(item.entitlements); got != item.team {
			t.Fatalf("%v: %q", item.entitlements, got)
		}
	}
	claimed := (&Bundle{Identifier: "app.ish.iSH", Version: "1.3.2", Build: "494", Team: "CK5SXRTBR7"}).identity()
	if claimed == nil || claimed.Verified || claimed.Signer != "" || claimed.Unverified != "not_checked" || claimed.Platform != "ios" || claimed.Team != "CK5SXRTBR7" {
		t.Fatalf("an IPA's identity is never verified here: %+v", claimed)
	}
	for name, bundle := range map[string]*Bundle{
		"desktop app":    {Identifier: "com.example.mac", Desktop: true},
		"odd identifier": {Identifier: "com.example/../x"},
		"empty":          {},
		"missing":        nil,
	} {
		if got := bundle.identity(); got != nil {
			t.Fatalf("%s: %+v", name, got)
		}
	}
}
