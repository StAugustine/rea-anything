package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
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
	findingTool   = "mcp__findings__emit_finding"
	preparationID = "prepare-architecture"
)

func announce(stdout io.Writer, finding *Finding) error {
	encoder := json.NewEncoder(stdout)
	if err := encoder.Encode(toolEvent{Type: "tool_call", CallID: preparationID, Tool: findingTool, Input: finding}); err != nil {
		return err
	}
	return encoder.Encode(toolEvent{Type: "tool_result", CallID: preparationID, Status: "completed"})
}

func thinAndContinue(in, out string, limits Limits, command []string, stdout io.Writer) error {
	result, err := Thin(in, out, limits)
	if err != nil {
		return err
	}
	if len(command) == 0 {
		return json.NewEncoder(stdout).Encode(result)
	}
	if result.Finding != nil {
		if err := announce(stdout, result.Finding); err != nil {
			return err
		}
	}
	program, err := exec.LookPath(command[0])
	if err != nil {
		return err
	}
	return syscall.Exec(program, command, os.Environ())
}

type chosen struct {
	Manifest
	Choice Choice `json:"choice"`
}

type failure struct {
	Error string `json:"error"`
}

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("unpack", flag.ContinueOnError)
	flags.SetOutput(stderr)
	limits := DefaultLimits()
	in := flags.String("in", "", "archive to unpack")
	out := flags.String("out", "", "directory to unpack into; must be empty or absent")
	flags.Int64Var(&limits.MaxTotalBytes, "max-total-bytes", limits.MaxTotalBytes, "largest total size of unpacked files")
	flags.Int64Var(&limits.MaxFileBytes, "max-file-bytes", limits.MaxFileBytes, "largest single unpacked file")
	flags.IntVar(&limits.MaxFiles, "max-files", limits.MaxFiles, "most entries in the archive")
	flags.IntVar(&limits.MaxPathDepth, "max-path-depth", limits.MaxPathDepth, "deepest directory nesting of an entry")
	flags.IntVar(&limits.MaxLayers, "max-layers", limits.MaxLayers, "most nested compression layers")
	choose := flags.Bool("choose", false, "also pick the main program among the unpacked files; fail when there is none")
	thin := flags.Bool("thin", false, "treat the input as a Mach-O file and write one architecture of it to DIRECTORY/sample")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *in == "" || *out == "" || (flags.NArg() != 0 && !*thin) {
		return errors.New("usage: unpack -in ARCHIVE -out DIRECTORY [limits] | unpack -thin -in MACHO -out DIRECTORY [-- COMMAND ...]")
	}
	if *thin {
		return thinAndContinue(*in, *out, limits, flags.Args(), stdout)
	}
	manifest, err := Extract(*in, *out, limits)
	if err != nil {
		return err
	}
	if !*choose {
		return json.NewEncoder(stdout).Encode(manifest)
	}
	choice, err := Choose(*out, manifest.Files)
	if err != nil {
		return errors.Join(err, os.RemoveAll(*out))
	}
	return json.NewEncoder(stdout).Encode(chosen{Manifest: manifest, Choice: choice})
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if encodeErr := json.NewEncoder(os.Stdout).Encode(failure{Error: err.Error()}); encodeErr != nil {
			fmt.Fprintln(os.Stderr, "unpack:", encodeErr)
		}
		fmt.Fprintln(os.Stderr, "unpack:", err)
		os.Exit(1)
	}
}
