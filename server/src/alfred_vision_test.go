package ai

import (
	"strings"
	"testing"
	"time"
)

func TestVisionCacheStoreFreshnessAndWaiter(t *testing.T) {
	vc := NewVisionCache()
	now := time.Now()

	if _, ok := vc.Latest("dev1", 5*time.Second, now); ok {
		t.Fatalf("expected empty cache initially")
	}

	// Put a frame and verify Latest respects maxAge
	vc.Put("dev1", "image/jpeg", "AAAA", now.Add(-10*time.Second))
	if _, ok := vc.Latest("dev1", 5*time.Second, now); ok {
		t.Fatalf("expected stale frame to be rejected")
	}
	f, ok := vc.Latest("dev1", 30*time.Second, now)
	if !ok || f.Base64Data != "AAAA" {
		t.Fatalf("expected cached frame AAAA, got ok=%v data=%q", ok, f.Base64Data)
	}

	// Test WaitNext receives newly pushed frame
	done := make(chan VisionFrame, 1)
	go func() {
		if wf, ok := vc.WaitNext("dev1", 2*time.Second); ok {
			done <- wf
		}
	}()
	time.Sleep(20 * time.Millisecond)
	vc.Put("dev1", "image/jpeg", "BBBB", time.Now())

	select {
	case wf := <-done:
		if wf.Base64Data != "BBBB" {
			t.Fatalf("expected waited frame BBBB, got %q", wf.Base64Data)
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("WaitNext did not receive pushed frame")
	}
}

func TestHandWaveGuardCooldownAndQuietHours(t *testing.T) {
	guard := &HandWaveGuard{}
	cd := 15 * time.Second
	loc := time.UTC

	tQuiet := time.Date(2026, 12, 24, 23, 15, 0, 0, loc)
	ok, reason := guard.Allow(tQuiet, cd, "23:00", "07:00", false)
	if ok || !strings.Contains(reason, "quiet hours") {
		t.Fatalf("expected quiet hours block, got ok=%v reason=%q", ok, reason)
	}

	tDay := time.Date(2026, 12, 24, 15, 0, 0, 0, loc)
	ok, reason = guard.Allow(tDay, cd, "23:00", "07:00", false)
	if !ok || reason != "" {
		t.Fatalf("expected first wave allowed, got ok=%v reason=%q", ok, reason)
	}

	ok, reason = guard.Allow(tDay.Add(5*time.Second), cd, "23:00", "07:00", false)
	if ok || !strings.Contains(reason, "cooldown") {
		t.Fatalf("expected wave cooldown block, got ok=%v reason=%q", ok, reason)
	}

	ok, reason = guard.Allow(tDay.Add(16*time.Second), cd, "23:00", "07:00", false)
	if !ok || reason != "" {
		t.Fatalf("expected wave allowed after cooldown, got ok=%v reason=%q", ok, reason)
	}
}
