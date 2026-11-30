# Locksmith

A Discord bot that operates ChastiSafe locks for their lockees, with
keyholder-approved loading, draws, check-ins, and a shared record of the lock.

## Language

### People

**Member**:
A Discord user known to Locksmith, identified by Discord user ID. A member owns
at most one credential, one subscription, and one document of each kind.
_Avoid_: User, account, owner

**Timezone**:
The IANA zone a member chose in `/settings` to decide where `/lock progress`
days start. A fixed UTC offset is also accepted. Unset means UTC.
_Avoid_: Time zone, local time, clock

**Role**:
A member's relationship to one lock: lockee, keyholder, or both for a self lock.
Every lock has exactly one lockee and one keyholder, and roles are never global.
_Avoid_: Type, position

**Lockee**:
The one member a lock is on. The role is per lock: the same member can be a
lockee on one lock and a keyholder on another.
_Avoid_: Owner, user

**Keyholder**:
The one person who controls a given lock, identified by the Discord account
linked to their ChastiSafe account. The role is per lock, so a keyholder may
also be the lockee of another lock.
_Avoid_: Owner, master

**External keyholder**:
A keyholder who is a different person from the lockee. A self lock has none.
_Avoid_: Other keyholder, remote keyholder

### Locks

**Template**:
A lock definition on chastisafe.com that can be shared by link. Viewing one is
public to anyone with the link. Locksmith can create, edit, view, and delete a
keyholder's own templates.
_Avoid_: Lock, preset

**Template draft**:
The unsaved form state behind `/template create` or `/template edit`. It lives
in memory only, expires after 30 minutes, and is never persisted.
_Avoid_: Session, form

**Keyholder view**:
The private `/template view` reply. It shows what lockees see plus the private
settings, such as status, passcode, penalties, hygiene, and fake locks. It is
never a share post.
_Avoid_: Preview, share

**Lock**:
A loaded instance of a template on one member's ChastiSafe account.
_Avoid_: Template, session, instance

**Self lock**:
A lock whose keyholder is the lockee.
_Avoid_: Solo lock, personal lock

**Card lock**:
A lock with a deck, so it can be drawn from.
_Avoid_: Deck lock, draw lock

**Check-in lock**:
A lock with a check-in schedule. It may also be a card lock.
_Avoid_: Timed lock, recurring lock

**Purpose**:
What a lock is for, chosen when loading: chastity, test, bondage, task, loyalty,
or emergency.
_Avoid_: Type, mode

**Test lock**:
A lock whose purpose is TEST. Hidden from history by default.
_Avoid_: Trial lock, dummy lock

**Deck**:
The card set a card lock draws from.
_Avoid_: Pile, stack

**Draw**:
One card taken from a deck, recorded as an entry in the lock log and the draw
board. A draw may or may not consume a pick.
_Avoid_: Pick, pull, turn

**Pick**:
One available ChastiSafe draw. A card lock accrues one pick every draw
interval, up to the template's maximum. Red, sticky, freeze, arctic, and stun
consume a pick. Green, yellow, double, reset, dice, pink, and go again do not,
so the lockee can keep drawing. Cumulative picks stack, and a stun wipes them.
_Avoid_: Draw, charge, token

**Draw interval**:
The time a card lock takes to accrue one pick. A red card returns the lock to
waiting. A freeze pauses accrual.
_Avoid_: Regularity, timer

**Ready to unlock**:
A lock state with nothing left to draw, so the device may be opened.
_Avoid_: Finished, complete, done

**Frozen**:
A lock state that blocks drawing and changes. It is set by the keyholder or by a
freeze card. A card freeze lasts at least twice the lock's draw interval and at
most four times it. Locksmith keeps watching a frozen lock and DMs the member
when draws resume. `/lock progress` splits frozen time at local midnight, shows
keyholder freezes exactly, and marks estimated card freezes with `~`.
_Avoid_: Paused, locked out

**Simulation**:
ChastiSafe's statistical preview of a card template: average and range for
duration and cards drawn, based on repeated runs. Locksmith shows it privately
to the member who presses the Simulation button. A keyholder can hide it from
lockees; the button stays visible and explains that the keyholder does not want
the lock simulated.
_Avoid_: Estimate, prediction, forecast

### Secrets

**Developer code**:
The ChastiSafe account secret that lets Locksmith act for a member. It is
labelled "developer code" in the ChastiSafe app and functions as that account's
password.
_Avoid_: Password, token, API key

**Keyholder passcode**:
A code the keyholder gives the lockee to permit loading one shared lock. The
link alone is enough to view a template; the passcode gates loading only.
_Avoid_: Lock passcode, load code, password

**Lock code**:
The code the lockee sets on the physical device. The length and character set
come from the account's ChastiSafe code settings, and Locksmith generates it
with no repeated characters so the lockee cannot choose a code they would
remember. Locksmith shows it in the private load reply. ChastiSafe withholds it
during the lock and reveals it when the lock is done, so `/lock open` can show
it again and a private `/history` reply includes it. Public replies never do.
_Avoid_: Device code, combination, unlock code

### Watching a lock

**Subscription**:
The stored record of a member watching one lock: the lock, its draw schedule
state, and the current check-in reminder stage.
_Avoid_: Notification, watcher, monitor

**Notification**:
A DM sent because of a subscription. Draw notifications and check-in reminders
are the two kinds. Locksmith deletes a notification when a newer one replaces
it, after a day, or when the subscription ends.
_Avoid_: Alert, ping

**Check-in**:
A confirmation a lockee must record during a lock, and the act of recording it.
_Avoid_: Report, attendance, verification

**Check-in cycle**:
The period between one check-in deadline and the next. Reminder state resets at
each new cycle.
_Avoid_: Check-in period, interval

**Reminder**:
A DM that a check-in is due soon, is due in five minutes, or is overdue.
_Avoid_: Notification, warning

**Reminder stage**:
How far a check-in reminder has progressed in the current cycle: lead, final, or
overdue. Each stage fires at most once per cycle.
_Avoid_: Level, step

### Discord surfaces

**Draw board**:
The public Discord message where a lock's draws are taken and logged. While the
lock runs it offers Draw and Stop. When the lock is ready to unlock it offers
Open, Put green back, Reset, and Let keyholder decide. Only the lockee and an
external keyholder may press its buttons.
_Avoid_: Draw message, draw panel

**Draw session**:
The state behind one draw board, keyed by an opaque ID so the board survives
edits. A session expires, after which the board's buttons stop working.
_Avoid_: Draw, game

**Lock log**:
The ordered record of draws in one lock, shown by `/lock log`. Draws that happen
within a minute of each other are condensed to one line of card icons, and the
recent view always shows at least the last ten draws. The full log adds the
lock's other events.
_Avoid_: History, draw log

**History**:
The record of a member's completed locks, newest first, shown by `/history`. A
private reply includes lock codes; a public reply never does.
_Avoid_: Lock log, archive

**Lock stats**:
The totals shown by `/stats`: total time locked, longest lock, and longest
streak. Completed and running locks count; TEST and abandoned locks do not.
_Avoid_: Stats, leaderboard

**Document**:
Member-authored markdown shown by `/profile`, `/rules`, or `/kinks`. A member has
at most one of each kind.
_Avoid_: Page, bio, notes

### Time

**Exact time**:
A precise elapsed duration written out in hours and minutes, for example
`2hrs 53min` or `1d 15hrs 56min`, instead of a rounded relative time such as
"2 hours ago".
_Avoid_: Relative time, timestamp

**Streak**:
A run of a member's locks joined when the next lock starts within 24 hours of
the previous one ending. Streak length is the longest joined run, measured in
full 24-hour periods. `/stats` shows it.
_Avoid_: Chain, series
