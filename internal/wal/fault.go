package wal

import (
	"errors"
	"io"
)

// ErrInjected is the error a FaultWriter returns once its budget is spent.
var ErrInjected = errors.New("wal: injected crash")

// FaultWriter passes writes through until a byte budget runs out, then
// writes only the bytes that fit and fails. It models a process that dies in
// the middle of a write and leaves a torn tail. The crash runner uses the
// same idea at the level of whole write steps (TM-603).
type FaultWriter struct {
	W      io.Writer
	Budget int64 // bytes still allowed; negative means unlimited
}

func (f *FaultWriter) Write(p []byte) (int, error) {
	if f.Budget < 0 {
		return f.W.Write(p)
	}
	if int64(len(p)) <= f.Budget {
		n, err := f.W.Write(p)
		f.Budget -= int64(n)
		return n, err
	}
	n, err := f.W.Write(p[:f.Budget])
	f.Budget = 0
	if err != nil {
		return n, err
	}
	return n, ErrInjected
}
