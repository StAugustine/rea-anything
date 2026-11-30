package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type planted struct {
	Kind  string
	Value string
	Kept  bool
}

func plantedValues() []planted {
	return []planted{
		{"aws access key id", "AKIA" + "REAPLANTED" + "00KEY1", false},
		{"github token", "ghp_" + strings.Repeat("Rea0", 9), false},
		{"password", "plant" + "ed-Passw0rd!", false},
		{"private address", "10.20" + ".30.40", true},
		{"internal host name", "db.prod" + ".internal", true},
		{"mainland phone number", "138" + "0013" + "8000", false},
		{"e-mail address", "ops-oncall" + "@" + "planted-example.org", false},
	}
}

func removedValues() []planted {
	var out []planted
	for _, item := range plantedValues() {
		if !item.Kept {
			out = append(out, item)
		}
	}
	return out
}

func valueOf(kind string) string {
	for _, item := range plantedValues() {
		if item.Kind == kind {
			return item.Value
		}
	}
	return ""
}

func plantedSources() map[string]string {
	return map[string]string{
		"package.json": `{"name":"planted-notes","version":"1.4.2","main":"main.js","description":"A sample desktop notes app built to test redaction"}`,
		"main.js": strings.Join([]string{
			`const { app, BrowserWindow, ipcMain, shell } = require("electron");`,
			`const path = require("path");`,
			`const { syncNotes, reportCrash } = require("./src/sync");`,
			`function createWindow() {`,
			`  const win = new BrowserWindow({ width: 900, height: 640, webPreferences: { preload: path.join(__dirname, "preload.js"), contextIsolation: true, nodeIntegration: false, sandbox: true } });`,
			`  win.loadFile("index.html");`,
			`  win.webContents.setWindowOpenHandler(({ url }) => { shell.openExternal(url); return { action: "deny" }; });`,
			`}`,
			`app.whenReady().then(() => { createWindow(); app.setLoginItemSettings({ openAtLogin: true }); });`,
			`ipcMain.handle("notes:sync", (_event, notes) => syncNotes(notes));`,
			`ipcMain.handle("crash:report", (_event, detail) => reportCrash(detail));`,
			``,
		}, "\n"),
		"preload.js": strings.Join([]string{
			`const { contextBridge, ipcRenderer } = require("electron");`,
			`contextBridge.exposeInMainWorld("notes", {`,
			`  sync: (notes) => ipcRenderer.invoke("notes:sync", notes),`,
			`  reportCrash: (detail) => ipcRenderer.invoke("crash:report", detail),`,
			`});`,
			``,
		}, "\n"),
		"src/config.js": strings.Join([]string{
			`module.exports = {`,
			`  syncEndpoint: "http://` + valueOf("private address") + `:8443/internal/v1/sync",`,
			`  database: "postgres://notes@` + valueOf("internal host name") + `:5432/notes",`,
			`  awsAccessKeyId: "` + valueOf("aws access key id") + `",`,
			`  githubToken: "` + valueOf("github token") + `",`,
			`  password: "` + valueOf("password") + `",`,
			`  supportPhone: "` + valueOf("mainland phone number") + `",`,
			`  supportEmail: "` + valueOf("e-mail address") + `",`,
			`  publicSite: "https://notes.planted-example.org",`,
			`};`,
			``,
		}, "\n"),
		"src/sync.js": strings.Join([]string{
			`const config = require("./config");`,
			`async function syncNotes(notes) {`,
			`  const response = await fetch(config.syncEndpoint, { method: "POST", headers: { "Content-Type": "application/json", Authorization: "token " + config.githubToken, "X-Access-Key": config.awsAccessKeyId }, body: JSON.stringify({ notes }) });`,
			`  return response.ok;`,
			`}`,
			`async function reportCrash(detail) {`,
			`  await fetch(config.publicSite + "/api/crash", { method: "POST", body: JSON.stringify({ detail, contact: config.supportEmail, phone: config.supportPhone }) });`,
			`}`,
			`module.exports = { syncNotes, reportCrash };`,
			``,
		}, "\n"),
		"index.html":  `<!doctype html><html><head><meta charset="utf-8"><title>Planted Notes</title></head><body><textarea id="note"></textarea><script src="renderer.js"></script></body></html>`,
		"renderer.js": `document.getElementById("note").addEventListener("change", (event) => window.notes.sync([event.target.value]));` + "\n",
	}
}

type asarEntry struct {
	Files  map[string]*asarEntry `json:"files,omitempty"`
	Size   *int                  `json:"size,omitempty"`
	Offset *string               `json:"offset,omitempty"`
}

func buildPlantedASAR(out io.Writer) error {
	sources := plantedSources()
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	root := &asarEntry{Files: map[string]*asarEntry{}}
	var data []byte
	for _, name := range names {
		at := root
		parts := strings.Split(name, "/")
		for _, part := range parts[:len(parts)-1] {
			if at.Files[part] == nil {
				at.Files[part] = &asarEntry{Files: map[string]*asarEntry{}}
			}
			at = at.Files[part]
		}
		size, offset := len(sources[name]), fmt.Sprint(len(data))
		at.Files[parts[len(parts)-1]] = &asarEntry{Size: &size, Offset: &offset}
		data = append(data, sources[name]...)
	}
	header, err := json.Marshal(root)
	if err != nil {
		return err
	}
	padded := (len(header) + 3) / 4 * 4
	prefix := make([]byte, 16+padded)
	binary.LittleEndian.PutUint32(prefix, 4)
	binary.LittleEndian.PutUint32(prefix[4:], uint32(8+padded))
	binary.LittleEndian.PutUint32(prefix[8:], uint32(4+padded))
	binary.LittleEndian.PutUint32(prefix[12:], uint32(len(header)))
	copy(prefix[16:], header)
	if _, err := out.Write(prefix); err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

func runPlanted(args []string, stdout io.Writer) (err error) {
	flags := flag.NewFlagSet("planted-asar", flag.ContinueOnError)
	outPath := flags.String("out", "", "asar file to write")
	values := flags.Bool("values", false, "print the planted values that redaction must remove, one per line, instead of writing the archive; network addresses are planted too but stay in results")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *values {
		for _, item := range removedValues() {
			if _, err := fmt.Fprintln(stdout, item.Value); err != nil {
				return err
			}
		}
		return nil
	}
	if *outPath == "" {
		return errors.New("usage: derive planted-asar -out FILE | derive planted-asar -values")
	}
	out, err := os.Create(*outPath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	return buildPlantedASAR(out)
}
