package objectname

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	valid := []string{
		"notes.txt",
		"folder/report.pdf",
		"a..b.txt",
		"anggota-2026.csv",
		strings.Repeat("a", MaxBytes),
	}
	for _, name := range valid {
		if got, err := Validate(name); err != nil || got != name {
			t.Errorf("Validate(%q) = (%q, %v), want accepted", name, got, err)
		}
	}

	invalid := []string{
		"",
		"/etc/passwd",
		"../secret.txt",
		"folder/../secret.txt",
		"folder/..",
		`..\secret.txt`,
		`folder\file.txt`,
		"line\nbreak.txt",
		"tab\there.txt",
		"del\x7f.txt",
		strings.Repeat("a", MaxBytes+1),
	}
	for _, name := range invalid {
		if _, err := Validate(name); err == nil {
			t.Errorf("Validate(%q) accepted an unsafe name", name)
		}
	}
}
