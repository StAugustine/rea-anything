package main

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestRealAPKSignaturesAndManifestsRead(t *testing.T) {
	wanted := map[string]AndroidManifest{
		"apk/org.woheller69.level_35.apk": {Package: "org.woheller69.level", VersionName: "3.5", VersionCode: 35},
		"apk/Cicada-1.10.1-Android.apk":   {Package: "com.wquguru.cicada"},
	}
	for name, manifest := range wanted {
		path := filepath.Join("..", "samples", name)
		file, err := os.Open(path)
		if err != nil {
			t.Skipf("sample %s is not downloaded", name)
		}
		info, err := file.Stat()
		if err != nil {
			t.Fatal(err)
		}
		signer, err := VerifyAPK(file, info.Size())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(signer.Certificate) != 64 || signer.Scheme != "v2" {
			t.Fatalf("%s: %+v", name, signer)
		}
		archive, err := zip.NewReader(file, info.Size())
		if err != nil {
			t.Fatal(err)
		}
		entry, err := archive.Open("AndroidManifest.xml")
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(entry)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ParseAndroidManifest(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got.Package != manifest.Package || (manifest.VersionCode != 0 && got != manifest) || got.VersionName == "" || got.VersionCode <= 0 {
			t.Fatalf("%s: %+v", name, got)
		}
		t.Logf("%s: %+v signed by %s", name, got, signer.Certificate[:16])
		if err := errorsJoinClose(entry, file); err != nil {
			t.Fatal(err)
		}
	}
}

func errorsJoinClose(closers ...io.Closer) error {
	for _, closer := range closers {
		if err := closer.Close(); err != nil {
			return err
		}
	}
	return nil
}
