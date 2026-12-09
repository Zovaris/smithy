package events

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// LifeLog keeps a Life fed from the events log (File and its rotated .1), reading only the lines
// appended since the last Report, so a large log is parsed once. The zero value is ready.
type LifeLog struct {
	mu    sync.Mutex
	life  Life
	price func(model string, u usage.Usage) *float64
	zone  string
	off   int64 // bytes of File() counted
	old   int64 // size of File()+".1" when last seen
}

// Report counts what is new in the log, then sums it as of now; price, when set, estimates the
// cost of runs that recorded none.
func (g *LifeLog) Report(now time.Time, price func(model string, u usage.Usage) *float64) (LifeReport, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.price = price
	name, off := now.Zone()
	if z := name + strconv.Itoa(off); z != g.zone {
		g.life, g.off, g.old, g.zone = Life{}, 0, -1, z
	}
	main, rot := File(), File()+".1"
	size := func(f string) int64 {
		if fi, err := os.Stat(f); err == nil {
			return fi.Size()
		}
		return 0
	}
	sm, sr := size(main), size(rot)
	if g.old >= 0 && sm >= g.off && sr != g.old { // .1 replaced some other way: start over
		g.life, g.old = Life{}, -1
	}
	var err error
	switch {
	case g.old < 0:
		g.old, err = g.read(rot, 0, now.Location())
		if err == nil {
			g.off, err = g.read(main, 0, now.Location())
		}
	case sm < g.off: // rotated: the old file is now .1; count its tail, then the new file
		if sr >= g.off {
			_, err = g.read(rot, g.off, now.Location())
		}
		g.old = sr
		if err == nil {
			g.off, err = g.read(main, 0, now.Location())
		}
	default:
		g.off, err = g.read(main, g.off, now.Location())
	}
	return g.life.Report(now), err
}

// read counts the whole lines of f from byte from on and returns the offset after the last one.
func (g *LifeLog) read(f string, from int64, loc *time.Location) (int64, error) {
	fh, err := os.Open(f)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return from, err
	}
	defer fh.Close()
	if _, err := fh.Seek(from, io.SeekStart); err != nil {
		return from, err
	}
	br := bufio.NewReaderSize(fh, 64<<10)
	for {
		line, err := br.ReadBytes('\n')
		if err != nil {
			return from, nil
		}
		from += int64(len(line))
		if !bytes.Contains(line, []byte(`"usage"`)) {
			continue
		}
		var e Event
		if json.Unmarshal(line, &e) == nil {
			g.life.Add(e, loc, g.price)
		}
	}
}
