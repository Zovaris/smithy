package config

// Doc is the user's settings file in memory, for a change that reads several keys and writes them
// at once. Its numbers keep the digits they were written with.
type Doc struct{ m map[string]any }

// User reads the user's settings file (never a repo's) as a Doc.
func User() (Doc, error) {
	m, err := loadExact(UserFile())
	return Doc{m}, err
}

// Get is key's value as text (a list or object as JSON), "" when it is unset.
func (d Doc) Get(key string) string {
	if v, ok := lookup(d.m, key); ok {
		return str(v)
	}
	return ""
}

// Set sets key to v, a value JSON can hold.
func (d Doc) Set(key string, v any) { put(d.m, key, v) }

// Unset removes key.
func (d Doc) Unset(key string) { drop(d.m, key) }

// Update runs f on the user's settings under the file's lock and saves what it changed. Nothing is
// written when f fails, so f can refuse a change made against settings that are no longer there.
func Update(f func(Doc) error) error {
	file, err := target(UserFile())
	if err != nil {
		return err
	}
	return withLock(file, func() error {
		m, err := loadExact(file)
		if err != nil {
			return err
		}
		if err := f(Doc{m}); err != nil {
			return err
		}
		return writeJSON(file, m)
	})
}
