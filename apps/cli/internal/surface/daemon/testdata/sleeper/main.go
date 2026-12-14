// Command sleeper stands in for a smithy daemon in the stop tests: it sleeps until killed. With
// "ignore-term" it ignores SIGTERM, as a hung daemon can, and writes the file named by its second
// argument once that is in place.
package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "ignore-term" {
		signal.Ignore(syscall.SIGTERM)
		if len(os.Args) > 2 {
			_ = os.WriteFile(os.Args[2], nil, 0o600)
		}
	}
	time.Sleep(30 * time.Second)
}
