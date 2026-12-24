package ai

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const defaultMemoryPath = "/data/alfred_memory.json"
const maxMemoryNotes = 200

type MemoryNote struct {
	Time     string `json:"time"`
	Category string `json:"category"`
	Content  string `json:"content"`
}

type MemoryFile struct {
	Notes []MemoryNote `json:"notes"`
}

type MemoryStore struct {
	path string
	mu   sync.Mutex
}

func NewMemoryStore(path string) *MemoryStore {
	if strings.TrimSpace(path) == "" {
		path = defaultMemoryPath
	}
	return &MemoryStore{path: path}
}

var defaultMemStore = NewMemoryStore(os.Getenv("ALFRED_MEMORY_PATH"))

func (ms *MemoryStore) readUnlocked() MemoryFile {
	var m MemoryFile
	raw, err := os.ReadFile(ms.path)
	if err != nil {
		return m
	}
	_ = json.Unmarshal(raw, &m)
	return m
}

func (ms *MemoryStore) writeUnlocked(m MemoryFile) error {
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(ms.path), 0755); err != nil {
		return err
	}
	return os.WriteFile(ms.path, out, 0644)
}

func (ms *MemoryStore) Remember(category, content string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "error: content required", nil
	}
	category = strings.TrimSpace(category)
	if category == "" {
		category = "general"
	}

	ms.mu.Lock()
	defer ms.mu.Unlock()
	mem := ms.readUnlocked()
	for _, existing := range mem.Notes {
		if strings.EqualFold(strings.TrimSpace(existing.Content), content) {
			return "already noted", nil
		}
	}
	mem.Notes = append(mem.Notes, MemoryNote{
		Time:     time.Now().UTC().Format(time.RFC3339),
		Category: category,
		Content:  content,
	})
	if len(mem.Notes) > maxMemoryNotes {
		mem.Notes = mem.Notes[len(mem.Notes)-maxMemoryNotes:]
	}
	if err := ms.writeUnlocked(mem); err != nil {
		return "error: " + err.Error(), nil
	}
	return fmt.Sprintf("saved note #%d (%s)", len(mem.Notes)-1, category), nil
}

func (ms *MemoryStore) Forget(index int) (string, error) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	mem := ms.readUnlocked()
	if index < 0 || index >= len(mem.Notes) {
		return "error: invalid index", nil
	}
	removed := mem.Notes[index].Content
	mem.Notes = append(mem.Notes[:index], mem.Notes[index+1:]...)
	if err := ms.writeUnlocked(mem); err != nil {
		return "error: " + err.Error(), nil
	}
	return fmt.Sprintf("forgotten: %s", removed), nil
}

func (ms *MemoryStore) List() []MemoryNote {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	mem := ms.readUnlocked()
	cp := make([]MemoryNote, len(mem.Notes))
	copy(cp, mem.Notes)
	return cp
}

func (ms *MemoryStore) BuildPromptSection() string {
	notes := ms.List()
	if len(notes) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n=== ALFRED'S NOTES ABOUT ALFIE ===\n")
	b.WriteString("Facts, routines, and preferences you remembered from earlier conversations. Use them naturally to make educated guesses without sounding intrusive. Use 'forget_fact' by index if Alfie says something is outdated.\n\n")
	for i, n := range notes {
		date := n.Time
		if len(date) >= 10 {
			date = date[:10]
		}
		fmt.Fprintf(&b, "[%d] (%s, %s) %s\n", i, n.Category, date, n.Content)
	}
	b.WriteString("=== END NOTES ===")
	return b.String()
}

func rememberFactTool(args map[string]any) (string, error) {
	content, _ := args["content"].(string)
	category, _ := args["category"].(string)
	return defaultMemStore.Remember(category, content)
}

func forgetFactTool(args map[string]any) (string, error) {
	idxF, ok := args["index"].(float64)
	if !ok {
		return "error: index required", nil
	}
	return defaultMemStore.Forget(int(idxF))
}

func listMemoriesTool(_ map[string]any) (string, error) {
	notes := defaultMemStore.List()
	if len(notes) == 0 {
		return "No saved memories yet.", nil
	}
	var b strings.Builder
	for i, n := range notes {
		fmt.Fprintf(&b, "[%d] (%s) %s\n", i, n.Category, n.Content)
	}
	return b.String(), nil
}

func buildMemoryPromptSection() string {
	return defaultMemStore.BuildPromptSection()
}
