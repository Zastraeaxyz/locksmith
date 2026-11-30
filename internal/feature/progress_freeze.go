package feature

// Freeze time in the progress report. A keyholder freeze has exact start and
// end events. A card freeze starts at the card draw, but ChastiSafe hides its
// length and only promises 2 to 4 draw intervals. The report uses the next draw
// as the estimate and clamps it to that window. Freeze windows split at local
// midnight so each day shows only the hours spent frozen on that day.

import (
	"time"

	cs "github.com/zastraeaxyz/chastisafe-go"
)

const (
	// progressFreezeMinFactor is the shortest a card freeze can hold.
	progressFreezeMinFactor = 2
	// progressFreezeMaxFactor is the longest a card freeze can hold.
	progressFreezeMaxFactor = 4
	// progressFreezeBatchGrace keeps a card logged in the same auto-draw batch
	// from ending the freeze at once.
	progressFreezeBatchGrace = 5 * time.Second
)

// progressFreezeWindow is one stretch of frozen time.
type progressFreezeWindow struct {
	start time.Time
	end   time.Time
	exact bool
}

// progressFreezeWindows finds keyholder and card freezes in draw order.
func progressFreezeWindows(lock *cs.LoadedLock, events []cs.LogEntry, now time.Time) []progressFreezeWindow {
	var interval time.Duration
	if lock != nil && lock.Regularity > 0 {
		interval = time.Duration(lock.Regularity) * time.Minute
	}

	var (
		out            []progressFreezeWindow
		coveredUntil   time.Time
		pendingKeyhold time.Time
	)
	for idx, entry := range events {
		at := entry.Timestamp.Time
		if at.IsZero() || at.After(now) {
			break
		}
		if !coveredUntil.IsZero() && at.Before(coveredUntil) {
			continue
		}
		switch entry.EventType {
		case 2:
			if pendingKeyhold.IsZero() {
				pendingKeyhold = at
			}
		case 3:
			if pendingKeyhold.IsZero() {
				continue
			}
			out = append(out, progressFreezeWindow{start: pendingKeyhold, end: at, exact: true})
			coveredUntil = at
			pendingKeyhold = time.Time{}
		case 6:
			if interval <= 0 || !pendingKeyhold.IsZero() {
				continue
			}
			card, ok := progressDrawCard(entry)
			if !ok || !progressCardFreezes(card) {
				continue
			}
			end, exact, ongoing := progressCardFreezeEnd(events, idx, at, interval, now)
			if end.IsZero() {
				continue
			}
			if !exact && !ongoing {
				shortest := at.Add(time.Duration(progressFreezeMinFactor) * interval)
				longest := at.Add(time.Duration(progressFreezeMaxFactor) * interval)
				if end.Before(shortest) {
					end = shortest
				}
				if end.After(longest) {
					end = longest
				}
			}
			out = append(out, progressFreezeWindow{start: at, end: end, exact: exact})
			if end.After(coveredUntil) {
				coveredUntil = end
			}
		}
	}
	if !pendingKeyhold.IsZero() && lock != nil && lock.IsFrozen() && lock.FrozenByKeyholder {
		out = append(out, progressFreezeWindow{start: pendingKeyhold, end: now})
	}
	return out
}

// progressCardFreezeEnd finds the first unfreeze marker after a card draw. An
// unfreeze event is exact. A later draw bounds the freeze at that moment. With
// no marker, an active freeze runs to now and an old one falls back to the
// longest a card freeze can hold.
func progressCardFreezeEnd(events []cs.LogEntry, idx int, start time.Time, interval time.Duration, now time.Time) (time.Time, bool, bool) {
	keyholder := false
	for j := idx + 1; j < len(events); j++ {
		entry := events[j]
		at := entry.Timestamp.Time
		if at.IsZero() || at.After(now) {
			break
		}
		switch entry.EventType {
		case 2:
			keyholder = true
		case 3:
			return at, true, false
		case 6:
			if !keyholder && at.After(start.Add(progressFreezeBatchGrace)) {
				return at, false, false
			}
		}
	}
	longest := start.Add(time.Duration(progressFreezeMaxFactor) * interval)
	if now.After(start) && !now.After(longest) {
		return now, false, true
	}
	return longest, false, false
}

// progressCardFreezes reports whether a drawn card freezes the lock.
func progressCardFreezes(card cs.Card) bool {
	switch card {
	case cs.CardFreeze, cs.CardArctic, cs.CardStun, cs.CardDice:
		return true
	default:
		return false
	}
}

// progressApplyFrozen sums the frozen overlap for each day in loc.
func progressApplyFrozen(days []progressDay, windows []progressFreezeWindow, loc *time.Location) {
	if loc == nil {
		loc = time.UTC
	}
	for idx := range days {
		dayStart, err := time.ParseInLocation(progressDayLayout, days[idx].key, loc)
		if err != nil {
			continue
		}
		dayEnd := dayStart.AddDate(0, 0, 1)
		for _, window := range windows {
			start := window.start
			if start.Before(dayStart) {
				start = dayStart
			}
			end := window.end
			if end.After(dayEnd) {
				end = dayEnd
			}
			if !end.After(start) {
				continue
			}
			days[idx].frozen += end.Sub(start)
			if !window.exact {
				days[idx].frozenEstimated = true
			}
		}
	}
}
