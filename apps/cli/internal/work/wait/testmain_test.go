package wait

import (
	"os"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	retryDelay = 10 * time.Millisecond // a retried first poll needs no real 2 s wait here
	os.Exit(m.Run())
}
