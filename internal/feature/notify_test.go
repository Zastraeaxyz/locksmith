package feature

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
	cs "github.com/zastraeaxyz/chastisafe-go"

	"locksmith/internal/store"
)

func openNotificationStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestNextFreezeCheckAt(t *testing.T) {
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	hour := time.Hour

	tests := []struct {
		name     string
		interval time.Duration
		now      time.Time
		want     time.Time
		ok       bool
	}{
		{
			name:     "before the two interval mark",
			interval: hour,
			now:      since.Add(30 * time.Minute),
			want:     since.Add(2 * hour).Add(2 * time.Second),
			ok:       true,
		},
		{
			name:     "at the two interval mark moves to the next step",
			interval: hour,
			now:      since.Add(2 * hour),
			want:     since.Add(150 * time.Minute).Add(2 * time.Second),
			ok:       true,
		},
		{
			name:     "between the first two steps",
			interval: hour,
			now:      since.Add(140 * time.Minute),
			want:     since.Add(150 * time.Minute).Add(2 * time.Second),
			ok:       true,
		},
		{
			name:     "just before the final mark",
			interval: hour,
			now:      since.Add(4*hour - time.Minute),
			want:     since.Add(4 * hour).Add(2 * time.Second),
			ok:       true,
		},
		{
			name:     "at the final mark stops",
			interval: hour,
			now:      since.Add(4 * hour),
			ok:       false,
		},
		{
			name:     "after the final mark stops",
			interval: hour,
			now:      since.Add(6 * hour),
			ok:       false,
		},
		{
			name:     "short draw interval scales",
			interval: 20 * time.Minute,
			now:      since.Add(50 * time.Minute),
			want:     since.Add(60 * time.Minute).Add(2 * time.Second),
			ok:       true,
		},
		{
			name:     "long draw interval scales",
			interval: 3 * hour,
			now:      since.Add(5 * hour),
			want:     since.Add(6 * hour).Add(2 * time.Second),
			ok:       true,
		},
		{
			name:     "zero interval has no checkpoints",
			interval: 0,
			now:      since,
			ok:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := nextFreezeCheckAt(since, tt.interval, tt.now)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if !tt.ok {
				if !got.IsZero() {
					t.Fatalf("time = %v, want zero", got)
				}
				return
			}
			if !got.Equal(tt.want) {
				t.Fatalf("time = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNextFreezeCheckFallsBackForKeyholder(t *testing.T) {
	f := New(Options{})
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	window := freezeWindow{
		since:     now.Add(-time.Hour),
		interval:  time.Hour,
		keyholder: true,
		ok:        true,
	}

	got := f.nextFreezeCheck(window, now)
	want := now.Add(15 * time.Minute)
	if !got.Equal(want) {
		t.Fatalf("nextFreezeCheck = %v, want %v", got, want)
	}
}

func TestNextFreezeCheckFallsBackWithoutRegularity(t *testing.T) {
	f := New(Options{})
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	window := freezeWindow{since: now.Add(-time.Hour), ok: true}

	got := f.nextFreezeCheck(window, now)
	want := now.Add(15 * time.Minute)
	if !got.Equal(want) {
		t.Fatalf("nextFreezeCheck = %v, want %v", got, want)
	}
}

func TestNextFreezeCheckKeepsPollingAfterTheWindow(t *testing.T) {
	f := New(Options{})
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	now := since.Add(5 * time.Hour)
	window := freezeWindow{since: since, interval: time.Hour, ok: true}

	got := f.nextFreezeCheck(window, now)
	want := now.Add(15 * time.Minute)
	if !got.Equal(want) {
		t.Fatalf("nextFreezeCheck = %v, want %v", got, want)
	}
}

func TestNextFreezeCheckRetriesPastTheMaximum(t *testing.T) {
	f := New(Options{})
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	window := freezeWindow{since: since, interval: time.Hour, ok: true}

	now := since.Add(4*time.Hour + time.Second)
	got := f.nextFreezeCheck(window, now)
	if want := now.Add(freezeRetryDelay); !got.Equal(want) {
		t.Fatalf("nextFreezeCheck = %v, want %v", got, want)
	}

	now = since.Add(4*time.Hour + freezeRetryWindow + time.Second)
	got = f.nextFreezeCheck(window, now)
	if want := now.Add(15 * time.Minute); !got.Equal(want) {
		t.Fatalf("nextFreezeCheck after the retry window = %v, want %v", got, want)
	}
}

func TestNextFreezeCheckUsesCheckpointsInsideTheWindow(t *testing.T) {
	f := New(Options{})
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	now := since.Add(30 * time.Minute)
	window := freezeWindow{since: since, interval: time.Hour, ok: true}

	got := f.nextFreezeCheck(window, now)
	want := since.Add(2 * time.Hour).Add(2 * time.Second)
	if !got.Equal(want) {
		t.Fatalf("nextFreezeCheck = %v, want %v", got, want)
	}
}

func TestFreezeGuaranteeAt(t *testing.T) {
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)

	if got, want := freezeGuaranteeAt(since, time.Hour), since.Add(4*time.Hour); !got.Equal(want) {
		t.Fatalf("freezeGuaranteeAt = %v, want %v", got, want)
	}
	if got := freezeGuaranteeAt(since, 0); !got.IsZero() {
		t.Fatalf("zero interval = %v, want zero", got)
	}
	if got := freezeGuaranteeAt(time.Time{}, time.Hour); !got.IsZero() {
		t.Fatalf("zero start = %v, want zero", got)
	}
}

func TestTrackFreezeArmsTheGuarantee(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	now := since.Add(time.Hour)
	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}

	if err := st.Watch(ctx, store.Watch{
		DiscordUserID: "user-1",
		LockID:        "lock-1",
		NextCheckAt:   now,
	}); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	n, err := st.Notification(ctx, "user-1")
	if err != nil || n == nil {
		t.Fatalf("Notification: %v, %+v", err, n)
	}
	lock := &cs.LoadedLock{ID: "lock-1", Type: "card", FrozenByCard: true, Regularity: 60}

	got := f.trackFreeze(ctx, "user-1", lock, *n, freezeWindow{
		since: since, interval: time.Hour, ok: true,
	}, now)

	wantPing := since.Add(4 * time.Hour)
	if !got.FreezeStartAt.Equal(since) || !got.FreezePingAt.Equal(wantPing) {
		t.Fatalf("freeze state = %+v, want start %v ping %v", got, since, wantPing)
	}
	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification after tracking: %v, %+v", err, stored)
	}
	if !stored.FreezeStartAt.Equal(since) || !stored.FreezePingAt.Equal(wantPing) {
		t.Fatalf("stored freeze = %+v", stored)
	}
}

func TestTrackFreezeSkipsAStaleGuarantee(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	now := since.Add(5 * time.Hour)
	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}

	if err := st.Watch(ctx, store.Watch{
		DiscordUserID: "user-1",
		LockID:        "lock-1",
		NextCheckAt:   now,
	}); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	n, err := st.Notification(ctx, "user-1")
	if err != nil || n == nil {
		t.Fatalf("Notification: %v, %+v", err, n)
	}
	lock := &cs.LoadedLock{ID: "lock-1", Type: "card", FrozenByCard: true, Regularity: 60}

	got := f.trackFreeze(ctx, "user-1", lock, *n, freezeWindow{
		since: since, interval: time.Hour, ok: true,
	}, now)

	if !got.FreezeStartAt.Equal(since) {
		t.Fatalf("start = %v, want %v", got.FreezeStartAt, since)
	}
	if !got.FreezePingAt.IsZero() {
		t.Fatalf("ping = %v, want none", got.FreezePingAt)
	}
}

func TestTrackFreezeIgnoresTheKeyholderGuarantee(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	now := since.Add(time.Hour)
	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}

	if err := st.Watch(ctx, store.Watch{
		DiscordUserID: "user-1",
		LockID:        "lock-1",
		NextCheckAt:   now,
	}); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	n, err := st.Notification(ctx, "user-1")
	if err != nil || n == nil {
		t.Fatalf("Notification: %v, %+v", err, n)
	}
	lock := &cs.LoadedLock{ID: "lock-1", Type: "card", FrozenByKeyholder: true, Regularity: 60}

	got := f.trackFreeze(ctx, "user-1", lock, *n, freezeWindow{
		since: since, interval: time.Hour, keyholder: true, ok: true,
	}, now)

	if !got.FreezeStartAt.Equal(since) || !got.FreezePingAt.IsZero() {
		t.Fatalf("freeze state = %+v", got)
	}
}

func TestMarkSubscriptionSeenClearsTheFreeze(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	ping := now.Add(3 * time.Hour)
	watchFrozenLock(t, st, since, ping)

	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}
	lock := &cs.LoadedLock{ID: "lock-1", Type: "card", Regularity: 60, Wait: 3600}

	f.markSubscriptionSeen(ctx, "user-1", lock)

	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification: %v, %+v", err, stored)
	}
	if !stored.FreezeStartAt.IsZero() || !stored.FreezePingAt.IsZero() {
		t.Fatalf("freeze after a seen draw = %+v", stored)
	}
	if want := now.Add(time.Hour + 2*time.Second); !stored.NextCheckAt.Equal(want) {
		t.Fatalf("next check = %v, want %v", stored.NextCheckAt, want)
	}
	if stored.LastPicks != 0 {
		t.Fatalf("last picks = %d, want 0", stored.LastPicks)
	}
}

func TestMarkSubscriptionSeenLeavesAFrozenLock(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	ping := now.Add(3 * time.Hour)
	watchFrozenLock(t, st, since, ping)

	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}
	lock := &cs.LoadedLock{ID: "lock-1", Type: "card", FrozenByCard: true, Regularity: 60, Wait: 3600}

	f.markSubscriptionSeen(ctx, "user-1", lock)

	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification: %v, %+v", err, stored)
	}
	if !stored.FreezeStartAt.Equal(since) || !stored.FreezePingAt.Equal(ping) {
		t.Fatalf("freeze changed for a frozen lock: %+v", stored)
	}
}

func TestMarkSubscriptionSeenIgnoresAnotherLock(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	ping := now.Add(3 * time.Hour)
	watchFrozenLock(t, st, since, ping)

	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}
	lock := &cs.LoadedLock{ID: "lock-2", Type: "card", Regularity: 60, Picks: 1}

	f.markSubscriptionSeen(ctx, "user-1", lock)

	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification: %v, %+v", err, stored)
	}
	if stored.LockID != "lock-1" || !stored.FreezeStartAt.Equal(since) || !stored.FreezePingAt.Equal(ping) {
		t.Fatalf("another lock's subscription changed: %+v", stored)
	}
}

func TestMarkSubscriptionsSeenMarksTheWatchedLock(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	watchFrozenLock(t, st, now.Add(-time.Hour), now.Add(3*time.Hour))

	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}
	locks := []cs.LoadedLock{
		{ID: "lock-2", Type: "card", Picks: 1},
		{ID: "lock-1", Type: "card", Regularity: 60, Wait: 3600},
	}

	f.markSubscriptionsSeen(ctx, "user-1", locks)

	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification: %v, %+v", err, stored)
	}
	if !stored.FreezeStartAt.IsZero() || !stored.FreezePingAt.IsZero() {
		t.Fatalf("the watched lock kept its freeze: %+v", stored)
	}
}

func TestDrawPickMarksTheSubscriptionSeen(t *testing.T) {
	ctx := context.Background()
	api := newFakeAPI()
	api.serveBody(t, http.MethodGet, testChastiSafeBaseURL+"/pick/lock-1", http.StatusOK,
		[]byte(`{"status":0,"card":"r","lock":{"id":"lock-1","type":"card","picks":1,"frozenByCard":true}}`))
	api.serveBody(t, http.MethodGet, testChastiSafeBaseURL+"/loaded", http.StatusOK,
		[]byte(`[{"id":"lock-1","type":"card","picks":0,"wait":3600,"lockeeId":"me"}]`))

	st := openNotificationStore(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	watchFrozenLock(t, st, now.Add(-time.Hour), now.Add(3*time.Hour))

	client := freezeTestClient(t, api)
	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}
	session := &drawSession{ownerID: "user-1", lockID: "lock-1"}
	lock := &cs.LoadedLock{ID: "lock-1", Type: "card", Picks: 1, LockeeID: "me"}

	if _, _, err := f.drawPick(ctx, client, session, lock, false); err != nil {
		t.Fatalf("drawPick: %v", err)
	}

	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification: %v, %+v", err, stored)
	}
	if !stored.FreezeStartAt.IsZero() || !stored.FreezePingAt.IsZero() {
		t.Fatalf("draw left the freeze notice queued: %+v", stored)
	}
	if want := now.Add(time.Hour + 2*time.Second); !stored.NextCheckAt.Equal(want) {
		t.Fatalf("next check = %v, want the next draw at %v", stored.NextCheckAt, want)
	}
}

func TestDrawPickByKeyholderLeavesTheFreeze(t *testing.T) {
	ctx := context.Background()
	api := newFakeAPI()
	api.serveBody(t, http.MethodGet, testChastiSafeBaseURL+"/pick/lock-1", http.StatusOK,
		[]byte(`{"status":0,"card":"r","lock":{"id":"lock-1","type":"card","picks":1}}`))
	api.serveBody(t, http.MethodGet, testChastiSafeBaseURL+"/loaded", http.StatusOK,
		[]byte(`[{"id":"lock-1","type":"card","picks":0,"wait":3600,"lockeeId":"me"}]`))

	st := openNotificationStore(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	ping := now.Add(3 * time.Hour)
	watchFrozenLock(t, st, since, ping)

	client := freezeTestClient(t, api)
	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}
	session := &drawSession{ownerID: "user-1", lockID: "lock-1"}
	lock := &cs.LoadedLock{ID: "lock-1", Type: "card", Picks: 1, LockeeID: "me"}

	if _, _, err := f.drawPick(ctx, client, session, lock, true); err != nil {
		t.Fatalf("drawPick: %v", err)
	}

	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification: %v, %+v", err, stored)
	}
	if !stored.FreezeStartAt.Equal(since) || !stored.FreezePingAt.Equal(ping) {
		t.Fatalf("a keyholder draw cleared the lockee's freeze: %+v", stored)
	}
}

// watchFrozenLock stores a watch and a freeze that is due for its notice.
func watchFrozenLock(t *testing.T, st *store.Store, since, ping time.Time) store.Notification {
	t.Helper()
	ctx := context.Background()

	if err := st.Watch(ctx, store.Watch{
		DiscordUserID: "user-1",
		LockID:        "lock-1",
		NextCheckAt:   ping,
	}); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	if err := st.RecordFreeze(ctx, store.Freeze{
		DiscordUserID: "user-1",
		LockID:        "lock-1",
		StartAt:       since,
		PingAt:        ping,
	}); err != nil {
		t.Fatalf("RecordFreeze: %v", err)
	}
	n, err := st.Notification(ctx, "user-1")
	if err != nil || n == nil {
		t.Fatalf("Notification: %v, %+v", err, n)
	}
	return *n
}

func TestPingFreezeWindowWaitsOutAStaleCardFlag(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	ping := since.Add(4 * time.Hour)
	now := ping.Add(2 * time.Second)
	n := watchFrozenLock(t, st, since, ping)

	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}
	lock := &cs.LoadedLock{ID: "lock-1", Type: "card", FrozenByCard: true, Regularity: 60}

	f.pingFreezeWindow(ctx, nil, "user-1", lock, n, now)

	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification: %v, %+v", err, stored)
	}
	if !stored.FreezePingAt.Equal(ping) {
		t.Fatalf("ping = %v, want it kept for the next check", stored.FreezePingAt)
	}
	if !stored.FreezeStartAt.Equal(since) {
		t.Fatalf("start = %v, want %v", stored.FreezeStartAt, since)
	}
}

func TestPingFreezeWindowDropsAnEndlessCardFlag(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	ping := since.Add(4 * time.Hour)
	now := ping.Add(freezeRetryWindow + time.Second)
	n := watchFrozenLock(t, st, since, ping)

	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}
	lock := &cs.LoadedLock{ID: "lock-1", Type: "card", FrozenByCard: true, Regularity: 60}

	f.pingFreezeWindow(ctx, nil, "user-1", lock, n, now)

	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification: %v, %+v", err, stored)
	}
	if !stored.FreezePingAt.IsZero() {
		t.Fatalf("ping = %v, want none", stored.FreezePingAt)
	}
	if !stored.FreezeStartAt.Equal(since) {
		t.Fatalf("start = %v, want the start kept for the first draw", stored.FreezeStartAt)
	}
}

func TestPingFreezeWindowSkipsAClearedNotice(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	ping := since.Add(4 * time.Hour)
	now := ping.Add(2 * time.Second)
	n := watchFrozenLock(t, st, since, ping)

	// The member drew from the board after this poll loaded its subscription.
	if err := st.ClearFreeze(ctx, "user-1", "lock-1"); err != nil {
		t.Fatalf("ClearFreeze: %v", err)
	}

	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}
	lock := &cs.LoadedLock{ID: "lock-1", Type: "card", Regularity: 60}

	f.pingFreezeWindow(ctx, nil, "user-1", lock, n, now)

	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification: %v, %+v", err, stored)
	}
	if !stored.FreezeStartAt.IsZero() || !stored.FreezePingAt.IsZero() {
		t.Fatalf("cleared notice was restored: %+v", stored)
	}
}

func TestKeyholderChangesFiltersAndOrders(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	entries := []cs.LogEntry{
		{Timestamp: cs.Time{Time: now}, Actor: 1, EventType: 15, Card: "g", Amount: 1},
		{Timestamp: cs.Time{Time: now.Add(-time.Second)}, Actor: 1, EventType: 2},
		{Timestamp: cs.Time{Time: now.Add(-2 * time.Second)}, Actor: 1, EventType: 6, Card: "r"},
		{Timestamp: cs.Time{Time: now.Add(-3 * time.Second)}, Actor: 2, EventType: 15, Card: "r"},
		{Timestamp: cs.Time{Time: since}, Actor: 1, EventType: 19, Amount: 3600},
		{Timestamp: cs.Time{Time: since.Add(-time.Second)}, Actor: 1, EventType: 30},
	}

	got := keyholderChanges(entries, since)
	if len(got) != 2 {
		t.Fatalf("changes = %+v, want the green and the freeze", got)
	}
	if got[0].EventType != 2 || got[1].EventType != 15 {
		t.Fatalf("changes are not oldest first: %+v", got)
	}
}

func TestKeyholderChangesKeepsEventsInTheSameSecond(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Minute)
	entries := []cs.LogEntry{
		{Timestamp: cs.Time{Time: now}, Actor: 1, EventType: 16, Card: "r", Amount: 2},
		{Timestamp: cs.Time{Time: now}, Actor: 1, EventType: 15, Card: "g", Amount: 1},
	}

	if got := keyholderChanges(entries, since); len(got) != 2 {
		t.Fatalf("same-second changes = %+v, want both", got)
	}
}

func TestKeyholderChangeText(t *testing.T) {
	lock := &cs.LoadedLock{LockName: "Night cage"}
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	text := keyholderChangeText(lock, []cs.LogEntry{{EventType: 2}})
	if !strings.Contains(text, "**Night cage** was frozen by your keyholder") {
		t.Fatalf("freeze text = %q", text)
	}

	text = keyholderChangeText(lock, []cs.LogEntry{{Timestamp: cs.Time{Time: now}, Actor: 1, EventType: 15, Card: "g", Amount: 1}})
	if !strings.Contains(text, "Keyholder added 1 green to the deck") {
		t.Fatalf("green text = %q", text)
	}

	text = keyholderChangeText(lock, []cs.LogEntry{
		{Timestamp: cs.Time{Time: now}, Actor: 1, EventType: 2},
		{Timestamp: cs.Time{Time: now}, Actor: 1, EventType: 15, Card: "g", Amount: 1},
	})
	for _, want := range []string{"was changed by your keyholder", "Keyholder froze the lock", "Keyholder added 1 green to the deck"} {
		if !strings.Contains(text, want) {
			t.Errorf("multi-change text missing %q:\n%s", want, text)
		}
	}
}

func TestKeyholderChangeTextCapsTheList(t *testing.T) {
	lock := &cs.LoadedLock{LockName: "Night cage"}
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	entries := make([]cs.LogEntry, keyholderChangeLineLimit+2)
	for idx := range entries {
		entries[idx] = cs.LogEntry{
			Timestamp: cs.Time{Time: now},
			Actor:     1,
			EventType: 15,
			Card:      "g",
			Amount:    1,
		}
	}

	text := keyholderChangeText(lock, entries)
	if !strings.Contains(text, "and 2 more changes") {
		t.Fatalf("capped text = %q", text)
	}
	if strings.Count(text, "Keyholder added 1 green") != keyholderChangeLineLimit {
		t.Fatalf("line count = %d, want %d", strings.Count(text, "Keyholder added 1 green"), keyholderChangeLineLimit)
	}
}

func TestKeyholderLogPagesUntilTheMarker(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	api := newFakeAPI()

	page := make([]map[string]any, keyholderLogPageSize)
	for idx := range page {
		page[idx] = map[string]any{
			"timestamp":  now.Add(-time.Duration(idx) * time.Second).Unix(),
			"actor":      2,
			"event_type": 6,
		}
	}
	older := []map[string]any{
		{"timestamp": since.Add(time.Minute).Unix(), "actor": 1, "event_type": 15, "card": "g", "amount": 1},
		{"timestamp": since.Unix(), "actor": 1, "event_type": 2},
	}
	first, err := json.Marshal(page)
	if err != nil {
		t.Fatalf("marshalling the first page: %v", err)
	}
	second, err := json.Marshal(older)
	if err != nil {
		t.Fatalf("marshalling the second page: %v", err)
	}
	api.serveSequence(t, http.MethodPost, testChastiSafeBaseURL+"/log", 0, first, second)

	client := freezeTestClient(t, api)
	f := &Feature{log: slog.Default()}
	entries, err := f.keyholderLog(context.Background(), client, "lock-1", since)
	if err != nil {
		t.Fatalf("keyholderLog: %v", err)
	}
	if len(entries) != keyholderLogPageSize+len(older) {
		t.Fatalf("entries = %d, want %d", len(entries), keyholderLogPageSize+len(older))
	}
}

func TestNotifyKeyholderChangesSendsAndAdvancesMarker(t *testing.T) {
	ctx := context.Background()
	api := newFakeAPI()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Minute)
	newest := now.Add(-time.Second)

	logBody := []byte(fmt.Sprintf(`[
		{"timestamp":%d,"actor":1,"event_type":15,"card":"g","amount":1},
		{"timestamp":%d,"actor":1,"event_type":6,"card":"r"},
		{"timestamp":%d,"actor":2,"event_type":6,"card":"g"}
	]`, newest.Unix(), newest.Add(-time.Second).Unix(), newest.Add(-2*time.Second).Unix()))
	api.serveBody(t, http.MethodPost, testChastiSafeBaseURL+"/log", http.StatusOK, logBody)
	api.serveBody(t, http.MethodPost, testDiscordAPI+"/users/@me/channels", http.StatusOK,
		[]byte(`{"id":"dm-1"}`))
	api.serveBody(t, http.MethodPost, testDiscordAPI+"/channels/dm-1/messages", http.StatusOK,
		[]byte(`{"id":"m-1","channel_id":"dm-1"}`))

	st := openNotificationStore(t)
	if err := st.Watch(ctx, store.Watch{
		DiscordUserID:   "user-1",
		LockID:          "lock-1",
		NextCheckAt:     now,
		KeyholderSeenAt: since,
	}); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	n, err := st.Notification(ctx, "user-1")
	if err != nil || n == nil {
		t.Fatalf("Notification: %v, %+v", err, n)
	}

	session, err := discordgo.New("Bot test-token")
	if err != nil {
		t.Fatalf("discordgo.New: %v", err)
	}
	session.Client = &http.Client{Transport: api}

	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}
	client := freezeTestClient(t, api)
	lock := &cs.LoadedLock{ID: "lock-1", LockName: "Night cage", Type: "card"}

	got := f.notifyKeyholderChanges(ctx, session, client, "user-1", lock, *n, now)
	if !got.KeyholderSeenAt.Equal(newest) {
		t.Fatalf("marker = %v, want %v", got.KeyholderSeenAt, newest)
	}
	stored, err := st.Notification(ctx, "user-1")
	if err != nil || stored == nil {
		t.Fatalf("Notification after a change: %v, %+v", err, stored)
	}
	if !stored.KeyholderSeenAt.Equal(newest) {
		t.Fatalf("stored marker = %v, want %v", stored.KeyholderSeenAt, newest)
	}
	messages, err := st.NotificationMessages(ctx, "user-1")
	if err != nil {
		t.Fatalf("NotificationMessages: %v", err)
	}
	if len(messages) != 1 || messages[0].Kind != notificationKindKeyholder {
		t.Fatalf("messages = %+v, want one keyholder DM", messages)
	}

	// The same log cannot produce the same DM twice.
	f.notifyKeyholderChanges(ctx, session, client, "user-1", lock, *stored, now)
	messages, err = st.NotificationMessages(ctx, "user-1")
	if err != nil {
		t.Fatalf("NotificationMessages after a second poll: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("second poll duplicated the DM: %+v", messages)
	}
}

func TestSupersededNotificationMessages(t *testing.T) {
	messages := []store.NotificationMessage{
		{MessageID: "draw-old", Kind: notificationKindDraw},
		{MessageID: "draw-new", Kind: notificationKindDraw},
		{MessageID: "checkin", Kind: notificationKindCheckin},
	}
	got := supersededNotificationMessages(messages, notificationKindDraw, "draw-new")
	if len(got) != 1 || got[0].MessageID != "draw-old" {
		t.Fatalf("superseded = %+v", got)
	}
	if got := supersededNotificationMessages(messages, notificationKindNotice, "notice"); got != nil {
		t.Fatalf("notice superseded = %+v, want none", got)
	}
}

func TestExpireNotificationMessages(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}

	for _, message := range []store.NotificationMessage{
		{MessageID: "stale", DiscordUserID: "user-1", ChannelID: "dm-1", Kind: notificationKindDraw,
			CreatedAt: now.Add(-25 * time.Hour), DeleteAt: now.Add(-time.Hour)},
		{MessageID: "fresh", DiscordUserID: "user-1", ChannelID: "dm-1", Kind: notificationKindCheckin,
			CreatedAt: now, DeleteAt: now.Add(notificationMessageTTL)},
	} {
		if err := st.RecordNotificationMessage(ctx, message); err != nil {
			t.Fatalf("RecordNotificationMessage: %v", err)
		}
	}

	f.expireNotificationMessages(ctx, nil)

	got, err := st.NotificationMessages(ctx, "user-1")
	if err != nil {
		t.Fatalf("NotificationMessages: %v", err)
	}
	if len(got) != 1 || got[0].MessageID != "fresh" {
		t.Fatalf("remaining messages = %+v", got)
	}
}

func TestWatchLockClearsPreviousLockMessages(t *testing.T) {
	ctx := context.Background()
	st := openNotificationStore(t)
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	f := &Feature{store: st, now: func() time.Time { return now }, log: slog.Default()}

	if err := st.Watch(ctx, store.Watch{
		DiscordUserID: "user-1",
		LockID:        "lock-1",
		NextCheckAt:   now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	if err := st.RecordNotificationMessage(ctx, store.NotificationMessage{
		MessageID:     "m-1",
		DiscordUserID: "user-1",
		ChannelID:     "dm-1",
		Kind:          notificationKindDraw,
		CreatedAt:     now,
		DeleteAt:      now.Add(notificationMessageTTL),
	}); err != nil {
		t.Fatalf("RecordNotificationMessage: %v", err)
	}

	// Re-subscribing to the same lock keeps the current notification.
	if err := f.watchLock(ctx, nil, "user-1", &cs.LoadedLock{ID: "lock-1", Type: "card", Draws: "rg", Picks: 1}); err != nil {
		t.Fatalf("watchLock same lock: %v", err)
	}
	got, err := st.NotificationMessages(ctx, "user-1")
	if err != nil {
		t.Fatalf("NotificationMessages: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("same-lock messages = %d, want 1", len(got))
	}

	// Switching locks drops the old lock's notification DMs.
	if err := f.watchLock(ctx, nil, "user-1", &cs.LoadedLock{ID: "lock-2", Type: "card", Draws: "rg", Picks: 1}); err != nil {
		t.Fatalf("watchLock new lock: %v", err)
	}
	got, err = st.NotificationMessages(ctx, "user-1")
	if err != nil {
		t.Fatalf("NotificationMessages after switch: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("after switching locks = %+v, want none", got)
	}
}
