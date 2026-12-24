package ai

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMemoryStoreCRUDAndPersistence(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "alfred_memory.json")
	store := NewMemoryStore(path)

	if got := store.BuildPromptSection(); got != "" {
		t.Fatalf("expected empty prompt section, got %q", got)
	}

	res, err := store.Remember("routine", "Alfie prefers warm desk lighting after 6pm")
	if err != nil || !strings.Contains(res, "saved note #0") {
		t.Fatalf("unexpected remember result: %q, err=%v", res, err)
	}

	// Duplicate detection
	dup, err := store.Remember("routine", "alfie prefers warm desk lighting after 6pm")
	if err != nil || dup != "already noted" {
		t.Fatalf("expected duplicate rejection, got %q, err=%v", dup, err)
	}

	_, _ = store.Remember("project", "Building Got to Go UK public toilet finder app")

	// Reload from disk via a fresh MemoryStore instance
	reloaded := NewMemoryStore(path)
	notes := reloaded.List()
	if len(notes) != 2 {
		t.Fatalf("expected 2 persisted notes, got %d", len(notes))
	}
	prompt := reloaded.BuildPromptSection()
	if !strings.Contains(prompt, "[0] (routine,") || !strings.Contains(prompt, "[1] (project,") {
		t.Fatalf("prompt missing indexed notes:\n%s", prompt)
	}

	// Forget index 0
	fres, err := reloaded.Forget(0)
	if err != nil || !strings.Contains(fres, "forgotten:") {
		t.Fatalf("unexpected forget result: %q, err=%v", fres, err)
	}
	if len(reloaded.List()) != 1 {
		t.Fatalf("expected 1 note after forget, got %d", len(reloaded.List()))
	}

	// Invalid index
	bad, _ := reloaded.Forget(99)
	if !strings.HasPrefix(bad, "error:") {
		t.Fatalf("expected error for invalid index, got %q", bad)
	}
}
