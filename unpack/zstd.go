package main

import (
	"fmt"
	"io"

	"github.com/klauspost/compress/zstd"
)

const (
	FormatZstd    = "zstd"
	zstdMagic     = "\x28\xb5\x2f\xfd"
	zstdMaxWindow = 128 << 20
)

func looksLikeZstd(head []byte) bool {
	return len(head) >= len(zstdMagic) && string(head[:len(zstdMagic)]) == zstdMagic
}

func zstdReader(source io.Reader) (*zstd.Decoder, error) {
	decoder, err := zstd.NewReader(source, zstd.WithDecoderMaxWindow(zstdMaxWindow), zstd.WithDecoderMaxMemory(zstdMaxWindow), zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
	if err != nil {
		return nil, fmt.Errorf("read zstd: %w", err)
	}
	return decoder, nil
}
