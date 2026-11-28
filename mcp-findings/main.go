package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

func run(args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("mcp-findings", flag.ContinueOnError)
	path := flags.String("out", "", "file that receives one JSON finding per line")
	limit := flags.Int("max", 200, "maximum number of findings accepted")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *path == "" || *limit <= 0 {
		return errors.New("usage: mcp-findings -out FILE [-max N]")
	}
	file, err := os.OpenFile(*path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open findings file: %w", err)
	}
	serveErr := NewServer(file, time.Now, *limit).Serve(in, out)
	return errors.Join(serveErr, file.Close())
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mcp-findings:", err)
		os.Exit(1)
	}
}
