package raft

// RandSource abstracts pseudo-random generation for deterministic Raft simulations.
type RandSource interface {
	Uint64() uint64
	Intn(n int) int
	Float64() float64
}

// SplitMix64 is a fast, deterministic, allocation-free PRNG.
type SplitMix64 struct {
	state uint64
}

// NewSplitMix64 creates a deterministic PRNG from the supplied seed.
func NewSplitMix64(seed uint64) *SplitMix64 {
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return &SplitMix64{state: seed}
}

// Uint64 returns the next pseudo-random 64-bit unsigned integer.
func (r *SplitMix64) Uint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// Intn returns a pseudo-random integer in [0, n).
func (r *SplitMix64) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.Uint64() % uint64(n))
}

// Float64 returns a pseudo-random float64 in [0.0, 1.0).
func (r *SplitMix64) Float64() float64 {
	return float64(r.Uint64()>>11) / float64(uint64(1)<<53)
}
