package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

type toolEvent struct {
	Type   string   `json:"type"`
	CallID string   `json:"callId"`
	Tool   string   `json:"tool,omitempty"`
	Input  *Finding `json:"input,omitempty"`
	Status string   `json:"status,omitempty"`
}

const (
	findingTool    = "mcp__findings__emit_finding"
	architectureID = "prepare-architecture"
	selectionID    = "prepare-selection"
	packageID      = "prepare-package"
	appID          = "prepare-app"
	jarID          = "prepare-jar"
	identityID     = "prepare-identity"
	identityType   = "identity"
)

type identityEvent struct {
	Type     string    `json:"type"`
	Identity *Identity `json:"identity"`
}

func announceIdentity(stdout io.Writer, identity *Identity) error {
	if identity == nil {
		return nil
	}
	return json.NewEncoder(stdout).Encode(identityEvent{Type: identityType, Identity: identity})
}

func apkAndContinue(in string, command []string, stdout, stderr io.Writer) error {
	found, err := InspectAPK(in)
	if len(command) == 0 {
		if err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(found)
	}
	if err != nil {
		if _, writeErr := fmt.Fprintln(stderr, "unpack: no identity read from the APK:", err); writeErr != nil {
			return writeErr
		}
		return handOver(command)
	}
	if err := announce(stdout, identityID, &found.Finding); err != nil {
		return err
	}
	if err := announceIdentity(stdout, &found.Identity); err != nil {
		return err
	}
	return handOver(command)
}

var (
	ErrUnexpectedKind = errors.New("the main program is not the kind that was expected")
	errUsage          = errors.New("usage: unpack -in ARCHIVE -out DIRECTORY [-choose [-prepare DIRECTORY [-expect KIND]]] [limits] [-- COMMAND ...] | unpack -thin|-app|-jar -in FILE -out DIRECTORY [-- COMMAND ...] | unpack -apk -in FILE [-- COMMAND ...]")
)

func announce(stdout io.Writer, callID string, finding *Finding) error {
	if finding == nil {
		return nil
	}
	encoder := json.NewEncoder(stdout)
	if err := encoder.Encode(toolEvent{Type: "tool_call", CallID: callID, Tool: findingTool, Input: finding}); err != nil {
		return err
	}
	return encoder.Encode(toolEvent{Type: "tool_result", CallID: callID, Status: "completed"})
}

func handOver(command []string) error {
	program, err := exec.LookPath(command[0])
	if err != nil {
		return err
	}
	return syscall.Exec(program, command, os.Environ())
}

func announceAll(stdout io.Writer, id string, findings []Finding) error {
	for i := range findings {
		if err := announce(stdout, fmt.Sprintf("%s-%d", id, i+1), &findings[i]); err != nil {
			return err
		}
	}
	return nil
}

func announceApp(stdout io.Writer, app *App) error {
	if app == nil {
		return nil
	}
	return announceAll(stdout, appID, app.Findings)
}

func announceJar(stdout io.Writer, jar *Jar) error {
	if jar == nil {
		return nil
	}
	return announceAll(stdout, jarID, jar.Findings)
}

func jarAndContinue(in, out string, limits Limits, command []string, stdout io.Writer) error {
	jar, err := PrepareJar(in, out, limits)
	if err != nil {
		return err
	}
	if len(command) == 0 {
		return json.NewEncoder(stdout).Encode(jar)
	}
	if err := announceJar(stdout, jar); err != nil {
		return err
	}
	return handOver(command)
}

func appAndContinue(in, out string, limits Limits, command []string, stdout io.Writer) error {
	app, err := ExtractApp(in, out, limits)
	if err != nil {
		return err
	}
	if len(command) == 0 {
		return json.NewEncoder(stdout).Encode(app)
	}
	if err := announceApp(stdout, app); err != nil {
		return err
	}
	return handOver(command)
}

func thinAndContinue(in, out string, limits Limits, command []string, stdout io.Writer) error {
	result, err := Thin(in, out, limits)
	if err != nil {
		return err
	}
	if len(command) == 0 {
		return json.NewEncoder(stdout).Encode(result)
	}
	if err := announce(stdout, architectureID, result.Finding); err != nil {
		return err
	}
	return handOver(command)
}

type summary struct {
	Format       string   `json:"format"`
	Layers       []string `json:"layers"`
	FileCount    int      `json:"file_count"`
	Directories  int      `json:"directories"`
	SkippedLinks int      `json:"skipped_links"`
	TotalBytes   int64    `json:"total_bytes"`
	Package      *Package `json:"package,omitempty"`
	Choice       Choice   `json:"choice"`
	Prepared     *Thinned `json:"prepared,omitempty"`
	App          *App     `json:"app,omitempty"`
	Jar          *Jar     `json:"jar,omitempty"`
}

func summarize(manifest Manifest, choice Choice) summary {
	return summary{
		Format: manifest.Format, Layers: manifest.Layers, FileCount: len(manifest.Files), Directories: manifest.Directories,
		SkippedLinks: len(manifest.SkippedLinks), TotalBytes: manifest.TotalBytes, Package: manifest.Package, Choice: choice,
	}
}

func place(unpacked string, choice Choice, prepared string, limits Limits) (Thinned, error) {
	source := filepath.Join(unpacked, filepath.FromSlash(choice.Primary.Path))
	if choice.Primary.Kind == KindMachO {
		return Thin(source, prepared, limits)
	}
	if err := prepareOutput(prepared); err != nil {
		return Thinned{}, err
	}
	file, err := os.Open(source)
	if err != nil {
		return Thinned{}, err
	}
	target := filepath.Join(prepared, preparedName+preparedSuffix[choice.Primary.Kind])
	copyErr := copyRange(file, target, 0, choice.Primary.Size, limits.MaxFileBytes)
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return Thinned{}, errors.Join(err, os.RemoveAll(prepared))
	}
	return Thinned{Path: target, Slices: []Slice{}, Chosen: Slice{Architecture: "single", Size: choice.Primary.Size}}, nil
}

var preparedSuffix = map[string]string{KindAPK: ".apk"}

type request struct {
	in, out, prepare, expect string
	choose                   bool
	limits                   Limits
	command                  []string
}

func unpackAndContinue(r request, stdout io.Writer) error {
	manifest, err := Extract(r.in, r.out, r.limits)
	if err != nil {
		return err
	}
	if !r.choose {
		return json.NewEncoder(stdout).Encode(manifest)
	}
	choice, err := ChoosePreferring(r.out, manifest.Files, preferredProgram(manifest))
	if err != nil {
		return errors.Join(err, os.RemoveAll(r.out))
	}
	result := summarize(manifest, choice)
	if r.expect != "" && choice.Primary.Kind != r.expect {
		return errors.Join(fmt.Errorf("%w: found %s, expected %s", ErrUnexpectedKind, choice.Primary.Kind, r.expect), os.RemoveAll(r.out))
	}
	switch {
	case r.prepare != "" && choice.Primary.Kind == KindASAR:
		app, err := ExtractApp(filepath.Join(r.out, filepath.FromSlash(choice.Primary.Path)), r.prepare, r.limits)
		if err != nil {
			return errors.Join(err, os.RemoveAll(r.out))
		}
		result.App = app
	case r.prepare != "" && choice.Primary.Kind == KindJAR:
		jar, err := PrepareJar(filepath.Join(r.out, filepath.FromSlash(choice.Primary.Path)), r.prepare, r.limits)
		if err != nil {
			return errors.Join(err, os.RemoveAll(r.out))
		}
		result.Jar = jar
	case r.prepare != "":
		prepared, err := place(r.out, choice, r.prepare, r.limits)
		if err != nil {
			return errors.Join(err, os.RemoveAll(r.out))
		}
		result.Prepared = &prepared
	}
	if len(r.command) == 0 {
		return json.NewEncoder(stdout).Encode(result)
	}
	if manifest.Package != nil {
		for i := range manifest.Package.Findings {
			if err := announce(stdout, fmt.Sprintf("%s-%d", packageID, i+1), &manifest.Package.Findings[i]); err != nil {
				return err
			}
		}
	}
	if manifest.Package != nil {
		if err := announceIdentity(stdout, manifest.Package.Bundle.identity()); err != nil {
			return err
		}
	}
	if err := announce(stdout, selectionID, &choice.Finding); err != nil {
		return err
	}
	if result.Prepared != nil {
		if err := announce(stdout, architectureID, result.Prepared.Finding); err != nil {
			return err
		}
	}
	if err := announceApp(stdout, result.App); err != nil {
		return err
	}
	if err := announceJar(stdout, result.Jar); err != nil {
		return err
	}
	return handOver(r.command)
}

type failure struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func damaged(err, kind error) error {
	if failureCode(err) != "failed" {
		return err
	}
	return errors.Join(kind, err)
}

func failureCode(err error) string {
	switch {
	case errors.Is(err, ErrSourceCode):
		return "source_code"
	case errors.Is(err, ErrNoProgram):
		return "no_program"
	case errors.Is(err, ErrUnexpectedKind):
		return "unexpected_kind"
	case errors.Is(err, ErrFileTooLarge), errors.Is(err, ErrTotalTooBig), errors.Is(err, ErrTooManyFiles), errors.Is(err, ErrDictionaryTooLarge):
		return "too_large"
	case errors.Is(err, ErrUnsupported), errors.Is(err, ErrNotMachO), errors.Is(err, ErrImageCompression):
		return "unsupported"
	case errors.Is(err, ErrUnsafePath), errors.Is(err, ErrUnsafeLink), errors.Is(err, ErrUnsafeType), errors.Is(err, ErrThroughLink),
		errors.Is(err, ErrDuplicate), errors.Is(err, ErrTooDeep), errors.Is(err, ErrTooManyWraps), errors.Is(err, ErrBadUniversal), errors.Is(err, ErrBadPackage), errors.Is(err, ErrBadASAR), errors.Is(err, ErrBadJar), errors.Is(err, ErrBadBundle), errors.Is(err, ErrBadDiskImage), errors.Is(err, ErrBadVolume), errors.Is(err, ErrBadCompound), errors.Is(err, ErrBadMSI), errors.Is(err, ErrBadCabinet), errors.Is(err, ErrBadSevenZip), errors.Is(err, ErrBadNSIS), errors.Is(err, ErrBadInno):
		return "unsafe"
	}
	return "failed"
}

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("unpack", flag.ContinueOnError)
	flags.SetOutput(stderr)
	r := request{limits: DefaultLimits()}
	flags.StringVar(&r.in, "in", "", "archive to unpack")
	flags.StringVar(&r.out, "out", "", "directory to unpack into; must be empty or absent")
	flags.Int64Var(&r.limits.MaxTotalBytes, "max-total-bytes", r.limits.MaxTotalBytes, "largest total size of unpacked files")
	flags.Int64Var(&r.limits.MaxFileBytes, "max-file-bytes", r.limits.MaxFileBytes, "largest single unpacked file")
	flags.IntVar(&r.limits.MaxFiles, "max-files", r.limits.MaxFiles, "most entries in the archive")
	flags.IntVar(&r.limits.MaxPathDepth, "max-path-depth", r.limits.MaxPathDepth, "deepest directory nesting of an entry")
	flags.IntVar(&r.limits.MaxLayers, "max-layers", r.limits.MaxLayers, "most nested compression layers")
	flags.BoolVar(&r.choose, "choose", false, "also pick the main program among the unpacked files; fail when there is none")
	flags.StringVar(&r.prepare, "prepare", "", "with -choose: copy the main program to this directory as 'sample', thinning a universal Mach-O")
	flags.StringVar(&r.expect, "expect", "", "with -choose: fail unless the main program is of this kind")
	thin := flags.Bool("thin", false, "treat the input as a Mach-O file and write one architecture of it to DIRECTORY/sample")
	app := flags.Bool("app", false, "treat the input as an asar archive and write the application's own code, without node_modules, to DIRECTORY/app")
	jar := flags.Bool("jar", false, "treat the input as a Java archive, report what its manifest and class list say, and copy it to DIRECTORY/sample.apk, the name the class tools require")
	apk := flags.Bool("apk", false, "treat the input as an Android APK, report its package name and whether its v2 or v3 signature verifies, and leave the file where it is")
	if err := flags.Parse(args); err != nil {
		return err
	}
	r.command = flags.Args()
	single := *thin || *app || *jar || *apk
	modes := 0
	for _, chosen := range []bool{*thin, *app, *jar, *apk} {
		if chosen {
			modes++
		}
	}
	needsChoice := r.prepare != "" || r.expect != "" || (len(r.command) > 0 && !single)
	if r.in == "" || (r.out == "") != *apk || (needsChoice && !r.choose) || (single && r.choose) || modes > 1 {
		return errUsage
	}
	if *apk {
		return apkAndContinue(r.in, r.command, stdout, stderr)
	}
	if *thin {
		return thinAndContinue(r.in, r.out, r.limits, r.command, stdout)
	}
	if *app {
		return appAndContinue(r.in, r.out, r.limits, r.command, stdout)
	}
	if *jar {
		return jarAndContinue(r.in, r.out, r.limits, r.command, stdout)
	}
	return unpackAndContinue(r, stdout)
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if encodeErr := json.NewEncoder(os.Stdout).Encode(failure{Error: err.Error(), Code: failureCode(err)}); encodeErr != nil {
			fmt.Fprintln(os.Stderr, "unpack:", encodeErr)
		}
		fmt.Fprintln(os.Stderr, "unpack:", err)
		os.Exit(1)
	}
}
