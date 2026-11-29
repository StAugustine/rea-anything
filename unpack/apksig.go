package main

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	_ "crypto/sha512"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

const (
	zipEndMagic          = 0x06054b50
	zipEndFixedBytes     = 22
	zipEndSearchBytes    = zipEndFixedBytes + 0xffff
	zip64LocatorMagic    = 0x07064b50
	zip64LocatorBytes    = 20
	signingBlockMagic    = "APK Sig Block 42"
	signingBlockFooter   = 24
	signingBlockMaxBytes = 16 << 20
	schemeV2BlockID      = 0x7109871a
	schemeV3BlockID      = 0xf05368c0
	digestChunkBytes     = 1 << 20
	chunkPrefix          = 0xa5
	topPrefix            = 0x5a
	maxSignedParts       = 64
	maxPublicKeyBytes    = 1200
	maxCertificateBytes  = 16 << 10
	maxRSABits           = 8192
)

var (
	ErrNoSigningBlock       = errors.New("no APK signing block with a v2 or v3 signature")
	ErrBadSigningBlock      = errors.New("malformed APK signing block")
	ErrSignatureMismatch    = errors.New("APK signature does not verify")
	ErrUnsupportedSignature = errors.New("APK signature uses nothing this verifier supports")
)

type Signer struct {
	Scheme      string `json:"scheme"`
	Certificate string `json:"certificate_sha256"`
	Subject     string `json:"subject"`
}

type signatureAlgorithm struct {
	hash   crypto.Hash
	pss    bool
	ecdsa  bool
	strong int
}

var signatureAlgorithms = map[uint32]signatureAlgorithm{
	0x0101: {hash: crypto.SHA256, pss: true, strong: 1},
	0x0102: {hash: crypto.SHA512, pss: true, strong: 2},
	0x0103: {hash: crypto.SHA256, strong: 1},
	0x0104: {hash: crypto.SHA512, strong: 2},
	0x0201: {hash: crypto.SHA256, ecdsa: true, strong: 1},
	0x0202: {hash: crypto.SHA512, ecdsa: true, strong: 2},
}

type zipLayout struct {
	blockStart int64
	directory  int64
	end        int64
	endRecord  []byte
	block      []byte
}

type cursor struct {
	data []byte
}

func (c *cursor) uint32() (uint32, error) {
	if len(c.data) < 4 {
		return 0, ErrBadSigningBlock
	}
	value := binary.LittleEndian.Uint32(c.data)
	c.data = c.data[4:]
	return value, nil
}

func (c *cursor) prefixed() ([]byte, error) {
	size, err := c.uint32()
	if err != nil || int64(size) > int64(len(c.data)) {
		return nil, ErrBadSigningBlock
	}
	value := c.data[:size]
	c.data = c.data[size:]
	return value, nil
}

func (c *cursor) sequence() ([][]byte, error) {
	body, err := c.prefixed()
	if err != nil {
		return nil, err
	}
	inner := cursor{data: body}
	var parts [][]byte
	for len(inner.data) > 0 {
		part, err := inner.prefixed()
		if err != nil || len(parts) == maxSignedParts {
			return nil, ErrBadSigningBlock
		}
		parts = append(parts, part)
	}
	return parts, nil
}

func findDirectory(file io.ReaderAt, size int64) (zipLayout, error) {
	if size < zipEndFixedBytes {
		return zipLayout{}, ErrBadSigningBlock
	}
	tailBytes := min(size, zipEndSearchBytes)
	tail := make([]byte, tailBytes)
	if _, err := file.ReadAt(tail, size-tailBytes); err != nil {
		return zipLayout{}, errors.Join(ErrBadSigningBlock, err)
	}
	at := -1
	for offset := len(tail) - zipEndFixedBytes; offset >= 0; offset-- {
		if binary.LittleEndian.Uint32(tail[offset:]) == zipEndMagic && int(binary.LittleEndian.Uint16(tail[offset+20:]))+offset+zipEndFixedBytes == len(tail) {
			at = offset
			break
		}
	}
	if at < 0 {
		return zipLayout{}, fmt.Errorf("%w: no end of central directory", ErrBadSigningBlock)
	}
	layout := zipLayout{end: size - tailBytes + int64(at), endRecord: tail[at:]}
	if at >= zip64LocatorBytes && binary.LittleEndian.Uint32(tail[at-zip64LocatorBytes:]) == zip64LocatorMagic {
		return zipLayout{}, fmt.Errorf("%w: zip64 archive", ErrUnsupportedSignature)
	}
	directoryBytes := int64(binary.LittleEndian.Uint32(layout.endRecord[12:]))
	layout.directory = int64(binary.LittleEndian.Uint32(layout.endRecord[16:]))
	if layout.directory+directoryBytes != layout.end {
		return zipLayout{}, fmt.Errorf("%w: the central directory does not end where the archive's end record begins", ErrUnsupportedSignature)
	}
	layout.blockStart = layout.directory
	return layout, nil
}

func locate(file io.ReaderAt, size int64) (zipLayout, error) {
	layout, err := findDirectory(file, size)
	if err != nil {
		return zipLayout{}, err
	}
	if layout.directory < signingBlockFooter+8 {
		return zipLayout{}, ErrNoSigningBlock
	}
	footer := make([]byte, signingBlockFooter)
	if _, err := file.ReadAt(footer, layout.directory-signingBlockFooter); err != nil {
		return zipLayout{}, errors.Join(ErrBadSigningBlock, err)
	}
	if string(footer[8:]) != signingBlockMagic {
		return zipLayout{}, ErrNoSigningBlock
	}
	blockBytes := binary.LittleEndian.Uint64(footer)
	if blockBytes < signingBlockFooter || blockBytes > signingBlockMaxBytes || int64(blockBytes)+8 > layout.directory {
		return zipLayout{}, ErrBadSigningBlock
	}
	layout.blockStart = layout.directory - int64(blockBytes) - 8
	whole := make([]byte, blockBytes+8)
	if _, err := file.ReadAt(whole, layout.blockStart); err != nil {
		return zipLayout{}, errors.Join(ErrBadSigningBlock, err)
	}
	if binary.LittleEndian.Uint64(whole) != blockBytes {
		return zipLayout{}, ErrBadSigningBlock
	}
	layout.block = whole[8 : len(whole)-signingBlockFooter]
	return layout, nil
}

func schemeBlocks(block []byte) (map[uint32][]byte, error) {
	found := map[uint32][]byte{}
	for len(block) > 0 {
		if len(block) < 12 {
			return nil, ErrBadSigningBlock
		}
		size := binary.LittleEndian.Uint64(block)
		if size < 4 || size > uint64(len(block)-8) {
			return nil, ErrBadSigningBlock
		}
		id := binary.LittleEndian.Uint32(block[8:])
		if _, twice := found[id]; twice && (id == schemeV2BlockID || id == schemeV3BlockID) {
			return nil, ErrBadSigningBlock
		}
		found[id] = block[12 : 8+size]
		block = block[8+size:]
	}
	return found, nil
}

func sectionDigest(file io.ReaderAt, layout zipLayout, algorithm crypto.Hash) ([]byte, error) {
	patchedEnd := bytes.Clone(layout.endRecord)
	binary.LittleEndian.PutUint32(patchedEnd[16:], uint32(layout.blockStart))
	sections := []io.Reader{
		io.NewSectionReader(file, 0, layout.blockStart),
		io.NewSectionReader(file, layout.directory, layout.end-layout.directory),
		bytes.NewReader(patchedEnd),
	}
	lengths := []int64{layout.blockStart, layout.end - layout.directory, int64(len(patchedEnd))}
	chunks := 0
	for _, length := range lengths {
		chunks += int((length + digestChunkBytes - 1) / digestChunkBytes)
	}
	top := algorithm.New()
	head := []byte{topPrefix, 0, 0, 0, 0}
	binary.LittleEndian.PutUint32(head[1:], uint32(chunks))
	top.Write(head)
	buffer := make([]byte, digestChunkBytes)
	each := algorithm.New()
	for index, section := range sections {
		remaining := lengths[index]
		for remaining > 0 {
			size := min(remaining, digestChunkBytes)
			if _, err := io.ReadFull(section, buffer[:size]); err != nil {
				return nil, errors.Join(ErrBadSigningBlock, err)
			}
			each.Reset()
			prefix := []byte{chunkPrefix, 0, 0, 0, 0}
			binary.LittleEndian.PutUint32(prefix[1:], uint32(size))
			each.Write(prefix)
			each.Write(buffer[:size])
			top.Write(each.Sum(nil))
			remaining -= size
		}
	}
	return top.Sum(nil), nil
}

func checkSignature(algorithm signatureAlgorithm, key any, signed, signature []byte) error {
	hasher := algorithm.hash.New()
	hasher.Write(signed)
	sum := hasher.Sum(nil)
	switch public := key.(type) {
	case *rsa.PublicKey:
		if algorithm.ecdsa {
			return ErrSignatureMismatch
		}
		if algorithm.pss {
			return rsa.VerifyPSS(public, algorithm.hash, sum, signature, &rsa.PSSOptions{SaltLength: algorithm.hash.Size()})
		}
		return rsa.VerifyPKCS1v15(public, algorithm.hash, sum, signature)
	case *ecdsa.PublicKey:
		if !algorithm.ecdsa || !ecdsa.VerifyASN1(public, sum, signature) {
			return ErrSignatureMismatch
		}
		return nil
	}
	return ErrUnsupportedSignature
}

func idAndValue(part []byte) (uint32, []byte, error) {
	inner := cursor{data: part}
	id, err := inner.uint32()
	if err != nil {
		return 0, nil, err
	}
	value, err := inner.prefixed()
	return id, value, err
}

func verifySigner(file io.ReaderAt, layout zipLayout, signer []byte, v3 bool) (Signer, error) {
	outer := cursor{data: signer}
	signed, err := outer.prefixed()
	if err != nil {
		return Signer{}, err
	}
	var supported []byte
	if v3 {
		if len(outer.data) < 8 {
			return Signer{}, ErrBadSigningBlock
		}
		supported, outer.data = outer.data[:8], outer.data[8:]
	}
	signatures, err := outer.sequence()
	if err != nil {
		return Signer{}, err
	}
	publicKey, err := outer.prefixed()
	if err != nil {
		return Signer{}, err
	}
	if len(publicKey) > maxPublicKeyBytes {
		return Signer{}, fmt.Errorf("%w: public key of %d bytes", ErrUnsupportedSignature, len(publicKey))
	}
	key, err := x509.ParsePKIXPublicKey(publicKey)
	if err != nil {
		return Signer{}, errors.Join(ErrUnsupportedSignature, err)
	}
	_, elliptic := key.(*ecdsa.PublicKey)
	if public, isRSA := key.(*rsa.PublicKey); isRSA && public.N.BitLen() > maxRSABits {
		return Signer{}, fmt.Errorf("%w: RSA key of %d bits", ErrUnsupportedSignature, public.N.BitLen())
	}
	var chosen signatureAlgorithm
	var chosenID uint32
	var chosenSignature []byte
	for _, part := range signatures {
		id, value, err := idAndValue(part)
		if err != nil {
			return Signer{}, err
		}
		if known, ok := signatureAlgorithms[id]; ok && known.ecdsa == elliptic && known.strong > chosen.strong {
			chosen, chosenID, chosenSignature = known, id, value
		}
	}
	if chosen.strong == 0 {
		return Signer{}, ErrUnsupportedSignature
	}
	if err := checkSignature(chosen, key, signed, chosenSignature); err != nil {
		return Signer{}, errors.Join(ErrSignatureMismatch, err)
	}
	inner := cursor{data: signed}
	digests, err := inner.sequence()
	if err != nil {
		return Signer{}, err
	}
	certificates, err := inner.sequence()
	if err != nil || len(certificates) == 0 || len(certificates[0]) > maxCertificateBytes {
		return Signer{}, ErrBadSigningBlock
	}
	if v3 && (len(inner.data) < 8 || !bytes.Equal(inner.data[:8], supported)) {
		return Signer{}, fmt.Errorf("%w: the signed platform range differs from the one outside the signature", ErrSignatureMismatch)
	}
	var expected []byte
	for _, part := range digests {
		id, value, err := idAndValue(part)
		if err != nil {
			return Signer{}, err
		}
		if id == chosenID {
			expected = value
		}
	}
	if expected == nil {
		return Signer{}, fmt.Errorf("%w: no digest for the signature that verified", ErrBadSigningBlock)
	}
	actual, err := sectionDigest(file, layout, chosen.hash)
	if err != nil {
		return Signer{}, err
	}
	if !bytes.Equal(expected, actual) {
		return Signer{}, fmt.Errorf("%w: the file was changed after it was signed", ErrSignatureMismatch)
	}
	leaf, err := x509.ParseCertificate(certificates[0])
	if err != nil {
		return Signer{}, errors.Join(ErrUnsupportedSignature, err)
	}
	if !bytes.Equal(leaf.RawSubjectPublicKeyInfo, publicKey) {
		return Signer{}, fmt.Errorf("%w: the certificate is not for the key that signed", ErrSignatureMismatch)
	}
	fingerprint := sha256.Sum256(certificates[0])
	scheme := "v2"
	if v3 {
		scheme = "v3"
	}
	return Signer{Scheme: scheme, Certificate: hex.EncodeToString(fingerprint[:]), Subject: leaf.Subject.String()}, nil
}

func VerifyAPK(file io.ReaderAt, size int64) (Signer, error) {
	layout, err := locate(file, size)
	if err != nil {
		return Signer{}, err
	}
	blocks, err := schemeBlocks(layout.block)
	if err != nil {
		return Signer{}, err
	}
	value, v3 := blocks[schemeV2BlockID], false
	if value == nil {
		value, v3 = blocks[schemeV3BlockID], true
	}
	if value == nil {
		return Signer{}, ErrNoSigningBlock
	}
	signers, err := (&cursor{data: value}).sequence()
	if err != nil {
		return Signer{}, err
	}
	if len(signers) != 1 {
		return Signer{}, fmt.Errorf("%w: %d signers", ErrUnsupportedSignature, len(signers))
	}
	return verifySigner(file, layout, signers[0], v3)
}
