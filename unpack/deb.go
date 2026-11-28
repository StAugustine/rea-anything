package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const (
	FormatDEB = "deb"

	debMagic        = "!<arch>\n"
	arHeaderBytes   = 60
	arTrailer       = "`\n"
	debControlDir   = "control"
	debDataDir      = "data"
	debMaxMembers   = 16
	debVersionBytes = 16
)

var ErrBadPackage = errors.New("malformed package")

type arMember struct {
	name string
	size int64
}

func readArHeader(reader io.Reader) (arMember, error) {
	header := make([]byte, arHeaderBytes)
	if _, err := io.ReadFull(reader, header); err != nil {
		return arMember{}, err
	}
	if string(header[58:]) != arTrailer {
		return arMember{}, fmt.Errorf("%w: bad archive member header", ErrBadPackage)
	}
	size, err := strconv.ParseInt(strings.TrimSpace(string(header[48:58])), 10, 64)
	if err != nil || size < 0 {
		return arMember{}, fmt.Errorf("%w: bad archive member size", ErrBadPackage)
	}
	return arMember{name: strings.TrimSuffix(strings.TrimSpace(string(header[:16])), "/"), size: size}, nil
}

func (e *extractor) debMember(member arMember, body io.Reader) error {
	switch {
	case member.name == "debian-binary":
		if member.size > debVersionBytes {
			return fmt.Errorf("%w: oversized format version", ErrBadPackage)
		}
	case strings.HasPrefix(member.name, "control.tar"):
		e.prefix = debControlDir
		return e.stream(buffer(body), 0)
	case strings.HasPrefix(member.name, "data.tar"):
		e.prefix = debDataDir
		return e.stream(buffer(body), 0)
	}
	return nil
}

func (e *extractor) debArchive(file *os.File) error {
	reader := bufio.NewReader(file)
	if _, err := reader.Discard(len(debMagic)); err != nil {
		return fmt.Errorf("%w: truncated", ErrBadPackage)
	}
	sawControl, sawData := false, false
	e.packaged = true
	for members := 0; ; members++ {
		member, err := readArHeader(reader)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return fmt.Errorf("%w: truncated", ErrBadPackage)
			}
			return err
		}
		if members >= debMaxMembers {
			return fmt.Errorf("%w: too many archive members", ErrBadPackage)
		}
		isControl, isData := strings.HasPrefix(member.name, "control.tar"), strings.HasPrefix(member.name, "data.tar")
		if (isControl && sawControl) || (isData && sawData) {
			return fmt.Errorf("%w: %s appears twice", ErrBadPackage, member.name)
		}
		sawControl, sawData = sawControl || isControl, sawData || isData
		body := io.LimitReader(reader, member.size)
		if err := e.debMember(member, body); err != nil {
			return err
		}
		if _, err := io.Copy(io.Discard, body); err != nil {
			return err
		}
		if member.size%2 == 1 {
			if _, err := reader.Discard(1); err != nil && !errors.Is(err, io.EOF) {
				return err
			}
		}
	}
	e.prefix = ""
	if !sawControl || !sawData {
		return fmt.Errorf("%w: a deb needs both control and data archives", ErrBadPackage)
	}
	return nil
}
