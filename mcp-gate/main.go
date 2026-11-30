package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
)

const maxLineBytes = 64 << 20

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) writeLine(line []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := l.w.Write(append(line, '\n')); err != nil {
		return err
	}
	return nil
}

func newScanner(r io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64<<10), maxLineBytes)
	return scanner
}

func pumpClient(gate *Gate, client io.Reader, server io.WriteCloser, out *lockedWriter) error {
	scanner := newScanner(client)
	for scanner.Scan() {
		forward, reply := gate.FromClient(scanner.Bytes())
		if reply != nil {
			if err := out.writeLine(reply); err != nil {
				return errors.Join(err, server.Close())
			}
		}
		if forward != nil {
			if _, err := server.Write(append(forward, '\n')); err != nil {
				return errors.Join(err, server.Close())
			}
		}
	}
	return errors.Join(scanner.Err(), server.Close())
}

func pumpServer(gate *Gate, server io.Reader, out *lockedWriter) error {
	scanner := newScanner(server)
	for scanner.Scan() {
		line, err := gate.FromServer(scanner.Bytes())
		if err != nil {
			return err
		}
		if line == nil {
			continue
		}
		if err := out.writeLine(line); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("mcp-gate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	allow := flags.String("allow", "", "comma-separated tool names the client may list and call")
	pathRoot := flags.String("path-root", "", "comma-separated directories; every path argument of a tool call must stay inside one of them")
	require := flags.String("require", "", "comma-separated tool.argument=value rules; a call to that tool is refused unless the argument has exactly that value")
	maxLimit := flags.Int("max-limit", 0, "largest value any argument named limit may have; 0 leaves page sizes alone")
	stopAfterTimeout := flags.String("stop-after-timeout", "", "comma-separated tools refused once any call reports provider_timeout")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		return errors.New("usage: mcp-gate -allow a,b [-path-root DIR] [-require tool.argument=value] [-max-limit N] [-stop-after-timeout a,b] -- server-command [args...]")
	}
	var names []string
	if *allow != "" {
		names = strings.Split(*allow, ",")
	}
	gate, err := NewGate(names)
	if err != nil {
		return err
	}
	if *pathRoot != "" {
		if err := gate.ConfinePaths(strings.Split(*pathRoot, ",")...); err != nil {
			return err
		}
	}
	if *require != "" {
		if err := gate.RequireArguments(strings.Split(*require, ",")...); err != nil {
			return err
		}
	}
	if *stopAfterTimeout != "" {
		if err := gate.StopAfterTimeout(strings.Split(*stopAfterTimeout, ",")...); err != nil {
			return err
		}
	}
	if *maxLimit != 0 {
		if err := gate.CapLimits(*maxLimit); err != nil {
			return err
		}
	}
	child := exec.Command(flags.Arg(0), flags.Args()[1:]...)
	child.Stderr = stderr
	childIn, err := child.StdinPipe()
	if err != nil {
		return err
	}
	childOut, err := child.StdoutPipe()
	if err != nil {
		return err
	}
	if err := child.Start(); err != nil {
		return fmt.Errorf("start server: %w", err)
	}
	out := &lockedWriter{w: stdout}
	clientDone := make(chan error, 1)
	go func() { clientDone <- pumpClient(gate, stdin, childIn, out) }()
	serverErr := pumpServer(gate, childOut, out)
	if serverErr != nil {
		return errors.Join(serverErr, child.Process.Kill(), child.Wait())
	}
	waitErr := child.Wait()
	select {
	case clientErr := <-clientDone:
		return errors.Join(waitErr, clientErr)
	default:
		return waitErr
	}
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "mcp-gate:", err)
		os.Exit(1)
	}
}
