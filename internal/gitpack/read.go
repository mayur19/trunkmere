package gitpack

import (
	"io"

	"trunkmere/internal/notimpl"
)

// Object is one object read from a pack, with deltas already resolved.
type Object struct {
	Type Type
	ID   OID
	Body []byte
}

// ScanPack reads every object in a pack in file order without an index,
// resolving offset and reference deltas, and calls fn for each.
func ScanPack(r io.ReaderAt, size int64, fn func(Object) error) error {
	return notimpl.New("TM-701", "pack scanning with delta resolution")
}

// ReadLoose reads a loose object file from objects/xx/yyyy.
func ReadLoose(path string) (Object, error) {
	return Object{}, notimpl.New("TM-703", "loose object reader")
}
