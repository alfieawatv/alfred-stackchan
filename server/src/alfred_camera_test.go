package ai

import (
	"bufio"
	"context"
	"encoding/base64"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

var testJPEG = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46, 0x00, 0xFF, 0xD9}

func resetVisionCacheForTest() {
	defaultVisionCache.mu.Lock()
	defaultVisionCache.frames = make(map[string]VisionFrame)
	defaultVisionCache.waiters = make(map[string][]chan VisionFrame)
	defaultVisionCache.mu.Unlock()
}

func TestCameraSnapshotFreshFrame(t *testing.T) {
	resetVisionCacheForTest()
	defaultVisionCache.Put("cam-test", "image/jpeg", base64.StdEncoding.EncodeToString(testJPEG), time.Now())

	rec := httptest.NewRecorder()
	HandleCameraSnapshot(rec, httptest.NewRequest(http.MethodGet, "/alfred/camera/snapshot.jpg", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("expected image/jpeg, got %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control no-store, got %q", cc)
	}
	if rec.Body.String() != string(testJPEG) {
		t.Fatalf("snapshot bytes differ from cached frame")
	}
}

func TestCameraSnapshotStaleFallsBackAndUnavailable(t *testing.T) {
	resetVisionCacheForTest()
	// No robot connected and no frame at all -> 503
	rec := httptest.NewRecorder()
	HandleCameraSnapshot(rec, httptest.NewRequest(http.MethodGet, "/alfred/camera/snapshot.jpg", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 with no frame, got %d", rec.Code)
	}
	// Stale cached frame (>2s) with no robot connected -> fall back to it
	defaultVisionCache.Put("cam-test", "image/jpeg", base64.StdEncoding.EncodeToString(testJPEG), time.Now().Add(-30*time.Second))
	rec = httptest.NewRecorder()
	start := time.Now()
	HandleCameraSnapshot(rec, httptest.NewRequest(http.MethodGet, "/alfred/camera/snapshot.jpg", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != string(testJPEG) {
		t.Fatalf("expected stale fallback 200, got %d", rec.Code)
	}
	if time.Since(start) > 1500*time.Millisecond {
		t.Fatalf("stale fallback should not wait for a fresh frame when no robot is connected")
	}
}

func TestCameraStreamMJPEGAndViewerAwareStreaming(t *testing.T) {
	resetVisionCacheForTest()
	defaultCameraHub = newCameraHub()

	var mu sync.Mutex
	var events []bool
	prev := cameraStreamNotifier
	cameraStreamNotifier = func(enabled bool, fps int) {
		if enabled && fps != 3 {
			t.Errorf("expected fps 3 on enable, got %d", fps)
		}
		mu.Lock()
		events = append(events, enabled)
		mu.Unlock()
	}
	defer func() { cameraStreamNotifier = prev }()

	srv := httptest.NewServer(http.HandlerFunc(HandleCameraStream))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("stream request failed: %v", err)
	}
	mt, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/x-mixed-replace" || params["boundary"] != "frame" {
		t.Fatalf("unexpected content type %q", resp.Header.Get("Content-Type"))
	}

	// viewer 0 -> 1 enables streaming on the StackChan
	deadline := time.Now().Add(2 * time.Second)
	for defaultCameraHub.Viewers() != 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if len(events) != 1 || events[0] != true {
		mu.Unlock()
		t.Fatalf("expected camera_stream enable on first viewer, got %v", events)
	}
	mu.Unlock()

	// second viewer shares the hub without re-enabling
	ctx2, cancel2 := context.WithCancel(context.Background())
	req2, _ := http.NewRequestWithContext(ctx2, http.MethodGet, srv.URL, nil)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("second stream request failed: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for defaultCameraHub.Viewers() != 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if defaultCameraHub.Viewers() != 2 {
		t.Fatalf("expected 2 viewers, got %d", defaultCameraHub.Viewers())
	}

	defaultCameraHub.Publish(base64.StdEncoding.EncodeToString(testJPEG), time.Now())

	for i, rp := range []*http.Response{resp, resp2} {
		mr := multipart.NewReader(bufio.NewReader(rp.Body), "frame")
		part, err := mr.NextPart()
		if err != nil {
			t.Fatalf("viewer %d: no MJPEG part: %v", i, err)
		}
		if pct := part.Header.Get("Content-Type"); !strings.HasPrefix(pct, "image/jpeg") {
			t.Fatalf("viewer %d: part content type %q", i, pct)
		}
		buf := make([]byte, 64)
		n, _ := part.Read(buf)
		if string(buf[:n]) != string(testJPEG) {
			t.Fatalf("viewer %d: frame bytes differ", i)
		}
	}

	// first viewer disconnects: still one viewer, must NOT disable
	cancel2()
	resp2.Body.Close()
	deadline = time.Now().Add(2 * time.Second)
	for defaultCameraHub.Viewers() != 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if defaultCameraHub.Viewers() != 1 {
		t.Fatalf("expected 1 viewer after one disconnect, got %d", defaultCameraHub.Viewers())
	}
	mu.Lock()
	if len(events) != 1 {
		mu.Unlock()
		t.Fatalf("streaming must stay enabled while a viewer remains, events=%v", events)
	}
	mu.Unlock()

	// last viewer disconnects (1 -> 0): disable streaming
	cancel()
	resp.Body.Close()
	deadline = time.Now().Add(2 * time.Second)
	for defaultCameraHub.Viewers() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if defaultCameraHub.Viewers() != 0 {
		t.Fatalf("expected 0 viewers after disconnect, got %d", defaultCameraHub.Viewers())
	}
	if len(events) != 2 || events[1] != false {
		t.Fatalf("expected camera_stream disable after last viewer left, events=%v", events)
	}
}
