# Changelog

Notable changes to Locksmith, newest first.

## 2026-12-02

### Added

- Watched locks now DM the lockee when their keyholder changes the lock: adding or removing cards, including putting a green back, changing the deck, cards, timer, check-ins, hygiene, autoresets, resetting, unlocking, assigning tasks, or leaving a message. Keyholder draws are not treated as changes because the draw reminder already covers deck movement.
- A keyholder freeze sends its own notification, and `/lock status` now says `Frozen by keyholder` with how long the freeze has held. Keyholder changes are grouped into one DM per check, and a newer change replaces the previous one like other notification DMs.

### Fixed

- `/history` now reports the real locked time from the load and unlock timestamps. ChastiSafe's `lockduration` field can be much shorter than the actual lock, which made a five day lock show as a couple of hours. `/lock log` uses the same corrected duration for previous locks.

## 2026-11-29

### Added

- `/template create`, `/template edit`, `/template view`, and `/template delete` let a keyholder manage lock templates in Discord. Creating and editing use a private sectioned form for basics, loading rules, cards or timer, check-ins, purposes, resets, hygiene, and extras. Nothing is sent to ChastiSafe until the review panel is confirmed, and drafts expire after 30 minutes.
- `/template view` shows the lockee view next to the keyholder-only settings, including the passcode, visibility, penalties, hygiene, fake locks, and the task roller. It offers Share, Edit, Delete, and Open in ChastiSafe.
- `/template delete` asks for a typed `YES DELETE` confirmation and warns that deleting a template can stop updates for lockees using it, and may stop actions such as reset.
- `/settings` opens a private settings message. Its first setting is a timezone menu: pick a region and a city, or type an IANA name or an offset such as `UTC+2`. Zones show their current UTC offset, and the default is UTC. Settings are stored per member, survive `/logout`, and do not need a ChastiSafe login.
- `/lock progress` breaks days at midnight in the timezone from `/settings` instead of always using UTC, and names the zone in the report when it is not UTC. `days` counts local days too.
- `/lock progress` now shows how long each day was frozen. Keyholder freezes are exact. Card freezes are estimated from the freeze draw to the next draw, clamped to the 2 to 4 interval window, and split at local midnight. The daily returned-card line is gone because returned cards already count in deck knowledge, while explicit card removals still show. The stun line uses the app stun emoji instead of the zap character, and `Reds net` continues to include yellow red additions and removals without double up.
- `/stats` shows your total time locked, your longest lock, and your longest streak. It adds your completed locks to your running locks, skips TEST and abandoned locks, and counts a streak in full 24-hour days, where a new lock loaded within 24 hours of the previous one ending keeps the streak going. The reply is private unless you pass `public:true`.

### Fixed

- Opening the draw board, drawing a card, or running `/lock status` now ends a tracked freeze at once. The queued 4x freeze notice is cancelled and the next check is scheduled for the next draw, so a freeze DM can no longer arrive after the member has already seen the freeze end.

## 2026-11-27

### Added

- `/lock progress` shows a day-by-day UTC report for a card lock: signed green and red deck changes, total deck changes, ChastiSafe draws used, stun losses, per-card draws, yellow details, and the double up math. Cards removed from the deck are negative and cards added are positive. It also estimates greens left and shows the estimated remaining time from consuming cards left, projected yellow reds, known stun losses, and the draw interval. A visible deck is reconstructed exactly from the live composition. A hidden deck uses stored deck counts, and a double up is exact when the counts before and after it were recorded. `days` limits the report, and `ref` picks another card lock.
- `/help` has a **Commands** page covering every command, its options, reply privacy, and its caveats.

### Changed

- Keyholders can create and manage templates in Discord with `/template` instead of using chastisafe.com. The website still works. Template commands need the keyholder's own `/login`, because templates belong to their ChastiSafe account.
- The `/template` forms now use select menus for type, status, visibility, start-frozen, contact, double-locking, lockee updates, and cumulative picks. Counts, durations, and penalties stay typed. The card editor keeps one button per card and opens a prefilled modal where minimum and maximum are changed directly.
- Draws now mean ChastiSafe picks. Red, sticky, freeze, arctic, and stun consume a pick; green, yellow, double, reset, dice, pink, and go again do not. The draw board's used counter follows that rule, and `/lock progress` counts picks used and stun losses.
- The documentation command is now `/help`. `/about` and `/help` are the two documentation commands. The old help guide is gone; the full command reference lives on `/help`, and `/about` carries the install and repository links. The private login reply still includes the short command guide.
- The `/lock progress` remaining-time estimate now projects reds from the remaining yellows. It estimates the yellow share of the red/yellow pool, averages the known yellow red effects, and adds that projection to the consuming cards. Random yellows use the known average.
- `/lock progress` daily blocks are more compact: the green tally replaces the all-greens note, the per-day card breakdown and removed-card line are gone, the UTC header is removed, and the day label omits the year. Deck changes use signed deltas, the draw board summary signs red and green removals, the whole-lock draw tally is labeled `Drawn`, and the day header counts cards. The daily line counts ChastiSafe draws used, and a stun shows how many available draws it wiped. The top section estimates greens left and shows the estimated remaining time from consuming cards and known stun losses.
- Locksmith stores small deck snapshots for active locks, so `/lock progress` can report exact deck and double up counts after a lock has been running. Hidden decks store only the count, never their card faces.
- `/lock status` and `/lock draw` show the maximum a freeze can last, 4x the draw interval, alongside how long the lock has been frozen.
- A freeze no longer turns draw notifications off. Locksmith keeps watching a frozen lock and announces the first draw after the freeze. At 4x the draw interval, the longest a freeze card holds, it checks again shortly and pings only once the freeze is actually over. The message that asked members to run `/lock notify` is gone.
- `/lock notify` accepts a frozen card lock, and Locksmith restores a missing watch at startup for members who did not turn notifications off on purpose.

### Fixed

- A card lock with a draw available is no longer treated as frozen. ChastiSafe can leave `frozenByCard` set after a freeze ends, so Locksmith follows the app: an available pick wins, and a keyholder freeze still blocks.
- `/lock status`, `/lock draw`, and `/lock open` read the frozen state from `GET /api-v1/loaded` on every use. A card freeze that ChastiSafe still reports past 4x the draw interval gets one more read, and the reply never claims a duration the freeze cannot have.
- The 4x freeze message no longer says a freeze outlasted its maximum. A flag still set at that point is a timing lag, so Locksmith waits a minute and checks again before pinging.
- A freeze's elapsed time in `/lock status` and `/lock draw` now comes from the card that froze the lock. Sticky cards are not freezes, while stun and dice cards are, so a stun freeze no longer reports the whole lock duration.
- Check-in reminders no longer offer a **Check-in** button before the check-in is due. ChastiSafe's tolerance is a late window, not an early one, so the button now appears at the due moment and stays through the overdue period.

## 2026-11-26

### Added

- `/about` posts a short introduction for someone who has not installed Locksmith yet, with install, docs, ChastiSafe, and repository buttons. **Browse docs** opens the documentation index privately.
- `/lock draw auto:true` draws auto: the board takes every draw the lock allows in a row and updates after each card, including extra draws from greens, stickies, doubles, and go-again cards. It stops when the lock is ready, freezes, or runs out.
- `/docs` opens a private documentation index with pages for getting started, locks and templates, drawing, every card and its effect, check-ins, history and logs, and member documents. Each page has a **Back to docs** button and links to the install, ChastiSafe, and the repository.
- `/lock load` shows the lock privately before loading it, with **Load lock**, **Simulation** (card locks), and **Open in ChastiSafe** buttons. Nothing is loaded until **Load lock** is pressed.
- `/lock deck` shows the known deck composition as a grid of icons: revealed cards show their faces, and cards still in a hidden deck show their backs.

### Changed

- The **Simulation** button stays visible when the keyholder has turned simulation off. Pressing it explains that the keyholder does not want the lock simulated.
- Notification DMs are temporary: a newer draw or check-in notification replaces the old one, anything older than a day is deleted, and ending the subscription clears the rest.
- A frozen lock's status shows the minimum freeze, twice its draw interval.

## 2026-11-25

### Changed

- `/lock log` condenses draws that happen within a minute of each other into one line of card icons. Keyholder draws keep a key marker and dice keep the number they threw.
- The recent `/lock log` view always shows at least the last ten draws, with older picks under **Earlier draws**, so a quiet lock still shows how its last draws went.

## 2026-11-24

### Added

- `/changelog` shows recent changes inside Discord.
- `/lock open [ref]` opens a ready lock and reveals the device code. The reply is private in servers and a normal message in DMs.
- Private `/history` replies include each completed lock's code. Public replies omit codes.
- Draw notification DMs have an **Open draw board** button that posts the board in the same DM.
- When a lock is ready to unlock, the draw board offers **Open**, **Put green back**, **Reset**, and **Let keyholder decide**.
- Card templates have a **Simulation** button that previews the expected duration and draws.
- Lock codes are generated from the account's ChastiSafe code settings at load time, and loaded locks are watched automatically.

### Changed

- `/lock draw` opens the ready board when a lock is already ready, so the ready actions are reachable there too.
- Draw notification text points at the **Open draw board** button instead of only the command.
- A frozen card lock is checked at half-draw-interval steps from 2x to 4x the draw time. If it is still frozen after that window, notifications stop with a DM explaining how to turn them back on.

### Fixed

- Check-in reminders only show the **Check-in** button once the lock's check-in window is open. Early button presses and `/lock checkin` now explain when the window opens instead of calling ChastiSafe too soon.
