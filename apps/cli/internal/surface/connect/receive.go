package connect

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// refused is an error only the user can mend: the app does not take the bot's token (or its setup).
type refused struct{ error }

func (r refused) Error() string { return "the app refused this bot: " + r.error.Error() }
func (r refused) Unwrap() error { return r.error }

func isRefused(err error) bool {
	var r refused
	return errors.As(err, &r)
}

// links are the receivers that run now and how each bot's last receive went. Its lock is never held
// while a message is sent, so a slow app does not hold up a reader of the settings.
type links struct {
	mu   sync.Mutex
	ctx  context.Context // Run's; nil until it starts
	wg   sync.WaitGroup
	run  map[any]*receiver // by bot, or by a Connector that is no Room
	errs map[string]error  // by BotKey
}

type receiver struct {
	stop context.CancelFunc
	done chan struct{}
}

// refusedWait is how long a refused bot waits before it asks again.
const refusedWait = time.Minute

// Run receives from every connector (once per bot, whatever its channels) until ctx ends, backing
// off after an error, and retries queued sends every few seconds.
func (h *Hub) Run(ctx context.Context) {
	h.link.mu.Lock()
	h.link.ctx = ctx
	h.link.mu.Unlock()
	h.sync()
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			h.link.mu.Lock()
			h.link.ctx = nil // no sync adds a receiver past this point
			h.link.mu.Unlock()
			h.link.wg.Wait()
			return
		case <-t.C:
			h.Retry(ctx)
		}
	}
}

// Reload changes the channels while the hub runs. Bots that stay the same (see Build) are not
// touched; of the others the old connection ends, once what it received is handled, before the new
// one starts, so a token never has two receivers. Threads, sessions and decisions are state, which
// is keyed by channel and stays.
func (h *Hub) Reload(conns []Connector) {
	h.mu.Lock()
	h.load()
	h.Conns = conns
	h.adopt()
	h.save()
	h.mu.Unlock()
	h.sync()
}

// Rekey gives a channel's threads, open decisions and queued notes to the channel that takes its
// place under another bot: ids of threads and messages are the app's, the same for every bot.
func (h *Hub) Rekey(from, to string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.load()
	p := from + "|"
	rename(st.Threads, p, to+"|")
	rename(st.Chats, p, to+"|")
	rename(st.Hears, p, to+"|")
	rename(st.Sent, p, to+"|")
	for _, d := range st.Decisions {
		if ref, ok := d.Refs[from]; ok {
			d.Refs[to] = ref
			delete(d.Refs, from)
		}
		if picked, ok := d.Picked[from]; ok {
			d.Picked[to] = picked
			delete(d.Picked, from)
		}
	}
	for _, q := range st.Queue {
		if q.Conn == from {
			q.Conn = to
		}
	}
	for k, own := range st.Owners {
		if own == from {
			st.Owners[k] = to
		}
	}
	h.save()
}

// SamePlace reports whether two state keys are one place under two bots.
func SamePlace(from, to string) bool { return from != "" && from != to && placeOf(from) == placeOf(to) }

func rename[V any](m map[string]V, from, to string) {
	for k, v := range m {
		if len(k) >= len(from) && k[:len(from)] == from {
			delete(m, k)
			m[to+k[len(from):]] = v
		}
	}
}

// sync starts a receiver for each bot of Conns that has none and stops those of the rest.
func (h *Hub) sync() {
	h.mu.Lock()
	want := map[any]Connector{}
	var order []any
	for _, c := range h.Conns {
		var src any = c
		if r, ok := c.(*Room); ok {
			src = r.Bot
		}
		if want[src] == nil {
			want[src] = c
			order = append(order, src)
		}
	}
	h.mu.Unlock()
	l := &h.link
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ctx == nil || l.ctx.Err() != nil {
		return
	}
	if l.run == nil {
		l.run, l.errs = map[any]*receiver{}, map[string]error{}
	}
	var ending []chan struct{}
	for src, r := range l.run {
		if want[src] == nil {
			r.stop()
			ending = append(ending, r.done)
			delete(l.run, src)
		}
	}
	live := map[string]bool{}
	for _, src := range order {
		live[botOf(want[src])] = true
		if l.run[src] != nil {
			continue
		}
		delete(l.errs, botOf(want[src]))
		if s, ok := src.(interface{ SetLog(func(string)) }); ok && h.Log != nil {
			s.SetLog(h.Log)
		}
		run, stop := context.WithCancel(l.ctx)
		r := &receiver{stop: stop, done: make(chan struct{})}
		l.run[src] = r
		l.wg.Add(1)
		go func(all context.Context, c Connector) {
			defer l.wg.Done()
			defer close(r.done)
			defer stop()
			for _, d := range ending {
				<-d
			}
			h.receive(all, run, c)
		}(l.ctx, want[src])
	}
	for k := range l.errs {
		if !live[k] {
			delete(l.errs, k)
		}
	}
}

func botOf(c Connector) string {
	if r, ok := c.(*Room); ok {
		return r.BotKey()
	}
	return c.Name()
}

// receive runs one bot's receive loop until run ends. What came in is handled under all, the
// hub's own context, so a reload never cuts a message in half.
func (h *Hub) receive(all, run context.Context, c Connector) {
	bot := botOf(c)
	take := func(ins []Inbound) {
		for _, in := range ins {
			if to := h.route(c, in); to != nil {
				h.Handle(all, to, in)
			}
		}
	}
	if r, ok := c.(*Room); ok {
		if b, ok := r.Bot.(interface{ Close() []Inbound }); ok {
			defer func() { take(b.Close()) }()
		}
	}
	for run.Err() == nil {
		ins, err := c.Receive(run)
		if err != nil {
			if run.Err() != nil {
				return
			}
			h.noteErr(bot, err)
			wait := 5 * time.Second
			if isRefused(err) {
				wait = refusedWait
			}
			select {
			case <-run.Done():
			case <-time.After(wait):
			}
			continue
		}
		if run.Err() == nil {
			h.noteErr(bot, nil)
		}
		take(ins)
	}
}

// noteErr records how bot's last receive went and logs a new problem once.
func (h *Hub) noteErr(bot string, err error) {
	h.link.mu.Lock()
	was := h.link.errs[bot]
	if err == nil {
		delete(h.link.errs, bot)
	} else {
		h.link.errs[bot] = err
	}
	h.link.mu.Unlock()
	if err != nil && (was == nil || was.Error() != err.Error()) && h.Log != nil {
		h.Log("connect " + bot + " receive: " + err.Error())
	}
}

// refused reports a connector whose app does not take its bot's token: it is off, so nothing is sent
// or queued for it until the token is replaced.
func (h *Hub) refused(c Connector) bool {
	h.link.mu.Lock()
	defer h.link.mu.Unlock()
	return isRefused(h.link.errs[botOf(c)])
}

// Problem is why the running channel key is not working, "" when it is: its bot's last receive
// failed, or the bot cannot read the channel.
func (h *Hub) Problem(key string) string {
	h.link.mu.Lock()
	defer h.link.mu.Unlock()
	for src := range h.link.run {
		var chs []Channel
		switch b := src.(type) {
		case *Telegram:
			chs = b.Channels
		case *Slack:
			chs = b.Channels
		case *Discord:
			chs = b.Channels
		}
		i := slices.IndexFunc(chs, func(c Channel) bool { return c.Key() == key })
		if i < 0 {
			continue
		}
		if err := h.link.errs[chs[i].BotKey()]; err != nil {
			return err.Error()
		}
		if d, ok := src.(interface{ Deaf() map[string]string }); ok {
			return d.Deaf()[chs[i].ID]
		}
	}
	return ""
}

// BotProblem is why the running bot is not working, "" when it is.
func (h *Hub) BotProblem(bot string) string {
	h.link.mu.Lock()
	defer h.link.mu.Unlock()
	if err := h.link.errs[bot]; err != nil {
		return err.Error()
	}
	return ""
}
