package store

const (
	Suggested = "suggested"
	Accepted  = "accepted"
	Declined  = "declined"
)

// Pair is a (model, role) pair and how many successful runs it has.
type Pair struct {
	Model string `json:"model"`
	Role  string `json:"role"`
	OK    int    `json:"ok"`
}

// RecordUse logs one finished run of model for role.
func (s *Store) RecordUse(model, role string, ok bool) error {
	n := 0
	if ok {
		n = 1
	}
	_, err := s.db.Exec(`INSERT INTO model_uses (time, model, role, ok) VALUES (?, ?, ?, ?)`, now(), model, role, n)
	return err
}

// Uses are the pairs with at least min successful runs and no suggestion state yet, most runs first.
func (s *Store) Uses(min int) ([]Pair, error) {
	rows, err := s.db.Query(`SELECT u.model, u.role, SUM(u.ok) AS n FROM model_uses u
		LEFT JOIN model_suggestions g ON g.model = u.model AND g.role = u.role
		WHERE g.model IS NULL GROUP BY u.model, u.role HAVING n >= ? ORDER BY n DESC, u.model, u.role`, min)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Pair
	for rows.Next() {
		var p Pair
		if err := rows.Scan(&p.Model, &p.Role, &p.OK); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetSuggestion records where a pair stands (Suggested, Accepted or Declined).
func (s *Store) SetSuggestion(model, role, state string) error {
	_, err := s.db.Exec(`INSERT INTO model_suggestions (model, role, state) VALUES (?, ?, ?)
		ON CONFLICT(model, role) DO UPDATE SET state = excluded.state`, model, role, state)
	return err
}

// Suggestions are the pairs in state, with their successful runs.
func (s *Store) Suggestions(state string) ([]Pair, error) {
	rows, err := s.db.Query(`SELECT g.model, g.role, COALESCE((SELECT SUM(ok) FROM model_uses u WHERE u.model = g.model AND u.role = g.role), 0)
		FROM model_suggestions g WHERE g.state = ? ORDER BY g.model, g.role`, state)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Pair
	for rows.Next() {
		var p Pair
		if err := rows.Scan(&p.Model, &p.Role, &p.OK); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
