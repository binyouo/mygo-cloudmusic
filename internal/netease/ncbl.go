package netease

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"math/big"

	"golang.org/x/crypto/chacha20"
)

// NCBL is the encrypted log file NetEase's desktop client uploads. The
// layout is known from the NeteaseCloudMusicApiEnhanced project's
// util/ncbl.js (MIT), after folltoshe/netease-report-listen-song:
//
//	header  "NCBL", version, header length, 16-byte id, sealed key,
//	        first and last frame number, length of the frames
//	meta    0x4343, length, the client's identity in ChaCha20
//	frame   length, frame number, the Zstandard body in ChaCha20
//
// All numbers are little-endian.

const (
	ncblVersion   = 3
	ncblHeaderLen = 70
	ncblMetaType  = 0x4343
	ncblMaxFrame  = 0x8000
)

// ncblModulus is the RSA modulus that seals a file's key, with exponent 65537.
var ncblModulus, _ = new(big.Int).SetString("fd90bd466ff9bc8a3fec2fbcf263b90d5c564879fa5d7aab89b31c1d5cb4139d", 16)

// ncblRandom gives each file its key, id and first frame number.
var ncblRandom io.Reader = rand.Reader

// ncblSeal wraps body, a few log records, with the meta of who logs them.
func ncblSeal(meta, body []byte) ([]byte, error) {
	var random [32 + 16 + 2]byte
	if _, err := io.ReadFull(ncblRandom, random[:]); err != nil {
		return nil, err
	}
	key, id := random[:32], random[32:48]
	id[6] = id[6]&0x0f | 0x40 // a version 4 UUID
	id[8] = id[8]&0x3f | 0x80
	key[0] = min(key[0], 0xa2) // the key must be below the modulus
	seq := uint32(binary.LittleEndian.Uint16(random[48:]))

	packed := zstdRaw(body)
	// One playback is a single small record, which one frame holds.
	if len(packed) > ncblMaxFrame || len(meta) > 0xffff-ncblHeaderLen-4 {
		return nil, fmt.Errorf("netease: client log too large: %d bytes, meta %d", len(packed), len(meta))
	}
	sealed := new(big.Int).Exp(new(big.Int).SetBytes(key), big.NewInt(65537), ncblModulus).FillBytes(make([]byte, 32))

	metaSealed, err := ncblCrypt(sealed, id, meta)
	if err != nil {
		return nil, err
	}
	bodySealed, err := ncblCrypt(key, id, packed)
	if err != nil {
		return nil, err
	}

	le := binary.LittleEndian
	out := []byte("NCBL")
	out = le.AppendUint32(out, ncblVersion)
	out = le.AppendUint16(out, uint16(ncblHeaderLen+4+len(meta)))
	out = append(out, id...)
	out = append(out, sealed...)
	out = le.AppendUint32(out, seq)
	out = le.AppendUint32(out, seq)
	out = le.AppendUint32(out, uint32(6+len(bodySealed)))
	out = le.AppendUint16(out, ncblMetaType)
	out = le.AppendUint16(out, uint16(len(metaSealed)))
	out = append(out, metaSealed...)
	out = le.AppendUint16(out, uint16(len(bodySealed)))
	out = le.AppendUint32(out, seq)
	return append(out, bodySealed...), nil
}

// ncblCrypt applies ChaCha20 as a file with this id does: the id gives the
// nonce and the first block's number. It opens what it seals.
func ncblCrypt(key, id, data []byte) ([]byte, error) {
	c, err := chacha20.NewUnauthenticatedCipher(key, id[:12])
	if err != nil {
		return nil, err
	}
	c.SetCounter(binary.LittleEndian.Uint32(id[12:]) >> 2)
	out := make([]byte, len(data))
	c.XORKeyStream(out, data)
	return out, nil
}

// zstdRaw frames data as Zstandard (RFC 8878) in one uncompressed block,
// so data is at most 128 KiB. The format matters and the size does not:
// NetEase acknowledges a gzip body, and never counts the play in it.
func zstdRaw(data []byte) []byte {
	le := binary.LittleEndian
	// Single segment, with a 4-byte content size.
	out := []byte{0x28, 0xb5, 0x2f, 0xfd, 0xa0}
	out = le.AppendUint32(out, uint32(len(data)))
	block := uint32(len(data))<<3 | 1 // raw, and the last
	out = append(out, byte(block), byte(block>>8), byte(block>>16))
	return append(out, data...)
}
