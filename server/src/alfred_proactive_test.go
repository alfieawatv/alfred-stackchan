package ai

import (
	"strings"
	"testing"
	"time"
)

func TestQuietHoursAndCooldown(t *testing.T) {
	loc := time.UTC

	// Midnight-wrapping quiet hours: 23:00 - 07:00
	t2330 := time.Date(2026, 12, 24, 23, 30, 0, 0, loc)
	t0300 := time.Date(2026, 12, 25, 3, 0, 0, 0, loc)
	t0700 := time.Date(2026, 12, 25, 7, 0, 0, 0, loc)
	t1400 := time.Date(2026, 12, 25, 14, 0, 0, 0, loc)

	if !isQuietHour(t2330, "23:00", "07:00") {
		t.Fatalf("23:30 should be in quiet hours 23:00-07:00")
	}
	if !isQuietHour(t0300, "23:00", "07:00") {
		t.Fatalf("03:00 should be in quiet hours 23:00-07:00")
	}
	if isQuietHour(t0700, "23:00", "07:00") {
		t.Fatalf("07:00 should be outside quiet hours 23:00-07:00")
	}
	if isQuietHour(t1400, "23:00", "07:00") {
		t.Fatalf("14:00 should be outside quiet hours 23:00-07:00")
	}

	// Same-day quiet hours: 01:00 - 06:00
	if !isQuietHour(t0300, "01:00", "06:00") {
		t.Fatalf("03:00 should be in quiet hours 01:00-06:00")
	}
	if isQuietHour(t2330, "01:00", "06:00") {
		t.Fatalf("23:30 should be outside quiet hours 01:00-06:00")
	}

	// Guard cooldown behavior
	guard := &DeskArrivalGuard{}
	cd := 15 * time.Minute

	// Blocked during quiet hours
	ok, reason := guard.Allow(t2330, cd, "23:00", "07:00", false)
	if ok || !strings.Contains(reason, "quiet hours") {
		t.Fatalf("expected quiet hours block, got ok=%v reason=%q", ok, reason)
	}

	// Allowed at 14:00
	ok, reason = guard.Allow(t1400, cd, "23:00", "07:00", false)
	if !ok || reason != "" {
		t.Fatalf("expected first arrival allowed, got ok=%v reason=%q", ok, reason)
	}

	// Blocked 5 minutes later by 15m cooldown
	ok, reason = guard.Allow(t1400.Add(5*time.Minute), cd, "23:00", "07:00", false)
	if ok || !strings.Contains(reason, "cooldown") {
		t.Fatalf("expected cooldown block, got ok=%v reason=%q", ok, reason)
	}

	// Force bypasses cooldown
	ok, _ = guard.Allow(t1400.Add(6*time.Minute), cd, "23:00", "07:00", true)
	if !ok {
		t.Fatalf("expected force=true to bypass cooldown")
	}

	// Allowed again after 16 minutes
	ok, reason = guard.Allow(t1400.Add(22*time.Minute), cd, "23:00", "07:00", false)
	if !ok || reason != "" {
		t.Fatalf("expected arrival allowed after cooldown elapsed, got ok=%v reason=%q", ok, reason)
	}
}

func TestAlfredEmoteDue(t *testing.T) {
	if alfredEmoteDue("Good evening Alfie", "Good evening Alfie, shall I") {
		t.Fatalf("should not trigger before sentence terminator")
	}
	if !alfredEmoteDue("Good evening Alfie", "Good evening Alfie.") {
		t.Fatalf("should trigger on first sentence terminator")
	}
	if alfredEmoteDue("Good evening Alfie.", "Good evening Alfie. Lights on?") {
		t.Fatalf("should not trigger again on second sentence")
	}
}
