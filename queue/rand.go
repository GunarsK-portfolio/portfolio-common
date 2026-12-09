package queue

import (
	crand "crypto/rand"
	"encoding/binary"
)

// randFloat64 returns a uniform value in [0, 1) from crypto/rand.
func randFloat64() float64 {
	var b [8]byte
	_, _ = crand.Read(b[:])
	return float64(binary.BigEndian.Uint64(b[:])>>11) / (1 << 53)
}
