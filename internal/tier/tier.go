// Package tier is the object-serving hierarchy: a daemon on every build
// node, a cache per region, and the authoritative server. All three speak
// the same RPC. Every request names an immutable object by its content
// address, so any tier holding the bytes can answer, and every tier checks
// what it receives against the ID.
package tier

import (
	"context"

	"trunkmere/internal/hashid"
	"trunkmere/internal/notimpl"
	"trunkmere/internal/store"
)

// Stats counts traffic through one tier.
type Stats struct {
	Requests     int64
	Hits         int64
	Misses       int64
	BytesServed  int64
	BytesFetched int64
}

// HitRate is Hits / Requests.
func (s Stats) HitRate() float64 {
	if s.Requests == 0 {
		return 0
	}
	return float64(s.Hits) / float64(s.Requests)
}

// Getter is the one RPC every tier serves.
type Getter interface {
	Get(ctx context.Context, id hashid.ID) ([]byte, error)
	GetMany(ctx context.Context, ids []hashid.ID, fn func(hashid.ID, []byte) error) error
	Stats() Stats
}

// DaemonOptions configures a node daemon.
type DaemonOptions struct {
	CacheBytes int64
	Snapshot   string // path of a periodically refreshed starting snapshot
}

// NewDaemon returns a node daemon in front of upstream.
func NewDaemon(upstream Getter, opts DaemonOptions) (Getter, error) {
	return nil, notimpl.New("TM-503", "node daemon object cache")
}

// NewCache returns a regional cache in front of upstream.
func NewCache(upstream Getter, cacheBytes int64) (Getter, error) {
	return nil, notimpl.New("TM-511", "regional cache tier")
}

// NewServer exposes a store as the top tier.
func NewServer(repo store.Repo) (Getter, error) {
	return nil, notimpl.New("TM-521", "authoritative tier over the store")
}

// Checkout lays out the files under dirs of the tree at root into dest,
// fetching only the trees and blobs it needs through g. It returns the
// number of files written.
func Checkout(ctx context.Context, g Getter, root hashid.ID, dirs []string, dest string) (int, error) {
	return 0, notimpl.New("TM-531", "sparse checkout client")
}
