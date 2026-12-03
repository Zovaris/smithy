//go:build harness

package chat

// sessIndex maps a session id to its position in chatView.sessions. It is valid while the slice it
// was built from (same first element, same length) is the one in use; sessionAt rebuilds it otherwise.
type sessIndex struct {
	ids  map[string]int
	base *chatSession
	n    int
}

func (x *sessIndex) matches(ss []chatSession) bool {
	if x == nil || x.n != len(ss) {
		return false
	}
	return len(ss) == 0 || x.base == &ss[0]
}

func (x *sessIndex) build(ss []chatSession) {
	x.ids = make(map[string]int, len(ss))
	for i := len(ss) - 1; i >= 0; i-- {
		x.ids[ss[i].id] = i
	}
	x.n, x.base = len(ss), nil
	if len(ss) > 0 {
		x.base = &ss[0]
	}
}

// added records the session just appended to ss, if the index was current before the append.
func (x *sessIndex) added(ss []chatSession) {
	if x == nil || x.ids == nil || x.n != len(ss)-1 {
		return
	}
	last := len(ss) - 1
	if _, ok := x.ids[ss[last].id]; !ok {
		x.ids[ss[last].id] = last
	}
	x.n, x.base = len(ss), &ss[0]
}

// sessionAt returns the index of the first session with id, or -1.
func (m *chatView) sessionAt(id string) int {
	if m.sidx == nil {
		m.sidx = &sessIndex{}
	}
	x := m.sidx
	if !x.matches(m.sessions) {
		x.build(m.sessions)
	}
	i, ok := x.ids[id]
	if ok && m.sessions[i].id == id {
		return i
	}
	if ok {
		x.build(m.sessions)
		if i, ok := x.ids[id]; ok {
			return i
		}
	}
	return -1
}
