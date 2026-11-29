package feature

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	cs "github.com/zastraeaxyz/chastisafe-go"

	"locksmith/internal/bot"
)

// streakGap is how long a member may go unlocked without breaking a streak.
const streakGap = 24 * time.Hour

func statsCommand() *discordgo.ApplicationCommand {
	return &discordgo.ApplicationCommand{
		Name:        "stats",
		Description: "Show your total locked time, longest lock, and longest streak",
		Options: []*discordgo.ApplicationCommandOption{
			{
				Type:        discordgo.ApplicationCommandOptionBoolean,
				Name:        "public",
				Description: "Post the reply publicly instead of privately",
				Required:    false,
			},
		},
	}
}

// lockSpan is one counted lock interval. A running lock ends at the command's
// now time.
type lockSpan struct {
	name  string
	start time.Time
	end   time.Time
	live  bool
}

// lockStats is the answer /stats renders.
type lockStats struct {
	locks       int
	total       time.Duration
	longest     time.Duration
	longestName string
	longestLive bool
	streak      time.Duration
}

// handleStatsCommand totals the caller's locks and reports their longest lock
// and longest streak.
func (f *Feature) handleStatsCommand(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	userID := bot.UserID(i)
	if userID == "" {
		return bot.ReplyEphemeral(s, i, "I cannot tell who you are.")
	}
	public := boolOption(i.ApplicationCommandData().Options, "public")
	if err := bot.Defer(s, i, !public); err != nil {
		return err
	}

	client, cred, err := f.clientFor(ctx, userID)
	if err != nil {
		return bot.EditChunks(s, i, f.apiFailure(ctx, userID, err), !public)
	}
	loaded, err := client.Loaded(ctx)
	if err != nil {
		return bot.EditChunks(s, i, f.apiFailure(ctx, userID, err), !public)
	}
	recent, err := client.Recent(ctx)
	if err != nil {
		return bot.EditChunks(s, i, f.apiFailure(ctx, userID, err), !public)
	}

	stats := newLockStats(ownLocks(loaded, cred.ChastiSafeID), recent, f.now())
	return bot.EditChunks(s, i, renderLockStats(stats), !public)
}

// newLockStats builds the totals from the member's running and completed locks.
// TEST and abandoned locks are left out of the totals.
func newLockStats(active []cs.LoadedLock, past []cs.RecentLock, now time.Time) lockStats {
	spans := make([]lockSpan, 0, len(active)+len(past))
	for idx := range active {
		if span, ok := activeLockSpan(&active[idx], now); ok {
			spans = append(spans, span)
		}
	}
	for idx := range past {
		if span, ok := pastLockSpan(&past[idx]); ok {
			spans = append(spans, span)
		}
	}

	var stats lockStats
	stats.locks = len(spans)
	for _, span := range spans {
		duration := span.end.Sub(span.start)
		stats.total += duration
		if duration > stats.longest {
			stats.longest = duration
			stats.longestName = span.name
			stats.longestLive = span.live
		}
	}
	stats.streak = longestStreak(spans)
	return stats
}

func activeLockSpan(lock *cs.LoadedLock, now time.Time) (lockSpan, bool) {
	if lock == nil {
		return lockSpan{}, false
	}
	start := lock.LoadTime.Time
	if start.IsZero() {
		return lockSpan{}, false
	}
	end := now
	if end.Before(start) {
		end = start
	}
	return lockSpan{
		name:  strings.TrimSpace(lock.LockName),
		start: start,
		end:   end,
		live:  true,
	}, true
}

func pastLockSpan(lock *cs.RecentLock) (lockSpan, bool) {
	if lock == nil {
		return lockSpan{}, false
	}
	if lock.LockPurpose == cs.PurposeTest || lock.UnlockReason == cs.UnlockReasonAbandoned {
		return lockSpan{}, false
	}
	start := lock.LoadTime.Time
	if start.IsZero() {
		return lockSpan{}, false
	}
	end := lock.UnlockTime.Time
	if end.IsZero() {
		if lock.LockDuration <= 0 {
			return lockSpan{}, false
		}
		end = start.Add(time.Duration(lock.LockDuration) * time.Second)
	}
	if end.Before(start) {
		end = start
	}
	return lockSpan{
		name:  strings.TrimSpace(lock.LockName),
		start: start,
		end:   end,
	}, true
}

// longestStreak joins locks that start within streakGap of the previous one
// ending and returns the longest joined run.
func longestStreak(spans []lockSpan) time.Duration {
	if len(spans) == 0 {
		return 0
	}

	sorted := append([]lockSpan(nil), spans...)
	sort.SliceStable(sorted, func(a, b int) bool {
		return sorted[a].start.Before(sorted[b].start)
	})

	var longest time.Duration
	chainStart, chainEnd := sorted[0].start, sorted[0].end
	flush := func() {
		if joined := chainEnd.Sub(chainStart); joined > longest {
			longest = joined
		}
	}
	for _, span := range sorted[1:] {
		if span.start.Sub(chainEnd) <= streakGap {
			if span.end.After(chainEnd) {
				chainEnd = span.end
			}
			continue
		}
		flush()
		chainStart, chainEnd = span.start, span.end
	}
	flush()
	return longest
}

func renderLockStats(stats lockStats) string {
	if stats.locks == 0 {
		return "You have no completed or active locks to report. TEST and abandoned locks are not counted."
	}

	var b strings.Builder
	b.WriteString("**Your lock stats**\n")
	fmt.Fprintf(&b, "Total time locked: **%s**\n", elapsedLabel(stats.total))

	longest := "Longest lock: **" + elapsedLabel(stats.longest) + "**"
	if name := strings.TrimSpace(stats.longestName); name != "" {
		longest += " · " + name
	}
	if stats.longestLive {
		longest += " (active)"
	}
	b.WriteString(longest + "\n")

	fmt.Fprintf(&b, "Longest streak: **%s**", streakLabel(stats.streak))
	return b.String()
}

// streakLabel counts full 24-hour periods, because a streak is time spent
// locked, not calendar days.
func streakLabel(d time.Duration) string {
	if d <= 0 {
		return "0 days"
	}
	days := int(d / (24 * time.Hour))
	if days < 1 {
		return "under 1 day"
	}
	return fmt.Sprintf("%d day%s", days, plural(days))
}
