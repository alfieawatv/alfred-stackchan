package ai

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
)

const defaultFacesDir = "/data/faces"

type EnrolledFace struct {
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	File       string `json:"file"`
	EnrolledAt string `json:"enrolled_at"`
}

type FaceIndex struct {
	Faces []EnrolledFace `json:"faces"`
}

type FaceStore struct {
	dir string
	mu  sync.Mutex
}

func NewFaceStore(dir string) *FaceStore {
	if strings.TrimSpace(dir) == "" {
		dir = defaultFacesDir
	}
	return &FaceStore{dir: dir}
}

var defaultFaceStore = NewFaceStore(os.Getenv("ALFRED_FACES_DIR"))

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func faceSlug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugRe.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	if s == "" {
		s = "person"
	}
	return s
}

func (fs *FaceStore) indexPath() string {
	return filepath.Join(fs.dir, "index.json")
}

func (fs *FaceStore) readUnlocked() FaceIndex {
	var idx FaceIndex
	raw, err := os.ReadFile(fs.indexPath())
	if err != nil {
		return idx
	}
	_ = json.Unmarshal(raw, &idx)
	return idx
}

func (fs *FaceStore) writeUnlocked(idx FaceIndex) error {
	if err := os.MkdirAll(fs.dir, 0755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(fs.indexPath(), raw, 0644)
}

func (fs *FaceStore) Enroll(name string, jpegBytes []byte) (EnrolledFace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return EnrolledFace{}, fmt.Errorf("name required")
	}
	if len(jpegBytes) == 0 {
		return EnrolledFace{}, fmt.Errorf("empty image")
	}
	slug := faceSlug(name)
	fileName := slug + ".jpg"

	fs.mu.Lock()
	defer fs.mu.Unlock()
	if err := os.MkdirAll(fs.dir, 0755); err != nil {
		return EnrolledFace{}, err
	}
	if err := os.WriteFile(filepath.Join(fs.dir, fileName), jpegBytes, 0644); err != nil {
		return EnrolledFace{}, err
	}
	idx := fs.readUnlocked()
	entry := EnrolledFace{
		Name:       name,
		Slug:       slug,
		File:       fileName,
		EnrolledAt: time.Now().UTC().Format(time.RFC3339),
	}
	updated := false
	for i := range idx.Faces {
		if idx.Faces[i].Slug == slug {
			idx.Faces[i] = entry
			updated = true
			break
		}
	}
	if !updated {
		idx.Faces = append(idx.Faces, entry)
	}
	if err := fs.writeUnlocked(idx); err != nil {
		return EnrolledFace{}, err
	}
	return entry, nil
}

func (fs *FaceStore) List() []EnrolledFace {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	idx := fs.readUnlocked()
	cp := make([]EnrolledFace, len(idx.Faces))
	copy(cp, idx.Faces)
	return cp
}

func (fs *FaceStore) Forget(name string) (bool, error) {
	slug := faceSlug(name)
	fs.mu.Lock()
	defer fs.mu.Unlock()
	idx := fs.readUnlocked()
	found := false
	kept := make([]EnrolledFace, 0, len(idx.Faces))
	for _, f := range idx.Faces {
		if f.Slug == slug || strings.EqualFold(f.Name, strings.TrimSpace(name)) {
			found = true
			_ = os.Remove(filepath.Join(fs.dir, f.File))
			continue
		}
		kept = append(kept, f)
	}
	if !found {
		return false, nil
	}
	idx.Faces = kept
	return true, fs.writeUnlocked(idx)
}

func (fs *FaceStore) ReadPhotoBase64(f EnrolledFace) (string, error) {
	raw, err := os.ReadFile(filepath.Join(fs.dir, f.File))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

type FaceMatchResult struct {
	MatchedName string `json:"matched_name"`
	Confidence  string `json:"confidence"`
	IsSir       bool   `json:"is_sir"`
}

func isSirName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return n == "alfie" || n == "alfie watts" || n == "sir"
}

func grabFreshStackChanFrame() (VisionFrame, bool) {
	session := anyActiveSession()
	deviceID := ""
	if session != nil {
		deviceID = session.deviceID
		if f, ok := defaultVisionCache.Latest(deviceID, 3*time.Second, time.Now()); ok {
			return f, true
		}
		_ = session.sendJSON(map[string]any{"type": "vision_request"})
		if f, ok := defaultVisionCache.WaitNext(deviceID, 2500*time.Millisecond); ok {
			return f, true
		}
	}
	return defaultVisionCache.Latest(deviceID, 12*time.Second, time.Now())
}

func identifyFromFrame(liveB64, mimeType string) (FaceMatchResult, error) {
	faces := defaultFaceStore.List()
	if len(faces) == 0 {
		return FaceMatchResult{MatchedName: "unknown", Confidence: "none"}, nil
	}
	apiKey := g.Cfg().MustGet(gctx.New(), "ai.gemini_api_key", "").String()
	if apiKey == "" {
		return FaceMatchResult{}, fmt.Errorf("gemini_api_key not configured")
	}

	parts := []map[string]any{
		{"text": "Compare the LIVE camera photo below against the ENROLLED reference photos. Reply ONLY with valid JSON: {\"matched_name\":\"<exact enrolled name or unknown>\",\"confidence\":\"high|medium|low\"}. If no face matches confidently, use \"unknown\"."},
		{"text": "LIVE CAMERA PHOTO:"},
		{"inlineData": map[string]any{"mimeType": mimeType, "data": liveB64}},
	}
	for _, f := range faces {
		b64, err := defaultFaceStore.ReadPhotoBase64(f)
		if err != nil {
			continue
		}
		parts = append(parts,
			map[string]any{"text": "ENROLLED PERSON: " + f.Name},
			map[string]any{"inlineData": map[string]any{"mimeType": "image/jpeg", "data": b64}},
		)
	}

	body := map[string]any{
		"contents": []map[string]any{{"parts": parts}},
		"generationConfig": map[string]any{
			"temperature":      0.1,
			"maxOutputTokens":  100,
			"responseMimeType": "application/json",
			"thinkingConfig":   map[string]any{"thinkingBudget": 0},
		},
	}
	raw, _ := json.Marshal(body)
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash:generateContent?key=%s", apiKey)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return FaceMatchResult{}, err
	}
	defer resp.Body.Close()
	respRaw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return FaceMatchResult{}, fmt.Errorf("faceid http %d", resp.StatusCode)
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respRaw, &parsed); err != nil || len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return FaceMatchResult{MatchedName: "unknown", Confidence: "low"}, nil
	}
	var match FaceMatchResult
	_ = json.Unmarshal([]byte(strings.TrimSpace(parsed.Candidates[0].Content.Parts[0].Text)), &match)
	if match.MatchedName == "" {
		match.MatchedName = "unknown"
	}
	match.IsSir = isSirName(match.MatchedName)
	return match, nil
}

func enrollFaceTool(args map[string]any) (string, error) {
	name, _ := args["name"].(string)
	if strings.TrimSpace(name) == "" {
		return "error: name required", nil
	}
	frame, ok := grabFreshStackChanFrame()
	if !ok {
		return "Could not capture a camera frame from StackChan right now. Make sure StackChan is connected and facing the person.", nil
	}
	jpgBytes, err := base64.StdEncoding.DecodeString(frame.Base64Data)
	if err != nil {
		return "error decoding camera frame", nil
	}
	entry, err := defaultFaceStore.Enroll(name, jpgBytes)
	if err != nil {
		return "error saving face: " + err.Error(), nil
	}
	if isSirName(entry.Name) {
		return "Enrolled face for Alfie (Sir). Confirm warmly: 'I've memorised your face, Sir.'", nil
	}
	return fmt.Sprintf("Enrolled face for %s. Confirm warmly: 'I'll remember %s, Sir.'", entry.Name, entry.Name), nil
}

func listEnrolledFacesTool(_ map[string]any) (string, error) {
	faces := defaultFaceStore.List()
	if len(faces) == 0 {
		return "No faces are enrolled yet.", nil
	}
	var names []string
	for _, f := range faces {
		names = append(names, f.Name)
	}
	return "Enrolled faces: " + strings.Join(names, ", "), nil
}

func forgetFaceTool(args map[string]any) (string, error) {
	name, _ := args["name"].(string)
	if strings.TrimSpace(name) == "" {
		return "error: name required", nil
	}
	removed, err := defaultFaceStore.Forget(name)
	if err != nil {
		return "error: " + err.Error(), nil
	}
	if !removed {
		return fmt.Sprintf("No enrolled face found for %s.", name), nil
	}
	return fmt.Sprintf("Forgotten enrolled face for %s.", name), nil
}

func identifyPersonTool(_ map[string]any) (string, error) {
	frame, ok := grabFreshStackChanFrame()
	if !ok {
		return "No camera frame available right now.", nil
	}
	res, err := identifyFromFrame(frame.Base64Data, frame.MimeType)
	if err != nil {
		return "error identifying person: " + err.Error(), nil
	}
	out, _ := json.Marshal(res)
	return string(out), nil
}
