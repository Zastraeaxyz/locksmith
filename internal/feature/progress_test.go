package feature

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
	cs "github.com/zastraeaxyz/chastisafe-go"

	"locksmith/internal/store"
)

func progressTime(day, hour int) cs.Time {
	return cs.Time{Time: time.Date(2026, 11, day, hour, 0, 0, 0, time.UTC)}
}

func progressLock(deck cs.Deck, hidden bool, now time.Time) *cs.LoadedLock {
	return &cs.LoadedLock{
		ID:             "lock",
		LockName:       "Progress",
		Type:           "card",
		Hidden:         hidden,
		CardCount:      5,
		GreensRequired: 1,
		Deck:           deck,
		LoadTime:       progressTime(25, 10),
		LastResetTime:  progressTime(25, 10),
	}
}

func progressObservation(at cs.Time, cardCount int, draws string) store.LockObservation {
	return store.LockObservation{
		LockID:     "lock",
		ObservedAt: at.Time,
		CardCount:  cardCount,
		DeckTotal:  cardCount,
		Draws:      draws,
		Hidden:     true,
	}
}

func TestProgressExactVisibleReconstruction(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	lock := progressLock(cs.Deck{cs.CardRed: 4}, false, now)

	events := []cs.LogEntry{
		{Timestamp: progressTime(25, 10), EventType: 39},
		{Timestamp: progressTime(25, 10), EventType: 6, Card: "g", Actor: 2},
		{Timestamp: progressTime(25, 11), EventType: 6, Card: "r", Actor: 2},
		{Timestamp: progressTime(26, 10), EventType: 6, Card: "2", Actor: 2},
		{Timestamp: progressTime(26, 11), EventType: 6, Card: "d", Actor: 2},
		{Timestamp: progressTime(27, 10), EventType: 6, Card: "f", Actor: 2},
	}
	infos := make([]progressEventInfo, len(events))
	ends, starts := progressStates(lock, events, infos, nil, now, time.UTC)

	for key, want := range map[string]struct {
		total   int
		greens  int
		redYell int
	}{
		"2026-11-25": {total: 3, greens: 0, redYell: 1},
		"2026-11-26": {total: 5, greens: 0, redYell: 4},
		"2026-11-27": {total: 4, greens: 0, redYell: 4},
	} {
		state, ok := ends[key]
		if !ok {
			t.Fatalf("missing state for %s", key)
		}
		if !state.totalExact || !state.redYellowExact || !state.greensExact {
			t.Errorf("%s state is not exact: %+v", key, state)
		}
		if state.total != want.total || state.greens != want.greens || state.redYellow != want.redYell {
			t.Errorf("%s state = total %d greens %d red/yellow %d, want %+v",
				key, state.total, state.greens, state.redYellow, want)
		}
	}
	if len(starts) == 0 {
		t.Fatal("no day starts were recorded")
	}

	if !infos[4].hasDouble || !infos[4].exact || infos[4].double != 2 {
		t.Fatalf("double info = %+v, want an exact addition of 2", infos[4])
	}
	if got := ends["2026-11-27"].greensNeeded; got != 0 {
		t.Errorf("greens needed = %d, want 0", got)
	}
}

func TestProgressHiddenDoubleUsesObservationCounts(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	lock := progressLock(nil, true, now)
	lock.CardCount = 227
	lock.GreensRequired = 3

	events := []cs.LogEntry{
		{Timestamp: progressTime(25, 10), EventType: 39},
		{Timestamp: progressTime(26, 10), EventType: 6, Card: "d", Actor: 2},
	}
	observations := []store.LockObservation{
		progressObservation(progressTime(26, 9), 163, "gr"),
		progressObservation(progressTime(26, 11), 227, "grd"),
		progressObservation(progressTime(27, 10), 227, "grd"),
	}
	infos := make([]progressEventInfo, len(events))
	ends, _ := progressStates(lock, events, infos, observations, now, time.UTC)

	if !infos[1].hasDouble || !infos[1].exact {
		t.Fatalf("double info = %+v, want an exact anchor", infos[1])
	}
	if infos[1].before != 163 || infos[1].after != 227 || infos[1].double != 65 || infos[1].other != 97 {
		t.Fatalf("double info = %+v, want 163 -> 227, added 65, other 97", infos[1])
	}
	state := ends["2026-11-27"]
	if !state.totalExact || state.total != 227 {
		t.Fatalf("total = %+v, want 227", state)
	}
	if !state.redYellowExact || state.redYellow != 130 {
		t.Fatalf("red/yellow = %+v, want 130 after the double", state)
	}
}

func TestProgressDoubleCandidateFallback(t *testing.T) {
	ry, other, ok := progressDoubleCandidate(10, 20)
	if !ok || ry != 10 || other != 0 {
		t.Fatalf("candidate = %d/%d/%t, want 10/0/true", ry, other, ok)
	}
	if _, _, ok := progressDoubleCandidate(0, 1); ok {
		t.Fatal("an impossible pair should not produce a candidate")
	}
}

func TestProgressHiddenWithoutObservationsIsUnknown(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	lock := progressLock(nil, true, now)
	lock.CardCount = 40
	lock.GreensRequired = 3
	events := []cs.LogEntry{
		{Timestamp: progressTime(25, 10), EventType: 39},
		{Timestamp: progressTime(27, 10), EventType: 6, Card: "d", Actor: 2},
	}
	infos := make([]progressEventInfo, len(events))
	ends, _ := progressStates(lock, events, infos, nil, now, time.UTC)
	if !infos[1].hasDouble || infos[1].exact {
		t.Fatalf("double info = %+v, want unknown", infos[1])
	}
	state := ends["2026-11-27"]
	if !state.totalExact || state.total != 40 {
		t.Fatalf("total = %+v, want the live 40", state)
	}
	if !state.redYellowUnknown {
		t.Fatalf("red/yellow = %+v, want unknown without anchors", state)
	}
}

func TestProgressTallyNetsYellows(t *testing.T) {
	events := []cs.LogEntry{
		{EventType: 6, Card: "r", Actor: 2},
		{EventType: 6, Card: "r", Actor: 2},
		{EventType: 6, Card: "r", Actor: 2},
		{EventType: 6, Card: "r", Actor: 2},
		{EventType: 6, Card: "2", Actor: 2},
		{EventType: 6, Card: "y", Actor: 2},
		{EventType: 6, Card: "g", Actor: 2},
		{EventType: 6, Card: "d", Actor: 2},
		{EventType: 15, Card: "g", Amount: 1, Actor: 2},
	}
	infos := make([]progressEventInfo, len(events))
	tally := tallyProgressDay(events, infos)
	if tally.redsDrawn != 4 {
		t.Errorf("reds drawn = %d, want 4", tally.redsDrawn)
	}
	if tally.yellowRedNet() != 1 {
		t.Errorf("yellow net = %d, want +1", tally.yellowRedNet())
	}
	if tally.redsNet() != 3 {
		t.Errorf("reds net = %d, want 3 after excluding the double up", tally.redsNet())
	}
	if tally.greensNet() != 0 {
		t.Errorf("greens net = %d, want 0 after put back", tally.greensNet())
	}
	if tally.drawnRemoved != 8 {
		t.Errorf("drawn removed = %d, want 8", tally.drawnRemoved)
	}
	if !strings.Contains(tally.detailText(nil), "net +1") {
		t.Errorf("detail text missing yellow detail:\n%s", tally.detailText(nil))
	}
}

func TestProgressTallyDoubleDetails(t *testing.T) {
	events := []cs.LogEntry{
		{EventType: 6, Card: "d", Actor: 1},
	}
	infos := []progressEventInfo{{
		hasDouble: true,
		exact:     true,
		double:    65,
		before:    163,
		after:     227,
		other:     97,
	}}
	tally := tallyProgressDay(events, infos)
	if !tally.doubleExact || tally.doubleAdded != 65 || tally.doubleBefore != 163 || tally.doubleOther != 97 {
		t.Fatalf("double tally = %+v", tally)
	}
	text := tally.detailText(nil)
	for _, want := range []string{"163 -> 227", "+65 red/yellow", "97 other"} {
		if !strings.Contains(text, want) {
			t.Errorf("detail text missing %q:\n%s", want, text)
		}
	}
}

func TestProgressGreenBackAndPutBack(t *testing.T) {
	events := []cs.LogEntry{
		{EventType: 15, Card: "g", Amount: 1, Actor: 2},
	}
	tally := tallyProgressDay(events, []progressEventInfo{{}})
	if tally.putGreenBack != 1 || tally.greensBack != 1 {
		t.Fatalf("put green back = %d/%d, want 1/1", tally.putGreenBack, tally.greensBack)
	}
	if len(tally.explicitAdds) != 0 {
		t.Fatalf("put green back also appeared as an explicit add: %+v", tally.explicitAdds)
	}
}

func TestProgressDaysGroupByUTCDay(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	events := []cs.LogEntry{
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 26, 23, 59, 0, 0, time.UTC)}, EventType: 6, Card: "g"},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 1, 0, 0, time.UTC)}, EventType: 6, Card: "r"},
	}
	infos := make([]progressEventInfo, len(events))
	days := progressDays(events, infos, map[string]progressDeckState{}, map[string]progressDeckState{}, now, time.UTC, 0)
	if len(days) != 2 {
		t.Fatalf("days = %d, want 2", len(days))
	}
	if days[0].key != "2026-11-27" || !days[0].isToday {
		t.Errorf("first day = %+v", days[0])
	}
	if days[1].key != "2026-11-26" {
		t.Errorf("second day = %+v", days[1])
	}
	limited := progressDays(events, infos, map[string]progressDeckState{}, map[string]progressDeckState{}, now, time.UTC, 1)
	if len(limited) != 1 || limited[0].key != "2026-11-27" {
		t.Errorf("limited days = %+v", limited)
	}
}

func TestProgressTargetPrefersCardLock(t *testing.T) {
	locks := []cs.LoadedLock{
		{ID: "timer", LockName: "Timer", Type: "timer"},
		{ID: "card", LockName: "Card", Type: "card", LockeeID: testUserID},
	}
	target, _, err := progressTargetFor(locks, nil, testUserID, "")
	if err != nil {
		t.Fatalf("progressTargetFor: %v", err)
	}
	if target.running == nil || target.running.ID != "card" {
		t.Fatalf("target = %+v, want the card lock", target)
	}
	if _, _, err := progressTargetFor(locks, nil, testUserID, "timer"); err == nil {
		t.Fatal("a timer lock should be refused")
	}
}

func TestLockProgressCommandOptions(t *testing.T) {
	var progress *discordgo.ApplicationCommandOption
	for _, option := range lockCommand().Options {
		if option.Name == "progress" {
			progress = option
			break
		}
	}
	if progress == nil {
		t.Fatal("lock command has no progress subcommand")
	}
	if progress.Description == "" {
		t.Fatal("progress subcommand has no description")
	}
	options := make(map[string]*discordgo.ApplicationCommandOption)
	for _, option := range progress.Options {
		options[option.Name] = option
	}
	for _, name := range []string{"ref", "days", "public"} {
		if options[name] == nil {
			t.Errorf("progress is missing the %s option", name)
		}
	}
	if options["days"].Type != discordgo.ApplicationCommandOptionInteger {
		t.Errorf("days type = %v, want integer", options["days"].Type)
	}
	if options["ref"].Autocomplete != true {
		t.Error("ref should autocomplete")
	}
}

func progressNewestFirst(events []cs.LogEntry) []cs.LogEntry {
	out := make([]cs.LogEntry, len(events))
	for idx := range events {
		out[idx] = events[len(events)-1-idx]
	}
	return out
}

func setProgressTestEmojis(t *testing.T) {
	t.Helper()
	ids := map[string]string{applicationEmojiBlank: "test-blank"}
	for _, name := range cardEmojiNames {
		ids[name] = "test-" + name
	}
	setApplicationEmojiIDs(ids)
	t.Cleanup(func() { setApplicationEmojiIDs(nil) })
}

func TestBuildProgressReport(t *testing.T) {
	setProgressTestEmojis(t)
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	lock := progressLock(nil, true, now)
	lock.CardCount = 226
	lock.GreensRequired = 3

	events := []cs.LogEntry{
		{Timestamp: progressTime(25, 10), EventType: 39},
		{Timestamp: progressTime(26, 10), EventType: 6, Card: "d", Actor: 2},
		{Timestamp: progressTime(27, 10), EventType: 6, Card: "r", Actor: 2},
	}
	observations := []store.LockObservation{
		progressObservation(progressTime(26, 9), 163, "gr"),
		progressObservation(progressTime(26, 11), 227, "grd"),
		progressObservation(progressTime(27, 11), 226, "grdr"),
	}
	report := buildProgressReport(&progressTarget{running: lock}, progressNewestFirst(events), observations, false, 0, now, time.UTC, "")
	for _, want := range []string{
		"**Progress**",
		"What's left",
		"red/yellow",
		"Greens 0",
		"Reds",
		"163 -> 227",
		"+65 red/yellow",
		"97 other",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report missing %q:\n%s", want, report)
		}
	}
}

func TestBuildProgressReportPreviousDoubleIsUnknown(t *testing.T) {
	setProgressTestEmojis(t)
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	recent := &cs.RecentLock{LockID: "old", LockName: "Old lock"}
	events := []cs.LogEntry{
		{Timestamp: progressTime(25, 10), EventType: 39},
		{Timestamp: progressTime(25, 11), EventType: 6, Card: "d", Actor: 2},
	}
	report := buildProgressReport(&progressTarget{previous: recent}, progressNewestFirst(events), nil, false, 0, now, time.UTC, "")
	if !strings.Contains(report, "counts around this draw were not stored") {
		t.Errorf("previous double was not marked unknown:\n%s", report)
	}
}

func TestProgressResetWithoutFollowingDraws(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	lock := progressLock(cs.Deck{cs.CardGreen: 2, cs.CardRed: 1}, false, now)
	lock.CardCount = 3
	events := []cs.LogEntry{
		{Timestamp: progressTime(25, 10), EventType: 39},
		{Timestamp: progressTime(25, 11), EventType: 6, Card: "g", Actor: 2},
		{Timestamp: progressTime(26, 10), EventType: 9},
	}
	infos := make([]progressEventInfo, len(events))
	ends, _ := progressStates(lock, events, infos, nil, now, time.UTC)
	if day1 := ends["2026-11-25"]; !day1.totalExact || day1.total != 2 {
		t.Fatalf("day before reset = %+v, want 2 exact cards", day1)
	}
	if today := ends["2026-11-27"]; !today.totalExact || today.total != 3 {
		t.Fatalf("today = %+v, want the restored 3-card deck", today)
	}
}

func TestObserveLockStoresHiddenCountOnly(t *testing.T) {
	ctx := context.Background()
	st, _ := openAccountTestStore(t)
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	f := &Feature{store: st, now: func() time.Time { return now }}

	lock := &cs.LoadedLock{
		ID:        "lock",
		Type:      "card",
		Hidden:    true,
		CardCount: 42,
		Deck:      cs.Deck{cs.CardGreen: 10},
	}
	f.observeLock(ctx, lock)

	observations, err := st.LockObservations(ctx, "lock", time.Time{})
	if err != nil {
		t.Fatalf("LockObservations: %v", err)
	}
	if len(observations) != 1 {
		t.Fatalf("observations = %d, want 1", len(observations))
	}
	got := observations[0]
	if got.CardCount != 42 || got.DeckTotal != 42 {
		t.Fatalf("counts = %d/%d, want 42/42", got.CardCount, got.DeckTotal)
	}
	if got.DeckJSON != "" {
		t.Fatalf("hidden deck faces were stored: %q", got.DeckJSON)
	}
	if !got.Hidden {
		t.Fatal("hidden flag was not stored")
	}
}

func TestProgressRealDoubleSession(t *testing.T) {
	now := time.Date(2026, 11, 28, 0, 30, 0, 0, time.UTC)
	lock := progressLock(nil, true, now)
	lock.CardCount = 179
	lock.GreensRequired = 10000
	lock.Regularity = 60
	lock.LoadTime = cs.Time{Time: time.Date(2026, 11, 26, 16, 22, 31, 0, time.UTC)}
	lock.LastResetTime = lock.LoadTime

	events := []cs.LogEntry{
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 2, 0, time.UTC)}, EventType: 6, Card: "y", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 4, 0, time.UTC)}, EventType: 6, Card: "g", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 6, 0, time.UTC)}, EventType: 6, Card: "2", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 8, 0, time.UTC)}, EventType: 6, Card: "g", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 9, 0, time.UTC)}, EventType: 6, Card: "g", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 11, 0, time.UTC)}, EventType: 6, Card: "g", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 12, 0, time.UTC)}, EventType: 6, Card: "3", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 17, 0, time.UTC)}, EventType: 6, Card: "o", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 19, 0, time.UTC)}, EventType: 6, Card: "3", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 21, 0, time.UTC)}, EventType: 6, Card: "g", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 23, 0, time.UTC)}, EventType: 6, Card: "g", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 25, 0, time.UTC)}, EventType: 6, Card: "1", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 27, 0, time.UTC)}, EventType: 6, Card: "o", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 29, 0, time.UTC)}, EventType: 6, Card: "1", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 32, 0, time.UTC)}, EventType: 6, Card: "2", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 34, 0, time.UTC)}, EventType: 6, Card: "r", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 1, 31, 16, 0, time.UTC)}, EventType: 6, Card: "w", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 1, 31, 18, 0, time.UTC)}, EventType: 6, Card: "d", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 1, 31, 22, 0, time.UTC)}, EventType: 6, Card: "g", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 1, 31, 24, 0, time.UTC)}, EventType: 6, Card: "g", Actor: 2},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 1, 31, 25, 0, time.UTC)}, EventType: 6, Card: "r", Actor: 2},
	}
	observations := []store.LockObservation{
		progressObservation(cs.Time{Time: time.Date(2026, 11, 27, 0, 23, 35, 0, time.UTC)}, 163, ""),
		progressObservation(cs.Time{Time: time.Date(2026, 11, 27, 1, 31, 16, 0, time.UTC)}, 160, ""),
		progressObservation(cs.Time{Time: time.Date(2026, 11, 27, 1, 31, 19, 0, time.UTC)}, 230, ""),
		progressObservation(cs.Time{Time: time.Date(2026, 11, 28, 0, 6, 12, 0, time.UTC)}, 179, ""),
	}
	infos := make([]progressEventInfo, len(events))
	ends, _ := progressStates(lock, events, infos, observations, now, time.UTC)

	info := infos[17]
	if !info.hasDouble || !info.exact {
		t.Fatalf("double info = %+v, want an exact anchor", info)
	}
	if info.before != 160 || info.after != 230 || info.double != 71 || info.other != 88 {
		t.Fatalf("double info = %+v, want 160 -> 230, added 71, other 88", info)
	}
	state := ends["2026-11-28"]
	if !state.totalExact || state.total != 179 {
		t.Fatalf("current total = %+v, want 179", state)
	}
	if !state.redYellowExact || state.redYellow != 141 {
		t.Fatalf("current red/yellow = %+v, want 141", state)
	}
	text := progressStateText(lock, state)
	if !strings.Contains(text, "8/?") {
		t.Errorf("green tally = %q, want 8/?", text)
	}
	if strings.Contains(text, "All greens required") || strings.Contains(text, "Other cards include") {
		t.Errorf("state still contains noisy copy: %q", text)
	}
	forecast := progressForecastText(lock, state, events, observations, infos, now)
	if !strings.Contains(forecast, "Greens left: ~") || !strings.Contains(forecast, "Estimate remaining time:") {
		t.Errorf("forecast = %q", forecast)
	}
}

func TestProgressExplicitEditsAreSigned(t *testing.T) {
	events := []cs.LogEntry{
		{EventType: 15, Card: "r", Amount: 3, Actor: 1},
		{EventType: 16, Card: "g", Amount: 1, Actor: 1},
	}
	tally := tallyProgressDay(events, []progressEventInfo{{}, {}})
	text := tally.detailText(nil)
	if !strings.Contains(text, "Added: "+cardEmojiMarkup(cs.CardRed)+" +3") {
		t.Errorf("added line is not signed:\n%s", text)
	}
	if !strings.Contains(text, "Removed: "+cardEmojiMarkup(cs.CardGreen)+" -1") {
		t.Errorf("removed line is not signed:\n%s", text)
	}
}

func TestProgressMaxTimeUsesConsumingCards(t *testing.T) {
	lock := &cs.LoadedLock{Type: "card", Regularity: 60}
	state := progressDeckState{
		total:        6,
		totalExact:   true,
		cards:        cs.Deck{cs.CardRed: 3, cs.CardGreen: 2, cs.CardStun: 1},
		greensNeeded: 1,
		greensExact:  true,
		greens:       2,
	}
	remaining, ok := progressMaxTime(lock, state, nil, nil, time.Now())
	if !ok || remaining != 4*time.Hour {
		t.Fatalf("max time = %s/%t, want 4h", remaining, ok)
	}

	lock.ReadyToUnlock = true
	if _, ok := progressMaxTime(lock, state, nil, nil, time.Now()); ok {
		t.Fatal("a ready lock should have no max time")
	}
	lock.ReadyToUnlock = false
	lock.Regularity = 0
	if _, ok := progressMaxTime(lock, state, nil, nil, time.Now()); ok {
		t.Fatal("a lock without an interval should have no max time")
	}
}

func TestProgressMaxTimeAddsKnownStunLoss(t *testing.T) {
	lock := &cs.LoadedLock{Type: "card", Regularity: 60}
	state := progressDeckState{
		total:        3,
		totalExact:   true,
		cards:        cs.Deck{cs.CardRed: 2, cs.CardGreen: 1},
		greensNeeded: 1,
		greensExact:  true,
		greens:       1,
	}
	events := []cs.LogEntry{{Timestamp: cs.Time{Time: time.Now()}, EventType: 6, Card: "t"}}
	infos := []progressEventInfo{{hasStun: true, stunExact: true, drawsLost: 6}}
	remaining, ok := progressMaxTime(lock, state, events, infos, time.Now())
	if !ok || remaining != 8*time.Hour {
		t.Fatalf("max time = %s/%t, want 8h after a 6 draw stun loss", remaining, ok)
	}
}

func TestProgressStunInfos(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	lock := &cs.LoadedLock{Type: "card", Regularity: 60, MaxPicks: 10, LoadTime: cs.Time{Time: now.Add(-8 * time.Hour)}}
	events := []cs.LogEntry{
		{Timestamp: cs.Time{Time: now.Add(-8 * time.Hour)}, EventType: 39},
		{Timestamp: cs.Time{Time: now.Add(-time.Hour)}, EventType: 6, Card: "t", Actor: 2},
	}
	observations := []store.LockObservation{
		{LockID: "lock", ObservedAt: now.Add(-time.Hour - 2*time.Second), Picks: 7},
		{LockID: "lock", ObservedAt: now.Add(-time.Hour + 2*time.Second), Picks: 0},
	}
	infos := make([]progressEventInfo, len(events))
	progressStunInfos(lock, events, observations, infos)
	if !infos[1].hasStun || !infos[1].stunExact || infos[1].drawsLost != 6 {
		t.Fatalf("exact stun info = %+v, want 6 lost draws", infos[1])
	}

	infos = make([]progressEventInfo, len(events))
	progressStunInfos(lock, events, nil, infos)
	if !infos[1].hasStun || infos[1].stunExact {
		t.Fatalf("stun without observations = %+v, want unknown", infos[1])
	}
}

func TestProgressForecastText(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	lock := &cs.LoadedLock{Type: "card", Regularity: 60}

	hidden := progressDeckState{total: 10, totalExact: true, redYellow: 5, redYellowExact: true, greensNeeded: 2}
	text := progressForecastText(lock, hidden, []cs.LogEntry{
		{Timestamp: cs.Time{Time: now.Add(-time.Hour)}, EventType: 6, Card: "g"},
		{Timestamp: cs.Time{Time: now.Add(-30 * time.Minute)}, EventType: 6, Card: "f"},
	}, nil, nil, now)
	for _, want := range []string{"Greens left: ~3", "Estimate remaining time: 5hrs"} {
		if !strings.Contains(text, want) {
			t.Errorf("hidden forecast missing %q:\n%s", want, text)
		}
	}
	for _, bad := range []string{"double up", "reset", "not reachable"} {
		if strings.Contains(text, bad) {
			t.Errorf("hidden forecast contains %q:\n%s", bad, text)
		}
	}

	visible := progressDeckState{
		total:          10,
		totalExact:     true,
		redYellow:      5,
		redYellowExact: true,
		greens:         2,
		greensExact:    true,
		greensNeeded:   2,
		cards:          cs.Deck{cs.CardRed: 3, cs.CardGreen: 2, cs.CardFreeze: 1, cs.CardReset: 1, cs.CardYellow: 2, cs.CardGoAgain: 1},
	}
	text = progressForecastText(lock, visible, nil, nil, nil, now)
	for _, want := range []string{"Greens left: 2", "Estimate remaining time: 4hrs"} {
		if !strings.Contains(text, want) {
			t.Errorf("visible forecast missing %q:\n%s", want, text)
		}
	}
}

func TestProgressStunDrawsUsed(t *testing.T) {
	setProgressTestEmojis(t)
	events := []cs.LogEntry{
		{EventType: 6, Card: "g", Actor: 2},
		{EventType: 6, Card: "r", Actor: 2},
		{EventType: 6, Card: "t", Actor: 2},
		{EventType: 6, Card: "2", Actor: 2},
		{EventType: 6, Card: "d", Actor: 2},
		{EventType: 6, Card: "o", Actor: 2},
		{EventType: 6, Card: "f", Actor: 2},
	}
	infos := make([]progressEventInfo, len(events))
	infos[2] = progressEventInfo{hasStun: true, stunExact: true, drawsLost: 3}
	tally := tallyProgressDay(events, infos)
	if tally.drawsUsed != 3 {
		t.Fatalf("draws used = %d, want red, stun, and freeze", tally.drawsUsed)
	}
	text := tally.detailText(&cs.LoadedLock{Regularity: 60})
	if !strings.Contains(text, cardEmojiMarkup(cs.CardStun)+" -3 draws (+3hrs).") {
		t.Fatalf("detail text = %q", text)
	}
	if strings.Contains(text, "⚡") {
		t.Fatalf("detail text still uses the zap character: %q", text)
	}
}

func TestCardConsumesDraw(t *testing.T) {
	consumers := []cs.Card{cs.CardRed, cs.CardSticky, cs.CardFreeze, cs.CardArctic, cs.CardStun}
	for _, card := range consumers {
		if !cardConsumesDraw(card) {
			t.Errorf("%s should consume a draw", card)
		}
	}
	for _, card := range []cs.Card{cs.CardGreen, cs.CardYellow, cs.CardYellowP1, cs.CardDoubleUp, cs.CardReset, cs.CardDice, cs.CardPink, cs.CardGoAgain} {
		if cardConsumesDraw(card) {
			t.Errorf("%s should not consume a draw", card)
		}
	}
}

func TestProgressCannotFinishWhenGreensExceedDeck(t *testing.T) {
	lock := &cs.LoadedLock{Type: "card", Regularity: 60, GreensRequired: 100}
	state := progressDeckState{
		total:          3,
		totalExact:     true,
		redYellow:      1,
		redYellowExact: true,
		greens:         1,
		greensExact:    true,
		greensNeeded:   99,
	}
	if progressCanFinish(lock, state) {
		t.Fatal("an impossible green requirement should not be reported as reachable")
	}
	text := progressForecastText(lock, state, nil, nil, nil, time.Now())
	if strings.Contains(text, "Estimate remaining time") || strings.Contains(text, "not reachable") {
		t.Fatalf("impossible forecast should omit the time line: %q", text)
	}
}

func TestProgressDaysUseMemberZone(t *testing.T) {
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	events := []cs.LogEntry{
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 26, 23, 30, 0, 0, time.UTC)}, EventType: 6, Card: "g"},
		{Timestamp: cs.Time{Time: time.Date(2026, 11, 27, 0, 30, 0, 0, time.UTC)}, EventType: 6, Card: "r"},
	}
	infos := make([]progressEventInfo, len(events))
	empty := func() map[string]progressDeckState { return map[string]progressDeckState{} }

	utcDays := progressDays(events, infos, empty(), empty(), now, time.UTC, 0)
	if len(utcDays) != 2 {
		t.Fatalf("UTC days = %d, want 2", len(utcDays))
	}

	// 23:30 UTC is already the next morning in Tokyo, so both draws share a day.
	tokyoDays := progressDays(events, infos, empty(), empty(), now, tokyo, 0)
	if len(tokyoDays) != 1 {
		t.Fatalf("Tokyo days = %d, want 1", len(tokyoDays))
	}
	if tokyoDays[0].key != "2026-11-27" {
		t.Errorf("Tokyo day key = %q, want 2026-11-27", tokyoDays[0].key)
	}
	if !tokyoDays[0].isToday {
		t.Error("Tokyo day is not marked as today")
	}

	// The days window follows the member's calendar too.
	limited := progressDays(events, infos, empty(), empty(), now, tokyo, 1)
	if len(limited) != 1 || limited[0].key != "2026-11-27" {
		t.Fatalf("limited Tokyo days = %+v", limited)
	}

	if progressZoneNote(time.UTC) != "" {
		t.Errorf("UTC note = %q, want empty", progressZoneNote(time.UTC))
	}
	if note := progressZoneNote(tokyo); !strings.Contains(note, "Asia/Tokyo") {
		t.Errorf("Tokyo note = %q", note)
	}
}

func TestProgressYellowProjectionVisible(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	lock := &cs.LoadedLock{Type: "card", Regularity: 60}
	state := progressDeckState{
		total:          6,
		totalExact:     true,
		redYellow:      5,
		redYellowExact: true,
		greens:         1,
		greensExact:    true,
		greensNeeded:   1,
		cards:          cs.Deck{cs.CardRed: 3, cs.CardGreen: 1, cs.CardYellowP2: 2},
	}
	projected, ok := progressYellowProjection(lock, state, nil, now)
	if !ok || projected != 4 {
		t.Fatalf("yellow projection = %d/%t, want +4", projected, ok)
	}
	remaining, ok := progressMaxTime(lock, state, nil, nil, now)
	if !ok || remaining != 7*time.Hour {
		t.Fatalf("max time = %s/%t, want 7h including yellow reds", remaining, ok)
	}

	state.cards = cs.Deck{cs.CardRed: 5, cs.CardGreen: 1, cs.CardYellowM2: 2}
	state.total = 8
	state.redYellow = 7
	projected, ok = progressYellowProjection(lock, state, nil, now)
	if !ok || projected != -4 {
		t.Fatalf("negative yellow projection = %d/%t, want -4", projected, ok)
	}
	remaining, ok = progressMaxTime(lock, state, nil, nil, now)
	if !ok || remaining != 1*time.Hour {
		t.Fatalf("max time = %s/%t, want 1h after red removal", remaining, ok)
	}
}

func TestProgressYellowProjectionUnknownUsesKnownAverage(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	lock := &cs.LoadedLock{Type: "card", Regularity: 60}
	state := progressDeckState{
		total:          6,
		totalExact:     true,
		redYellow:      5,
		redYellowExact: true,
		greens:         1,
		greensExact:    true,
		greensNeeded:   1,
		cards:          cs.Deck{cs.CardRed: 2, cs.CardGreen: 1, cs.CardYellowP2: 1, cs.CardYellowRN: 2},
	}
	projected, ok := progressYellowProjection(lock, state, nil, now)
	if !ok || projected != 6 {
		t.Fatalf("projection = %d/%t, want +6", projected, ok)
	}
}

func TestProgressYellowProjectionHidden(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	lock := &cs.LoadedLock{Type: "card", Regularity: 60}
	state := progressDeckState{
		total:          10,
		totalExact:     true,
		redYellow:      5,
		redYellowExact: true,
		greensNeeded:   2,
	}
	events := []cs.LogEntry{
		{Timestamp: cs.Time{Time: now.Add(-3 * time.Hour)}, EventType: 6, Card: "r"},
		{Timestamp: cs.Time{Time: now.Add(-2 * time.Hour)}, EventType: 6, Card: "2"},
		{Timestamp: cs.Time{Time: now.Add(-time.Hour)}, EventType: 6, Card: "1"},
	}
	projected, ok := progressYellowProjection(lock, state, events, now)
	if !ok || projected != 5 {
		t.Fatalf("hidden projection = %d/%t, want +5", projected, ok)
	}
}

func TestProgressYellowProjectionWithoutKnownYellow(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	lock := &cs.LoadedLock{Type: "card", Regularity: 60}
	state := progressDeckState{
		total:          5,
		totalExact:     true,
		redYellow:      4,
		redYellowExact: true,
		greens:         1,
		greensExact:    true,
		greensNeeded:   1,
		cards:          cs.Deck{cs.CardRed: 1, cs.CardGreen: 1, cs.CardYellowRN: 3},
	}
	if projected, ok := progressYellowProjection(lock, state, nil, now); !ok || projected != 0 {
		t.Fatalf("projection without a known effect = %d/%t, want 0", projected, ok)
	}
}

func TestProgressFreezeWindows(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	lock := &cs.LoadedLock{Type: "card", Regularity: 60}
	at := func(day, hour, minute int) cs.Time {
		return cs.Time{Time: time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC)}
	}
	events := []cs.LogEntry{
		{Timestamp: at(1, 0, 0), EventType: 2},
		{Timestamp: at(1, 2, 0), EventType: 3},
		{Timestamp: at(1, 8, 0), EventType: 6, Card: "f"},
		{Timestamp: at(1, 8, 30), EventType: 6, Card: "r"},
		{Timestamp: at(1, 10, 0), EventType: 6, Card: "f"},
		{Timestamp: at(1, 13, 0), EventType: 6, Card: "r"},
		{Timestamp: at(1, 20, 0), EventType: 6, Card: "t"},
		{Timestamp: at(2, 3, 0), EventType: 6, Card: "g"},
	}
	windows := progressFreezeWindows(lock, events, now)
	if len(windows) != 4 {
		t.Fatalf("freeze windows = %d, want 4: %+v", len(windows), windows)
	}
	want := []struct {
		duration time.Duration
		exact    bool
	}{
		{2 * time.Hour, true},
		{2 * time.Hour, false},
		{3 * time.Hour, false},
		{4 * time.Hour, false},
	}
	for idx, expected := range want {
		got := windows[idx]
		if got.end.Sub(got.start) != expected.duration || got.exact != expected.exact {
			t.Errorf("window %d = %s exact=%t, want %s exact=%t",
				idx, got.end.Sub(got.start), got.exact, expected.duration, expected.exact)
		}
	}
}

func TestProgressFreezeOngoingUsesNow(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	start := now.Add(-time.Hour)
	lock := &cs.LoadedLock{Type: "card", Regularity: 60, FrozenByCard: true}
	events := []cs.LogEntry{{Timestamp: cs.Time{Time: start}, EventType: 6, Card: "f"}}
	windows := progressFreezeWindows(lock, events, now)
	if len(windows) != 1 {
		t.Fatalf("freeze windows = %+v, want one", windows)
	}
	if windows[0].exact || !windows[0].start.Equal(start) || !windows[0].end.Equal(now) {
		t.Fatalf("ongoing freeze = %+v, want %s to now", windows[0], start)
	}
}

func TestProgressApplyFrozenSplitsAtMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	start := time.Date(2026, 11, 28, 22, 0, 0, 0, loc)
	end := time.Date(2026, 11, 29, 2, 0, 0, 0, loc)
	days := []progressDay{{key: "2026-11-28"}, {key: "2026-11-29"}}
	progressApplyFrozen(days, []progressFreezeWindow{{start: start, end: end}}, loc)
	for idx := range days {
		if days[idx].frozen != 2*time.Hour || !days[idx].frozenEstimated {
			t.Errorf("day %s frozen = %s estimated=%t, want 2hrs estimated",
				days[idx].key, days[idx].frozen, days[idx].frozenEstimated)
		}
	}
}

func TestProgressDayShowsFrozenTime(t *testing.T) {
	setProgressTestEmojis(t)
	day := progressDay{
		key:             "2026-11-28",
		frozen:          3*time.Hour + 9*time.Minute,
		frozenEstimated: true,
	}
	text := progressDayText(day, &cs.LoadedLock{Regularity: 60})
	want := cardEmojiMarkup(cs.CardFreeze) + " Frozen: ~3hrs 9min."
	if !strings.Contains(text, want) {
		t.Fatalf("day text missing %q:\n%s", want, text)
	}
}

func TestProgressDayOmitsReturnedAndKeepsRemoved(t *testing.T) {
	setProgressTestEmojis(t)
	events := []cs.LogEntry{
		{EventType: 6, Card: "a", Actor: 2},
		{EventType: 6, Card: "s", Actor: 2},
		{EventType: 16, Card: "t", Amount: 1, Actor: 1},
	}
	text := tallyProgressDay(events, nil).detailText(nil)
	if strings.Contains(text, "Returned") {
		t.Fatalf("detail text still has a returned line:\n%s", text)
	}
	want := "Removed: " + cardEmojiMarkup(cs.CardStun) + " -1"
	if !strings.Contains(text, want) {
		t.Fatalf("detail text missing %q:\n%s", want, text)
	}
}

func TestProgressFreezeWindowsRealSession(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	parse := func(value string) cs.Time {
		at, err := time.Parse(time.RFC3339, value)
		if err != nil {
			t.Fatalf("Parse(%q): %v", value, err)
		}
		return cs.Time{Time: at}
	}
	events := []cs.LogEntry{
		{Timestamp: parse("2026-11-26T18:24:36Z"), EventType: 6, Card: "f"},
		{Timestamp: parse("2026-11-26T21:33:49Z"), EventType: 6, Card: "3"},
		{Timestamp: parse("2026-11-27T16:23:41Z"), EventType: 6, Card: "t"},
		{Timestamp: parse("2026-11-27T22:06:00Z"), EventType: 6, Card: "1"},
		{Timestamp: parse("2026-11-28T13:01:35Z"), EventType: 6, Card: "f"},
		{Timestamp: parse("2026-11-28T16:29:44Z"), EventType: 6, Card: "r"},
		{Timestamp: parse("2026-11-28T16:29:49Z"), EventType: 6, Card: "t"},
		{Timestamp: parse("2026-11-28T19:30:38Z"), EventType: 6, Card: "g"},
		{Timestamp: parse("2026-11-29T03:19:44Z"), EventType: 6, Card: "a"},
		{Timestamp: parse("2026-11-29T07:41:52Z"), EventType: 6, Card: "r"},
		{Timestamp: parse("2026-11-29T14:48:05Z"), EventType: 6, Card: "f"},
		{Timestamp: parse("2026-11-29T18:33:34Z"), EventType: 6, Card: "3"},
	}
	now := time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC)
	lock := &cs.LoadedLock{Type: "card", Regularity: 60}
	days := []progressDay{
		{key: "2026-11-26"}, {key: "2026-11-27"},
		{key: "2026-11-28"}, {key: "2026-11-29"},
	}
	progressApplyFrozen(days, progressFreezeWindows(lock, events, now), loc)

	want := map[string]time.Duration{
		"2026-11-26": 3*time.Hour + 9*time.Minute + 13*time.Second,
		"2026-11-27": 4 * time.Hour,
		"2026-11-28": 8*time.Hour + 9*time.Minute + 14*time.Second,
		"2026-11-29": 6*time.Hour + 5*time.Minute + 13*time.Second,
	}
	for _, day := range days {
		if day.frozen != want[day.key] || !day.frozenEstimated {
			t.Errorf("day %s frozen = %s estimated=%t, want %s estimated",
				day.key, day.frozen, day.frozenEstimated, want[day.key])
		}
	}
}
