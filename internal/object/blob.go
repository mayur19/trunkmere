// Package object holds the canonical encodings of the three object kinds:
// blobs (file contents), trees (one directory level) and changesets (one
// entry in the server's write-ahead log). Canonical means one value has
// exactly one encoding, so equal values always hash to the same ID.
package object

import (
	"bytes"
	"compress/flate"
	"fmt"
	"io"

	"trunkmere/internal/hashid"
)

// Stored blob codecs. The codec byte is not part of the blob's ID: the ID is
// the hash of the raw content, so recompressing never renames anything.
const (
	CodecRaw   byte = 0
	CodecFlate byte = 1
)

// minCompress is the size below which compression is not attempted.
const minCompress = 64

// BlobID returns the content address of raw file contents.
func BlobID(content []byte) hashid.ID { return hashid.Of(hashid.KindBlob, content) }

// EncodeBlob returns the stored form of content: a codec byte followed by
// the payload. Content is compressed when that makes it smaller.
func EncodeBlob(content []byte) []byte {
	if len(content) >= minCompress {
		var buf bytes.Buffer
		buf.WriteByte(CodecFlate)
		fw, _ := flate.NewWriter(&buf, flate.DefaultCompression)
		fw.Write(content)
		fw.Close()
		if buf.Len() < len(content)+1 {
			return buf.Bytes()
		}
	}
	out := make([]byte, 0, len(content)+1)
	out = append(out, CodecRaw)
	return append(out, content...)
}

// DecodeBlob reverses EncodeBlob. maxSize bounds the decompressed size so a
// hostile payload cannot exhaust memory; pass 0 for no limit.
func DecodeBlob(stored []byte, maxSize int64) ([]byte, error) {
	if len(stored) == 0 {
		return nil, fmt.Errorf("%w: empty blob", ErrCorrupt)
	}
	switch stored[0] {
	case CodecRaw:
		if maxSize > 0 && int64(len(stored)-1) > maxSize {
			return nil, fmt.Errorf("%w: blob larger than %d bytes", ErrCorrupt, maxSize)
		}
		return append([]byte(nil), stored[1:]...), nil
	case CodecFlate:
		fr := flate.NewReader(bytes.NewReader(stored[1:]))
		defer fr.Close()
		var src io.Reader = fr
		if maxSize > 0 {
			src = io.LimitReader(fr, maxSize+1)
		}
		out, err := io.ReadAll(src)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrCorrupt, err)
		}
		if maxSize > 0 && int64(len(out)) > maxSize {
			return nil, fmt.Errorf("%w: blob larger than %d bytes", ErrCorrupt, maxSize)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%w: unknown blob codec %d", ErrCorrupt, stored[0])
	}
}
