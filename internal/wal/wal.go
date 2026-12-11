// Package wal is the record framing for the server's write-ahead log. The
// log is append-only. Each record carries its length and a checksum, so
// recovery can find the longest valid prefix after a crash that left a torn
// or half-written tail.
//
// Only the framing and recovery scan exist today. Segment rotation, the
// index from changeset ID to log offset, and group commit are TM-201..TM-209.
package wal

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
)

// Header starts every segment file.
const Header = "TMWAL1\n"

// MaxRecord bounds one record's payload.
const MaxRecord = 64 << 20

// Record types.
const (
	TypeChangeset  byte = 1 // encoded object.Changeset
	TypeBlob       byte = 2 // stored blob (codec byte + payload)
	TypeTree       byte = 3 // encoded object.Tree (derived, may be rebuilt)
	TypeRef        byte = 4 // ref update: name, old ID, new ID
	TypeCheckpoint byte = 5
)

const frameSize = 4 + 4 + 1 // length, crc, type

var table = crc32.MakeTable(crc32.Castagnoli)

// ErrTooLarge is returned for payloads above MaxRecord.
var ErrTooLarge = errors.New("wal: record too large")

// Record is one framed entry.
type Record struct {
	Offset  int64 // byte offset of the frame within the segment
	Type    byte
	Payload []byte
}

// Writer appends records to a segment.
type Writer struct {
	w   io.Writer
	off int64
	buf []byte
}

// NewWriter writes the segment header and returns a writer. Use
// ResumeWriter to append to a segment that already has a header.
func NewWriter(w io.Writer) (*Writer, error) {
	n, err := io.WriteString(w, Header)
	return &Writer{w: w, off: int64(n)}, err
}

// ResumeWriter continues a segment whose valid data ends at off.
func ResumeWriter(w io.Writer, off int64) *Writer { return &Writer{w: w, off: off} }

// Offset is where the next record will start.
func (w *Writer) Offset() int64 { return w.off }

// Append frames and writes one record and returns its offset. It does not
// sync; durability is the caller's job.
func (w *Writer) Append(typ byte, payload []byte) (int64, error) {
	if len(payload) > MaxRecord {
		return 0, ErrTooLarge
	}
	w.buf = w.buf[:0]
	w.buf = binary.LittleEndian.AppendUint32(w.buf, uint32(len(payload)))
	crc := crc32.Update(crc32.Checksum([]byte{typ}, table), table, payload)
	w.buf = binary.LittleEndian.AppendUint32(w.buf, crc)
	w.buf = append(w.buf, typ)
	w.buf = append(w.buf, payload...)
	at := w.off
	n, err := w.w.Write(w.buf)
	w.off += int64(n)
	if err != nil {
		return at, fmt.Errorf("wal: append at %d: %w", at, err)
	}
	return at, nil
}

// ScanResult is what recovery found.
type ScanResult struct {
	Records  []Record
	ValidEnd int64 // offset just past the last good record
	Torn     bool  // true if bytes after ValidEnd were ignored
}

// Scan reads a whole segment and returns every record up to the first
// damaged or incomplete one. A missing or wrong header is an error, because
// it means this is not a segment at all.
func Scan(r io.Reader) (ScanResult, error) {
	br := bufio.NewReaderSize(r, 1<<20)
	hdr := make([]byte, len(Header))
	if _, err := io.ReadFull(br, hdr); err != nil || string(hdr) != Header {
		return ScanResult{}, errors.New("wal: missing segment header")
	}
	res := ScanResult{ValidEnd: int64(len(Header))}
	frame := make([]byte, frameSize)
	for {
		_, err := io.ReadFull(br, frame)
		if err == io.EOF {
			return res, nil
		}
		if err != nil {
			res.Torn = true
			return res, nil
		}
		n := binary.LittleEndian.Uint32(frame[0:4])
		want := binary.LittleEndian.Uint32(frame[4:8])
		typ := frame[8]
		if n > MaxRecord {
			res.Torn = true
			return res, nil
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(br, payload); err != nil {
			res.Torn = true
			return res, nil
		}
		got := crc32.Update(crc32.Checksum([]byte{typ}, table), table, payload)
		if got != want {
			res.Torn = true
			return res, nil
		}
		res.Records = append(res.Records, Record{Offset: res.ValidEnd, Type: typ, Payload: payload})
		res.ValidEnd += int64(frameSize) + int64(n)
	}
}
