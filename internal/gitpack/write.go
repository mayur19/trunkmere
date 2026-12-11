package gitpack

import (
	"bufio"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"io"
	"os"
)

// PackWriter writes an undeltified version-2 pack file. Objects are written
// as they arrive; the object count in the header is patched on Close and the
// trailing checksum is computed by re-reading the file.
type PackWriter struct {
	f     *os.File
	bw    *bufio.Writer
	count uint32
	seen  map[OID]bool
	zw    *zlib.Writer
}

// CreatePack starts a pack at path.
func CreatePack(path string) (*PackWriter, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	bw := bufio.NewWriterSize(f, 1<<20)
	hdr := []byte{'P', 'A', 'C', 'K', 0, 0, 0, 2, 0, 0, 0, 0}
	bw.Write(hdr)
	return &PackWriter{f: f, bw: bw, seen: map[OID]bool{}, zw: newZ()}, nil
}

// Add writes an object unless an identical one was already written, and
// returns its ID.
func (p *PackWriter) Add(t Type, body []byte) (OID, error) {
	id := Hash(t, body)
	if p.seen[id] {
		return id, nil
	}
	p.seen[id] = true
	// Object header: type in bits 4-6 of the first byte, size in 4 + 7k bits.
	size := uint64(len(body))
	c := byte(t)<<4 | byte(size&0x0f)
	size >>= 4
	var hdr []byte
	for size > 0 {
		hdr = append(hdr, c|0x80)
		c = byte(size & 0x7f)
		size >>= 7
	}
	hdr = append(hdr, c)
	if _, err := p.bw.Write(hdr); err != nil {
		return id, err
	}
	p.zw.Reset(p.bw)
	if _, err := p.zw.Write(body); err != nil {
		return id, err
	}
	if err := p.zw.Close(); err != nil {
		return id, err
	}
	p.count++
	return id, nil
}

// Count is the number of objects written.
func (p *PackWriter) Count() int { return int(p.count) }

// Close patches the header, appends the checksum and closes the file.
func (p *PackWriter) Close() error {
	if err := p.bw.Flush(); err != nil {
		p.f.Close()
		return err
	}
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], p.count)
	if _, err := p.f.WriteAt(n[:], 8); err != nil {
		p.f.Close()
		return err
	}
	if _, err := p.f.Seek(0, io.SeekStart); err != nil {
		p.f.Close()
		return err
	}
	h := sha1.New()
	if _, err := io.Copy(h, p.f); err != nil {
		p.f.Close()
		return err
	}
	if _, err := p.f.Write(h.Sum(nil)); err != nil {
		p.f.Close()
		return err
	}
	return p.f.Close()
}

// newZ uses the fastest zlib level: the pack is test input, and speed of
// generation matters more than its size.
func newZ() *zlib.Writer {
	zw, _ := zlib.NewWriterLevel(io.Discard, zlib.BestSpeed)
	return zw
}
