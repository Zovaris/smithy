//go:build !harness

package stats

// daemonWaiting is empty in a build without the daemon.
func daemonWaiting() ([]Waiting, error) { return nil, nil }
