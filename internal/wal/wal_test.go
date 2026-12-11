package wal

import (
	"bytes"
	"fmt"
	"testing"
)

func build(t *testing.T, n int) ([]byte, [][]byte) {
	t.Helper()
	var buf bytes.Buffer
	w, err := NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	var payloads [][]byte
	for i := 0; i < n; i++ {
		p := []byte(fmt.Sprintf("record %d %s", i, bytes.Repeat([]byte{'x'}, i*7)))
		if _, err := w.Append(TypeChangeset, p); err != nil {
			t.Fatal(err)
		}
		payloads = append(payloads, p)
	}
	return buf.Bytes(), payloads
}

func TestScanFull(t *testing.T) {
	seg, payloads := build(t, 20)
	res, err := Scan(bytes.NewReader(seg))
	if err != nil {
		t.Fatal(err)
	}
	if res.Torn || len(res.Records) != 20 || res.ValidEnd != int64(len(seg)) {
		t.Fatalf("got %d records, end %d, torn %v", len(res.Records), res.ValidEnd, res.Torn)
	}
	for i, r := range res.Records {
		if !bytes.Equal(r.Payload, payloads[i]) {
			t.Fatalf("record %d differs", i)
		}
	}
}

// Every possible torn tail must recover to a prefix of whole records.
func TestScanEveryTornTail(t *testing.T) {
	seg, _ := build(t, 8)
	full, _ := Scan(bytes.NewReader(seg))
	ends := map[int64]int{int64(len(Header)): 0}
	for i, r := range full.Records {
		ends[r.Offset+int64(frameSize+len(r.Payload))] = i + 1
	}
	for cut := len(Header); cut <= len(seg); cut++ {
		res, err := Scan(bytes.NewReader(seg[:cut]))
		if err != nil {
			t.Fatalf("cut %d: %v", cut, err)
		}
		want, isBoundary := ends[int64(cut)]
		if isBoundary && (len(res.Records) != want || res.Torn) {
			t.Fatalf("cut %d at boundary: %d records, torn %v", cut, len(res.Records), res.Torn)
		}
		if !isBoundary && !res.Torn {
			t.Fatalf("cut %d mid-record not reported as torn", cut)
		}
		if res.ValidEnd > int64(cut) {
			t.Fatalf("cut %d: valid end %d beyond data", cut, res.ValidEnd)
		}
	}
}

func TestScanDetectsBitFlip(t *testing.T) {
	seg, _ := build(t, 5)
	full, _ := Scan(bytes.NewReader(seg))
	bad := append([]byte(nil), seg...)
	bad[full.Records[3].Offset+frameSize] ^= 0x40
	res, _ := Scan(bytes.NewReader(bad))
	if len(res.Records) != 3 || !res.Torn {
		t.Fatalf("flip in record 3: kept %d records", len(res.Records))
	}
}

func TestFaultWriterTearsWrite(t *testing.T) {
	var buf bytes.Buffer
	fw := &FaultWriter{W: &buf, Budget: int64(len(Header)) + 12}
	w, err := NewWriter(fw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Append(TypeBlob, []byte("abcdefghijklmnop")); err == nil {
		t.Fatal("expected injected failure")
	}
	res, _ := Scan(bytes.NewReader(buf.Bytes()))
	if len(res.Records) != 0 || !res.Torn {
		t.Fatalf("torn append left %d records", len(res.Records))
	}
}

func TestMissingHeader(t *testing.T) {
	if _, err := Scan(bytes.NewReader([]byte("nope"))); err == nil {
		t.Fatal("bad header accepted")
	}
}
