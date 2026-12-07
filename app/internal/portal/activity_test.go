package portal

import (
	"fmt"
	"testing"
)

func TestActivityLogKeepsNewestEntries(t *testing.T) {
	log := NewActivityLog(3)
	for i, action := range []string{"listed", "viewed", "uploaded", "deleted", "downloaded"} {
		log.Add("allowed", action, fmt.Sprintf("target-%d", i))
	}

	if got := log.Len(); got != 3 {
		t.Fatalf("Len() = %d, want 3", got)
	}

	entries := log.Recent()
	want := []string{"downloaded", "deleted", "uploaded"}
	if len(entries) != len(want) {
		t.Fatalf("Recent() returned %d entries, want %d", len(entries), len(want))
	}
	for i, action := range want {
		if entries[i].Action != action {
			t.Errorf("Recent()[%d].Action = %q, want %q", i, entries[i].Action, action)
		}
	}
	if entries[0].Target != "target-4" {
		t.Errorf("newest target = %q, want target-4", entries[0].Target)
	}
}

func TestActivityLogReset(t *testing.T) {
	log := NewActivityLog(20)
	log.Add("allowed", "listed", "2 files")
	if log.Len() != 1 {
		t.Fatalf("Len() = %d, want 1", log.Len())
	}
	log.Reset()
	if log.Len() != 0 {
		t.Fatalf("Len() after Reset = %d, want 0", log.Len())
	}
	if len(log.Recent()) != 0 {
		t.Fatalf("Recent() after Reset = %d entries, want 0", len(log.Recent()))
	}
}

func TestActivityLogDefaultSize(t *testing.T) {
	log := NewActivityLog(0)
	for i := 0; i < 25; i++ {
		log.Add("allowed", "listed", fmt.Sprintf("%d", i))
	}
	if got := log.Len(); got != 20 {
		t.Fatalf("Len() = %d, want the default 20", got)
	}
}
