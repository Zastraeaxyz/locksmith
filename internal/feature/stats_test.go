package feature

import (
	"strings"
	"testing"
	"time"

	cs "github.com/zastraeaxyz/chastisafe-go"
)

func statsTestNow() time.Time {
	return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
}

func TestLockStatsTotalsPastAndActive(t *testing.T) {
	now := statsTestNow()
	active := []cs.LoadedLock{
		{LockName: "Running", LoadTime: cs.Time{Time: now.Add(-3 * time.Hour)}},
	}
	past := []cs.RecentLock{
		{
			LockName:   "Completed",
			LoadTime:   cs.Time{Time: now.Add(-48 * time.Hour)},
			UnlockTime: cs.Time{Time: now.Add(-42 * time.Hour)},
		},
		{
			LockName:     "Keyholder opened",
			LoadTime:     cs.Time{Time: now.Add(-24 * time.Hour)},
			UnlockTime:   cs.Time{Time: now.Add(-20 * time.Hour)},
			UnlockReason: cs.UnlockReasonKeyholder,
		},
	}

	stats := newLockStats(active, past, now)

	if stats.locks != 3 {
		t.Errorf("locks = %d, want 3", stats.locks)
	}
	if want := 13 * time.Hour; stats.total != want {
		t.Errorf("total = %s, want %s", stats.total, want)
	}
	if want := 6 * time.Hour; stats.longest != want {
		t.Errorf("longest = %s, want %s", stats.longest, want)
	}
	if stats.longestName != "Completed" {
		t.Errorf("longestName = %q, want Completed", stats.longestName)
	}
	if want := 48 * time.Hour; stats.streak != want {
		t.Errorf("streak = %s, want %s", stats.streak, want)
	}
}

func TestLockStatsLongestPrefersActive(t *testing.T) {
	now := statsTestNow()
	active := []cs.LoadedLock{
		{LockName: "Running", LoadTime: cs.Time{Time: now.Add(-10 * time.Hour)}},
	}
	past := []cs.RecentLock{
		{
			LockName:   "Finished",
			LoadTime:   cs.Time{Time: now.Add(-30 * time.Hour)},
			UnlockTime: cs.Time{Time: now.Add(-22 * time.Hour)},
		},
	}

	stats := newLockStats(active, past, now)

	if want := 10 * time.Hour; stats.longest != want {
		t.Errorf("longest = %s, want %s", stats.longest, want)
	}
	if stats.longestName != "Running" || !stats.longestLive {
		t.Errorf("longest = %q live %v, want the running lock", stats.longestName, stats.longestLive)
	}
}

func TestLockStatsStreakMergesRelockWithinGap(t *testing.T) {
	now := statsTestNow()
	start := now.Add(-72 * time.Hour)
	past := []cs.RecentLock{
		{
			LockName:   "First",
			LoadTime:   cs.Time{Time: start},
			UnlockTime: cs.Time{Time: start.Add(10 * time.Hour)},
		},
		{
			LockName:   "Second",
			LoadTime:   cs.Time{Time: start.Add(22 * time.Hour)},
			UnlockTime: cs.Time{Time: start.Add(40 * time.Hour)},
		},
	}

	stats := newLockStats(nil, past, now)

	if want := 40 * time.Hour; stats.streak != want {
		t.Errorf("streak = %s, want %s", stats.streak, want)
	}
}

func TestLockStatsStreakBreaksBeyondGap(t *testing.T) {
	now := statsTestNow()
	start := now.Add(-72 * time.Hour)
	past := []cs.RecentLock{
		{
			LockName:   "First",
			LoadTime:   cs.Time{Time: start},
			UnlockTime: cs.Time{Time: start.Add(10 * time.Hour)},
		},
		{
			LockName:   "Second",
			LoadTime:   cs.Time{Time: start.Add(34*time.Hour + time.Second)},
			UnlockTime: cs.Time{Time: start.Add(40 * time.Hour)},
		},
	}

	stats := newLockStats(nil, past, now)

	if want := 10 * time.Hour; stats.streak != want {
		t.Errorf("streak = %s, want %s", stats.streak, want)
	}
}

func TestLockStatsStreakJoinsOverlappingLocks(t *testing.T) {
	now := statsTestNow()
	start := now.Add(-30 * time.Hour)
	active := []cs.LoadedLock{
		{LockName: "Long", LoadTime: cs.Time{Time: start}},
	}
	past := []cs.RecentLock{
		{
			LockName:   "Short",
			LoadTime:   cs.Time{Time: start.Add(2 * time.Hour)},
			UnlockTime: cs.Time{Time: start.Add(6 * time.Hour)},
		},
	}

	stats := newLockStats(active, past, now)

	if want := 30 * time.Hour; stats.streak != want {
		t.Errorf("streak = %s, want %s", stats.streak, want)
	}
}

func TestLockStatsExcludesTestAndAbandoned(t *testing.T) {
	now := statsTestNow()
	past := []cs.RecentLock{
		{
			LockName:    "Trial",
			LockPurpose: cs.PurposeTest,
			LoadTime:    cs.Time{Time: now.Add(-10 * time.Hour)},
			UnlockTime:  cs.Time{Time: now.Add(-2 * time.Hour)},
		},
		{
			LockName:     "Gave up",
			UnlockReason: cs.UnlockReasonAbandoned,
			LoadTime:     cs.Time{Time: now.Add(-9 * time.Hour)},
			UnlockTime:   cs.Time{Time: now.Add(-1 * time.Hour)},
		},
		{
			LockName:    "Finished",
			LockPurpose: cs.PurposeChastity,
			LoadTime:    cs.Time{Time: now.Add(-8 * time.Hour)},
			UnlockTime:  cs.Time{Time: now.Add(-4 * time.Hour)},
		},
	}

	stats := newLockStats(nil, past, now)

	if stats.locks != 1 {
		t.Errorf("locks = %d, want 1", stats.locks)
	}
	if want := 4 * time.Hour; stats.total != want {
		t.Errorf("total = %s, want %s", stats.total, want)
	}
}

func TestLockStatsSkipsMissingTimes(t *testing.T) {
	now := statsTestNow()
	active := []cs.LoadedLock{{LockName: "No start"}}
	past := []cs.RecentLock{
		{LockName: "No load", UnlockTime: cs.Time{Time: now.Add(-time.Hour)}},
		{LockName: "No end", LoadTime: cs.Time{Time: now.Add(-2 * time.Hour)}},
	}

	stats := newLockStats(active, past, now)

	if stats.locks != 0 {
		t.Errorf("locks = %d, want 0", stats.locks)
	}
	if stats.total != 0 || stats.longest != 0 || stats.streak != 0 {
		t.Errorf("stats = %+v, want zero", stats)
	}
}

func TestLockStatsPastDurationFallback(t *testing.T) {
	now := statsTestNow()
	past := []cs.RecentLock{
		{
			LockName:     "Only duration",
			LoadTime:     cs.Time{Time: now.Add(-5 * time.Hour)},
			LockDuration: 7200,
		},
	}

	stats := newLockStats(nil, past, now)

	if want := 2 * time.Hour; stats.total != want {
		t.Errorf("total = %s, want %s", stats.total, want)
	}
}

func TestStreakLabel(t *testing.T) {
	cases := []struct {
		name string
		in   time.Duration
		want string
	}{
		{name: "zero", in: 0, want: "0 days"},
		{name: "under a day", in: 23 * time.Hour, want: "under 1 day"},
		{name: "one day", in: 24 * time.Hour, want: "1 day"},
		{name: "partial second day", in: 47 * time.Hour, want: "1 day"},
		{name: "two days", in: 48 * time.Hour, want: "2 days"},
		{name: "many days", in: 9 * 24 * time.Hour, want: "9 days"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := streakLabel(tc.in); got != tc.want {
				t.Errorf("streakLabel(%s) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRenderLockStats(t *testing.T) {
	stats := lockStats{
		locks:       3,
		total:       7*24*time.Hour + 3*time.Hour,
		longest:     3*24*time.Hour + 3*time.Hour,
		longestName: "Progressive 2",
		longestLive: true,
		streak:      4*24*time.Hour + 12*time.Hour,
	}

	got := renderLockStats(stats)
	for _, want := range []string{
		"**Your lock stats**",
		"Total time locked: **7d 3hrs**",
		"Longest lock: **3d 3hrs** · Progressive 2 (active)",
		"Longest streak: **4 days**",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("renderLockStats() = %q, want it to contain %q", got, want)
		}
	}
}

func TestRenderLockStatsEmpty(t *testing.T) {
	got := renderLockStats(lockStats{})
	if !strings.Contains(got, "no completed or active locks") {
		t.Errorf("renderLockStats() = %q, want the empty state", got)
	}
}
