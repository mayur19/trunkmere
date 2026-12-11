// Package gen writes the seeded test inputs: a large monorepo history, the
// file contents for every version in it, a CI checkout trace, and small Git
// repositories for the ingestion check. The same seed and profile always
// produce byte-identical output.
package gen

import "math"

// RNG is a small, fast, seedable generator (64-bit mix of a counter). It is
// defined here rather than taken from the standard library so the output
// stays identical across Go releases.
type RNG struct{ s uint64 }

// NewRNG returns a generator for seed.
func NewRNG(seed uint64) *RNG { return &RNG{s: seed} }

// Derive returns an independent generator for a sub-stream.
func Derive(seed uint64, parts ...uint64) *RNG {
	s := seed
	for _, p := range parts {
		s = mix(s ^ (p + 0x9e3779b97f4a7c15))
	}
	return &RNG{s: s}
}

func mix(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// Uint64 returns the next value.
func (r *RNG) Uint64() uint64 {
	r.s += 0x9e3779b97f4a7c15
	return mix(r.s)
}

// Intn returns a value in [0, n). n must be positive.
func (r *RNG) Intn(n int) int { return int(r.Uint64() % uint64(n)) }

// Float returns a value in [0, 1).
func (r *RNG) Float() float64 { return float64(r.Uint64()>>11) / (1 << 53) }

// Chance returns true with probability p.
func (r *RNG) Chance(p float64) bool { return r.Float() < p }

// Skew returns an index in [0, n) biased toward 0. Larger power means a
// heavier head: power 1 is uniform, 3 puts about half the picks in the
// first 1/8 of the range.
func (r *RNG) Skew(n int, power float64) int {
	i := int(float64(n) * math.Pow(r.Float(), power))
	if i >= n {
		i = n - 1
	}
	return i
}

// Geometric returns a count >= 0 with mean (1-p)/p.
func (r *RNG) Geometric(p float64) int {
	n := 0
	for !r.Chance(p) && n < 10000 {
		n++
	}
	return n
}
