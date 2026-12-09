package chat

import "runtime"

// paneKeyOn is the key that focuses pane n (1 left, 2 right) as the hints show it on goos. macOS
// terminals send no alt without "Option as Meta", so there it is ctrl+] and ctrl+\ (the keys sit
// in that order, left to right); alt+1 and alt+2 still work everywhere.
func paneKeyOn(goos string, n int) string {
	if goos == "darwin" {
		return map[int]string{1: "ctrl+]", 2: "ctrl+\\"}[n]
	}
	return map[int]string{1: "alt+1", 2: "alt+2"}[n]
}

// paneKey is paneKeyOn for this machine.
func paneKey(n int) string { return paneKeyOn(runtime.GOOS, n) }

// paneN is the pane a key focuses: 1, 2, or 0 for any other key.
func paneN(k string) int {
	switch k {
	case "alt+1", "ctrl+]":
		return 1
	case "alt+2", "ctrl+\\":
		return 2
	}
	return 0
}
