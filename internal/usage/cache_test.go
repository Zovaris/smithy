package usage

import "testing"

func TestCacheHitRate(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		u     Usage
		rate  float64
		known bool
	}{
		{Usage{Input: 100}, 0, false},
		{Usage{Input: 100, CacheReadKnown: true}, 0, true},
		{Usage{Input: 40, CacheRead: 50, CacheWrite: 10}, 50, true},
		{Usage{CacheReadKnown: true}, 0, false},
		{(Usage{Input: 40, CacheRead: 50}).Add(Usage{Input: 10}), 0, false},
	} {
		if rate, known := test.u.CacheHitRate(); rate != test.rate || known != test.known {
			t.Errorf("%+v: got (%v, %v), want (%v, %v)", test.u, rate, known, test.rate, test.known)
		}
	}
}
