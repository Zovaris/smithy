package config

import "testing"

func TestArchiveDays(t *testing.T) {
	for _, c := range []struct {
		in   string
		days int
		ok   bool
	}{
		{"", 0, true}, {"off", 0, true}, {"OFF", 0, true}, {"10d", 10, true}, {"30", 30, true}, {" 45d ", 45, true},
		{"0", 0, false}, {"-3d", 0, false}, {"x", 0, false}, {"1.5d", 0, false},
	} {
		d, err := ArchiveDays(c.in)
		if (err == nil) != c.ok || d != c.days {
			t.Errorf("ArchiveDays(%q) = %d, %v", c.in, d, err)
		}
	}
}

func TestNormalizeAutoArchive(t *testing.T) {
	for in, want := range map[string]string{"off": "off", "15": "15d", "30d": "30d", "OFF": "off"} {
		got, _, err := Normalize("sessions.auto_archive", in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, _, err := Normalize("sessions.auto_archive", "soon"); err == nil {
		t.Error("accepted soon")
	}
}
