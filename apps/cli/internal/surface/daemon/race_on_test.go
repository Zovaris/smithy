//go:build race

package daemon

// raceSlowdown widens wall-clock limits in tests: the race detector slows instrumented code 2-20x.
const raceSlowdown = 10
