package filekind

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
)

const (
	zipEndSignature         = 0x06054b50
	zipEnd64LocSignature    = 0x07064b50
	zipEnd64Signature       = 0x06064b50
	zipHeaderSignature      = 0x02014b50
	zipEndLen               = 22
	zipEnd64LocLen          = 20
	zipEnd64Len             = 56
	zipHeaderLen            = 46
	zipEndSearchShort       = 1024
	zipEndSearchLong        = 65 * 1024
	zipDirectoryReadBufSize = 64 * 1024
)

var errZipFormat = errors.New("not a readable zip archive")

type zipDirectory struct {
	records uint64
	size    uint64
	offset  uint64
}

func walkZipDirectory(file io.ReaderAt, size int64, limit int, visit func(name string)) error {
	directory, endOffset, err := locateZipDirectory(file, size)
	if err != nil {
		return err
	}
	start, err := zipDirectoryStart(file, size, directory, endOffset)
	if err != nil {
		return err
	}
	reader := bufio.NewReaderSize(io.NewSectionReader(file, start, size-start), zipDirectoryReadBufSize)
	header := make([]byte, zipHeaderLen)
	name := make([]byte, 0xffff)
	count := 0
	for {
		found, err := readZipHeader(reader, header)
		if err != nil {
			return err
		}
		if !found {
			break
		}
		count++
		if count > limit {
			return errZipFormat
		}
		nameLen := int(binary.LittleEndian.Uint16(header[28:]))
		skip := int64(binary.LittleEndian.Uint16(header[30:])) + int64(binary.LittleEndian.Uint16(header[32:]))
		if _, err := io.ReadFull(reader, name[:nameLen]); err != nil {
			return errZipFormat
		}
		if _, err := reader.Discard(int(skip)); err != nil {
			return errZipFormat
		}
		visit(string(name[:nameLen]))
	}
	if uint16(count) != uint16(directory.records) {
		return errZipFormat
	}
	return nil
}

func readZipHeader(reader *bufio.Reader, header []byte) (bool, error) {
	if _, err := io.ReadFull(reader, header); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return false, nil
		}
		return false, err
	}
	return binary.LittleEndian.Uint32(header) == zipHeaderSignature, nil
}

func locateZipDirectory(file io.ReaderAt, size int64) (zipDirectory, int64, error) {
	block, endOffset, err := findZipEnd(file, size)
	if err != nil {
		return zipDirectory{}, 0, err
	}
	directory := zipDirectory{
		records: uint64(binary.LittleEndian.Uint16(block[10:])),
		size:    uint64(binary.LittleEndian.Uint32(block[12:])),
		offset:  uint64(binary.LittleEndian.Uint32(block[16:])),
	}
	if directory.records == 0xffff || directory.size == 0xffffffff || directory.offset == 0xffffffff {
		return readZip64End(file, directory, endOffset)
	}
	return directory, endOffset, nil
}

func findZipEnd(file io.ReaderAt, size int64) ([]byte, int64, error) {
	for _, span := range []int64{zipEndSearchShort, zipEndSearchLong} {
		span = min(span, size)
		block := make([]byte, span)
		if _, err := file.ReadAt(block, size-span); err != nil && !errors.Is(err, io.EOF) {
			return nil, 0, err
		}
		if at := zipEndInBlock(block); at >= 0 {
			return block[at:], size - span + int64(at), nil
		}
		if span == size {
			break
		}
	}
	return nil, 0, errZipFormat
}

func zipEndInBlock(block []byte) int {
	for at := len(block) - zipEndLen; at >= 0; at-- {
		if binary.LittleEndian.Uint32(block[at:]) != zipEndSignature {
			continue
		}
		comment := int(binary.LittleEndian.Uint16(block[at+zipEndLen-2:]))
		if comment+zipEndLen+at > len(block) {
			return -1
		}
		return at
	}
	return -1
}

func readZip64End(file io.ReaderAt, directory zipDirectory, endOffset int64) (zipDirectory, int64, error) {
	locatorAt := endOffset - zipEnd64LocLen
	if locatorAt < 0 {
		return directory, endOffset, nil
	}
	locator := make([]byte, zipEnd64LocLen)
	if _, err := file.ReadAt(locator, locatorAt); err != nil {
		return zipDirectory{}, 0, errZipFormat
	}
	if binary.LittleEndian.Uint32(locator) != zipEnd64LocSignature ||
		binary.LittleEndian.Uint32(locator[4:]) != 0 ||
		binary.LittleEndian.Uint32(locator[16:]) != 1 {
		return directory, endOffset, nil
	}
	end64At := binary.LittleEndian.Uint64(locator[8:])
	if end64At > 1<<62 {
		return zipDirectory{}, 0, errZipFormat
	}
	end := make([]byte, zipEnd64Len)
	if _, err := file.ReadAt(end, int64(end64At)); err != nil {
		return zipDirectory{}, 0, errZipFormat
	}
	if binary.LittleEndian.Uint32(end) != zipEnd64Signature {
		return zipDirectory{}, 0, errZipFormat
	}
	return zipDirectory{
		records: binary.LittleEndian.Uint64(end[32:]),
		size:    binary.LittleEndian.Uint64(end[40:]),
		offset:  binary.LittleEndian.Uint64(end[48:]),
	}, int64(end64At), nil
}

func zipDirectoryStart(file io.ReaderAt, size int64, directory zipDirectory, endOffset int64) (int64, error) {
	const maxInt64 = uint64(1<<63 - 1)
	if directory.size > maxInt64 || directory.offset > maxInt64 {
		return 0, errZipFormat
	}
	base := endOffset - int64(directory.size) - int64(directory.offset)
	start := base + int64(directory.offset)
	if start < 0 || start >= size {
		return 0, errZipFormat
	}
	if base > 0 && int64(directory.offset) < size && hasZipHeaderAt(file, int64(directory.offset)) {
		return int64(directory.offset), nil
	}
	return start, nil
}

func hasZipHeaderAt(file io.ReaderAt, offset int64) bool {
	signature := make([]byte, 4)
	if _, err := file.ReadAt(signature, offset); err != nil {
		return false
	}
	return binary.LittleEndian.Uint32(signature) == zipHeaderSignature
}
