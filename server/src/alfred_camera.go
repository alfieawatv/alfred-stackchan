package ai

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// alfred v1.4.0: Home Assistant camera access.
//
// GET /alfred/camera/snapshot.jpg  -> latest StackChan camera JPEG
// GET /alfred/camera/stream        -> MJPEG (multipart/x-mixed-replace) live stream
//
// Both are open on LAN port 12800, exactly like /alfred/health and /alfred/say,
// so Home Assistant's Generic Camera integration works with zero auth setup.
//
// Viewer-aware streaming: the StackChan only pushes continuous frames while at
// least one MJPEG viewer is connected. The first viewer (0 -> 1) makes the
// server send {"type":"camera_stream","enabled":true,"fps":3}; the last viewer
// leaving (1 -> 0) sends {"type":"camera_stream","enabled":false}.

const (
	cameraStreamFPS        = 3
	cameraSnapshotFresh    = 2 * time.Second
	cameraSnapshotWait     = 3 * time.Second
	cameraStreamKeepalive  = 10 * time.Second
	mjpegBoundary          = "frame"
)

type cameraHub struct {
	mu      sync.Mutex
	subs    map[chan []byte]struct{}
	viewers int
	last    []byte
	lastAt  time.Time
}

func newCameraHub() *cameraHub {
	return &cameraHub{subs: make(map[chan []byte]struct{})}
}

var defaultCameraHub = newCameraHub()

// cameraStreamNotifier is swapped in unit tests to observe enable/disable events.
var cameraStreamNotifier = sendCameraStreamCommand

func sendCameraStreamCommand(enabled bool, fps int) {
	msg := map[string]any{"type": "camera_stream", "enabled": enabled}
	if enabled {
		msg["fps"] = fps
	}
	broadcastJSONToDevices(msg)
}

// Publish decodes a base64 JPEG from the StackChan and fans it out to viewers.
func (h *cameraHub) Publish(b64 string, now time.Time) {
	jpg, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(jpg) < 4 {
		return
	}
	h.mu.Lock()
	h.last = jpg
	h.lastAt = now
	subs := make([]chan []byte, 0, len(h.subs))
	for ch := range h.subs {
		subs = append(subs, ch)
	}
	h.mu.Unlock()
	for _, ch := range subs {
		// Latest-frame-wins: if a slow viewer still has an unread frame, replace it.
		select {
		case ch <- jpg:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- jpg:
			default:
			}
		}
	}
}

func (h *cameraHub) Subscribe() chan []byte {
	ch := make(chan []byte, 1)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.viewers++
	first := h.viewers == 1
	last := h.last
	h.mu.Unlock()
	if len(last) > 0 {
		ch <- last
	}
	if first {
		cameraStreamNotifier(true, cameraStreamFPS)
	}
	return ch
}

func (h *cameraHub) Unsubscribe(ch chan []byte) {
	h.mu.Lock()
	if _, ok := h.subs[ch]; !ok {
		h.mu.Unlock()
		return
	}
	delete(h.subs, ch)
	h.viewers--
	none := h.viewers == 0
	h.mu.Unlock()
	if none {
		cameraStreamNotifier(false, 0)
	}
}

func (h *cameraHub) Viewers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.viewers
}

// ResyncCameraStream re-sends the current streaming state to a (re)connected device.
func ResyncCameraStream() {
	if defaultCameraHub.Viewers() > 0 {
		cameraStreamNotifier(true, cameraStreamFPS)
	}
}

func decodeFrame(f VisionFrame) ([]byte, bool) {
	jpg, err := base64.StdEncoding.DecodeString(f.Base64Data)
	if err != nil || len(jpg) < 4 {
		return nil, false
	}
	return jpg, true
}

// snapshotJPEG returns a JPEG for the snapshot endpoint.
func snapshotJPEG(now time.Time) ([]byte, bool) {
	session := anyActiveSession()
	deviceID := ""
	if session != nil {
		deviceID = session.deviceID
	}
	if f, ok := defaultVisionCache.Latest(deviceID, cameraSnapshotFresh, now); ok {
		if jpg, ok2 := decodeFrame(f); ok2 {
			return jpg, true
		}
	}
	if session != nil {
		_ = session.sendJSON(map[string]any{"type": "vision_request"})
		if f, ok := defaultVisionCache.WaitNext(deviceID, cameraSnapshotWait); ok {
			if jpg, ok2 := decodeFrame(f); ok2 {
				return jpg, true
			}
		}
	}
	if f, ok := defaultVisionCache.Latest(deviceID, 0, time.Now()); ok {
		if jpg, ok2 := decodeFrame(f); ok2 {
			return jpg, true
		}
	}
	return nil, false
}

// HandleCameraSnapshot serves GET /alfred/camera/snapshot.jpg
func HandleCameraSnapshot(w http.ResponseWriter, r *http.Request) {
	jpg, ok := snapshotJPEG(time.Now())
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"no camera frame available (StackChan not connected?)"}`))
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(jpg)))
	_, _ = w.Write(jpg)
}

func writeMJPEGPart(w http.ResponseWriter, jpg []byte) error {
	if _, err := fmt.Fprintf(w, "--%s\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", mjpegBoundary, len(jpg)); err != nil {
		return err
	}
	if _, err := w.Write(jpg); err != nil {
		return err
	}
	_, err := w.Write([]byte("\r\n"))
	return err
}

// streamMJPEG writes frames until ctx is cancelled or the client goes away.
func streamMJPEG(ctx context.Context, w http.ResponseWriter, flush func()) {
	ch := defaultCameraHub.Subscribe()
	defer defaultCameraHub.Unsubscribe(ch)

	keepalive := time.NewTicker(cameraStreamKeepalive)
	defer keepalive.Stop()
	var lastSent []byte
	for {
		select {
		case <-ctx.Done():
			return
		case jpg := <-ch:
			if err := writeMJPEGPart(w, jpg); err != nil {
				return
			}
			lastSent = jpg
			flush()
		case <-keepalive.C:
			// Re-send the last frame so idle proxies/browsers keep the connection alive.
			if lastSent != nil {
				if err := writeMJPEGPart(w, lastSent); err != nil {
					return
				}
				flush()
			}
		}
	}
}

// HandleCameraStream serves GET /alfred/camera/stream (MJPEG).
func HandleCameraStream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary="+mjpegBoundary)
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Connection", "close")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	flush := func() { _ = rc.Flush() }
	flush()
	streamMJPEG(r.Context(), w, flush)
}
