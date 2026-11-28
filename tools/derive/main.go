package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

var fixedTime = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

type splitAPK struct {
	File string `json:"file"`
	ID   string `json:"id"`
}

type xapkManifest struct {
	XAPKVersion int        `json:"xapk_version"`
	PackageName string     `json:"package_name"`
	Name        string     `json:"name"`
	VersionCode string     `json:"version_code"`
	VersionName string     `json:"version_name"`
	SplitAPKs   []splitAPK `json:"split_apks"`
}

func store(archive *zip.Writer, name string, content io.Reader) error {
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: fixedTime})
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, content)
	return err
}

func buildXAPK(out io.Writer, apk io.Reader, manifest xapkManifest) error {
	archive := zip.NewWriter(out)
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: "manifest.json", Method: zip.Store, Modified: fixedTime})
	if err != nil {
		return err
	}
	if _, err := entry.Write(encoded); err != nil {
		return err
	}
	if err := store(archive, manifest.SplitAPKs[0].File, apk); err != nil {
		return err
	}
	return archive.Close()
}

func run(args []string) (err error) {
	if len(args) > 0 && args[0] == "planted-asar" {
		return runPlanted(args[1:], os.Stdout)
	}
	if len(args) == 0 || args[0] != "xapk" {
		return errors.New("usage: derive xapk -apk FILE -out FILE -package NAME -name NAME -version-code N -version-name V | derive planted-asar -out FILE")
	}
	flags := flag.NewFlagSet("xapk", flag.ContinueOnError)
	apkPath := flags.String("apk", "", "base APK to wrap")
	outPath := flags.String("out", "", "XAPK file to write")
	manifest := xapkManifest{XAPKVersion: 2, SplitAPKs: []splitAPK{{File: "base.apk", ID: "base"}}}
	flags.StringVar(&manifest.PackageName, "package", "", "application id")
	flags.StringVar(&manifest.Name, "name", "", "display name")
	flags.StringVar(&manifest.VersionCode, "version-code", "", "version code")
	flags.StringVar(&manifest.VersionName, "version-name", "", "version name")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *apkPath == "" || *outPath == "" || manifest.PackageName == "" || manifest.Name == "" || manifest.VersionCode == "" || manifest.VersionName == "" {
		return errors.New("every option is required")
	}
	apk, err := os.Open(*apkPath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, apk.Close()) }()
	out, err := os.OpenFile(*outPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if err := buildXAPK(out, apk, manifest); err != nil {
		return errors.Join(err, out.Close())
	}
	return out.Close()
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "derive:", err)
		os.Exit(1)
	}
}
