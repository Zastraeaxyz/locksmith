# Locksmith

A small Discord bot for ChastiSafe locks. Each member stores their own
developer code once, then runs `/lock` commands against their own account. The
bot never shares one member's code with another.

Locksmith supports both install types: server install and Discord's native
user install. With user install, the same commands work in DMs with the bot, in
group DMs, and in servers where Locksmith is not a member.

The ChastiSafe client lives in
[`github.com/zastraeaxyz/chastisafe-go`](https://github.com/zastraeaxyz/chastisafe-go).

## Install

Add Locksmith to a server. This installs the bot and the slash commands with
View Channels, Send Messages, and Embed Links:

```
https://discord.com/oauth2/authorize?client_id=1574588415783997481&integration_type=0&scope=bot%20applications.commands&permissions=19456
```

Install Locksmith to your Discord account. This is Discord's User Install: the
same commands work in DMs, group DMs, and servers where Locksmith is not a
member:

```
https://discord.com/oauth2/authorize?client_id=1574588415783997481&integration_type=1&scope=applications.commands
```

The easiest way to share either install path is `/about`: it posts the
introduction, the user-install button, and a link to this repository.

## Commands

| Command | What it does |
| --- | --- |
| `/login` | Opens a private modal and stores your ChastiSafe developer code, encrypted |
| `/logout` | Removes your saved code and draw subscription |
| `/lock status [public]` | Shows your active ChastiSafe locks with draws available, deck, timers, and check-ins |
| `/lock load link:<url>` | Shows a lock privately before loading it, with Load lock, Simulation (card locks), and Open in ChastiSafe buttons; starts it on Load lock and asks privately for the keyholder passcode |
| `/lock draw [auto]` | Opens a public draw board with Draw and Stop while the lock runs, and Open, Put green back, Reset, and Let keyholder decide when it is ready to unlock; only you and your keyholder can press them; `auto:true` takes every available draw in a row; only red, sticky, freeze, arctic, and stun consume a draw |
| `/lock open [ref]` | Opens a ready lock and reveals the device code; the reply is private in servers and a normal message in DMs |
| `/lock checkin [ref] [public]` | Records a required check-in on demand; `ref` suggests locks that need one |
| `/lock share ref:<template>` | Keyholders: posts a lock template with Load with Locksmith, Simulation (card locks), and Open in ChastiSafe buttons; `ref` suggests your own templates |
| `/template create` | Keyholders: opens a private form to create a ChastiSafe template, with sections for basics, loading rules, cards or timer, check-ins, purposes, resets, hygiene, and extras |
| `/template view ref:<template>` | Keyholders: shows the lockee view and the private keyholder settings of one of your templates |
| `/template edit ref:<template>` | Keyholders: opens the same form prefilled; changes apply to future loads, not running locks |
| `/template delete ref:<template>` | Keyholders: deletes a template after a typed confirmation |
| `/lock notify [enabled]` | Turns draw and check-in reminders on (default) or off for locks loaded in the ChastiSafe app; locks loaded with `/lock load` are watched automatically, and a missing watch is restored on startup |
| `/lock log [full] [ref] [public]` | The last draws (at least 10, condensed into icons), the full log, a chosen lock, or a public reply; `ref` suggests active and previous locks |
| `/lock deck [ref] [public]` | Shows the known deck composition as a grid of icons: revealed cards show their faces, and cards still in a hidden deck show their backs; `ref` suggests active card locks |
| `/lock progress [ref] [days] [public]` | Shows a day-by-day report in your timezone of signed green and red deck changes, total deck changes, draws used, frozen time, stun losses, per-card draws, yellow details, double up math, greens left, projected yellow reds, and estimated remaining time; a visible deck is exact, a hidden deck uses stored deck counts, and card freeze time is estimated within ChastiSafe's 2 to 4 interval window |
| `/history [include_test] [include_old] [public]` | Your completed locks, newest first, with lock codes in a private reply |
| `/stats [public]` | Your total time locked across completed and running locks, your longest lock, and your longest streak |
| `/profile view [user]` | Shares a member's markdown profile in the chat |
| `/profile edit` | Opens a prefilled modal to set your profile |
| `/rules view [user]` | Shares a member's personal rules of play |
| `/rules edit` | Opens a prefilled modal to set your rules |
| `/kinks view [user]` | Shares a member's kinks document |
| `/kinks edit` | Opens a prefilled modal to set your kinks |
| `/settings` | Opens your private settings: pick a timezone for `/lock progress` day boundaries, or type an IANA zone or offset |
| `/changelog [public]` | Shows recent Locksmith changes, newest first |
| `/help [page]` | Opens the documentation index privately, or a chosen page such as Cards |
| `/about` | Posts a short introduction for new members, with install, docs, ChastiSafe, and repository buttons |

Every `ref` option autocompletes. `/lock checkin` lists your locks that need a
check-in, `/lock open` lists ready locks, `/template edit`, `/template view`, and
`/template delete` list your own templates, `/lock share` lists templates that
can be shared, and `/lock log` lists active and previous locks. Typing a name or
ID still works.

`/login` uses a Discord modal: the code is entered in a private form, the reply
is ephemeral, and the value is never echoed. Discord does not offer masked
password inputs in modals, so this is the closest equivalent.

## Creating and managing templates

Keyholders can create and edit templates on chastisafe.com or in Discord. The
Discord form needs the keyholder's own `/login`, because a template belongs to
their ChastiSafe account, not to a lockee's. Run it in a server channel or a DM
with Locksmith; a group DM cannot keep the private reply private. Closed choices
such as type, status, and visibility use select menus. Names, counts, durations,
and penalties are typed.

`/template create` opens a private form. Set the name and type first, then use
the section buttons:

- **Basics**: name, description, status, and an optional passcode.
- **Loading**: whether cards or the timer start visible, whether the lock starts
  frozen, contact-before-loading, double-locking, and lockee updates.
- **Cards**: one range per card in the deck editor. Choose a card, then set its
  minimum and maximum in the modal; setting both to 0 removes it. **Card rules**
  sets greens needed, the draw interval, and cumulative picks.
- **Timer**: the minimum and maximum timer.
- **Check-ins**: period, tolerance, first check-in, and a missed penalty.
- **Purposes**: the lock purposes a lockee may choose.
- **Resets** and **Hygiene**: auto resets and hygienic unlocks.
- **Extras**: trust time, fake locks, task roller, and a missed task penalty.

Nothing is sent to ChastiSafe until **Review & create** is confirmed. A draft is
held in memory only and expires after 30 minutes.

`/template view ref:<template>` shows two groups: **lockee view** contains
exactly what a share post shows, and **keyholder only** contains the private
settings, including the passcode, visibility, penalties, hygiene, and fake
locks. The view also offers **Share**, **Edit**, **Delete**, and **Open in
ChastiSafe**.

`/template edit ref:<template>` opens the same form prefilled. Changes affect
future loads only; a running lock is not changed. `/template delete` asks for a
typed `YES DELETE` confirmation. Deleting a template can stop updates for
lockees using it, and actions such as reset may stop working.

## Loading and sharing locks

To share a template from Discord, run `/template create` or edit an existing
one, then press **Share** in its keyholder view. You can also use
`/lock share ref:<template>`. The post includes the lock name, type, cards or
timer, check-ins, allowed purposes, and a note when a passcode is required. It
has two buttons:

- **Load with Locksmith** opens a private form for the optional keyholder
  passcode, then starts the lock for the member who pressed it. Locksmith
  generates the device code from the member's ChastiSafe code settings, so the
  lockee cannot pick a code they would remember, and shows it in the private
  reply so they can set the device. Draws, reminders, and logs then work in
  Discord. ChastiSafe withholds the code while the lock runs, and Locksmith can
  show it again when the lock is done. A member who does not have Locksmith gets
  a private prompt with an install button instead.
- **Open in ChastiSafe** opens `https://chastisafe.com/#l/<template>` so a
  lockee can load the lock without the bot.

A lockee can also run `/lock load link:<share link>` with a ChastiSafe share
link or a bare template ID. The reply is private and shows the same details as
the share post, so the lockee can check the lock and dismiss it without starting
anything. **Load lock** opens the passcode form, **Open in ChastiSafe** loads on
the website, and card locks also get **Simulation**. Nothing is loaded until
the lockee presses **Load lock**. The form asks only for the keyholder passcode
when the template has one, and the reply shows the generated device code, so the
lockee can set the device and then forget it.

## Opening a lock

A card lock is ready to unlock when nothing is left to draw, and a timer lock
when its timer runs out. `/lock open [ref]` opens a ready lock and reveals the
device code again. `ref` suggests ready locks by name or ID.

The reply is a private message in servers. In a bot DM or group DM it is a
normal message, because the conversation is already limited to the member and
their keyholder. Running `/history` privately shows the code alongside any
completed lock, so a missed open reply is recoverable. A public `/history` reply
never includes codes.

Templates that use a keyholder passcode are supported: enter the passcode in the
form. The share post marks it as required so the lockee knows to ask for it.

Card templates also get a **Simulation** button, on the share post, on the
private preview from `/lock load`, and on the private reply after a load. It
asks ChastiSafe for the same estimate the website shows: average duration and
cards drawn, the ranges, the draw interval, and how many runs the estimate used.
The reply is private to whoever presses the button, so a public share post stays
clean. The button stays visible when the keyholder has turned simulation off;
pressing it explains that the keyholder does not want the lock simulated.

## Notifications

`/lock load` subscribes the member automatically, so a lock loaded from Discord
is watched without another command. `/lock notify` records the subscription for
locks loaded in the ChastiSafe app: their active card lock when they have one,
otherwise a lock with a check-in schedule. A member watches one lock at a time,
and a new subscription replaces the old one. The scheduler checks each
subscription against the lock's draw schedule and sends a DM when one or more
draws become available. The DM lists draws available, cards left, greens needed,
and the next draw time, and has an **Open draw board** button that posts the
board in that same DM. After a notification the bot waits for the member to
draw, then schedules the next check from the lock's `wait` value, so it does not
poll ChastiSafe constantly.

The same subscription also watches the lock's check-in schedule. The bot sends a
first reminder `CHECKIN_LEAD_TIME` before the check-in is due, an unskippable
reminder five minutes before, and one more when the check-in is due. A reminder
gets a **Check-in** button only once the check-in is due, and the button stays
through the overdue period. The button is removed after it succeeds. An early
button press or `/lock checkin` explains when the check-in is due instead of
calling ChastiSafe too soon. Reminders are tracked per check-in cycle, so a
member who ignores one is not spammed and a member who checks in gets the next
cycle's reminders as usual. If a reminder never arrives, or notifications are
off, `/lock checkin` records the same check-in on demand once it is due.

A freeze does not end the watch. The bot checks a frozen card lock at
half-interval steps from 2x to 4x the draw interval, then every fifteen minutes
until the freeze ends. A freeze card holds for at most 4x the draw interval, so
the bot sends one message at that mark whether the lock is still frozen or
already free. The first draw after a freeze is announced even if the freeze
wiped the draws the bot last saw. Nothing needs to be run and no notification
needs to be turned back on.

Locksmith restores a missing watch when it starts, so a lock loaded in the
ChastiSafe app is picked up without `/lock notify`. Turning notifications off
with `/lock notify enabled:false` is remembered and is never overridden by that
startup repair.

Notification DMs are temporary. When a newer draw or check-in notification
replaces one, Locksmith deletes the older DM, and any notification DM older
than a day is deleted. Ending the subscription, turning notifications off, or
logging out clears the ones that remain.

`/lock log` shows draws from the last five minutes by default, and always at
least the last ten; older picks appear under **Earlier draws**. Draws within a
minute of each other share one line of card icons, so a run of picks reads as a
few compact lines instead of one sentence per pick. A keyholder's pick carries a
key marker and a dice keeps the number it threw. Add `full:true` for every event,
`ref:` to pick a running or previous lock, and `public:true` to post the reply in
the channel. A hygiene unlock's code is redacted there, because a log reply can
be public and permanent.

`/history` lists your completed locks, newest first, with duration, unlock
reason, keyholder, rating, and the lock code when the reply is private. `TEST`
locks and locks older than a year are hidden by default; add
`include_test:true` or `include_old:true` to bring them back, and `public:true`
to post the reply in the channel without codes. `/lock status` also accepts
`public:true`.

`/stats` adds your completed locks to your running locks and shows total time
locked, your longest lock, and your longest streak. `TEST` and abandoned locks
are skipped. A new lock loaded within 24 hours of the previous lock ending
keeps the streak going, and a streak counts full 24-hour periods, so a run
under a day shows as under one day. `/stats` also accepts `public:true`.

`/lock draw` posts a public draw board so the channel can watch the session.
While the lock runs, the board has Draw and Stop. Only red, sticky, freeze,
arctic, and stun consume a pick; green, yellow, double, reset, dice, pink, and
go again let the lockee keep drawing. When the lock is ready to unlock, the
board has Open, Put green back, Reset, and Let keyholder decide.
Add `auto:true` to draw auto: the board takes every draw the lock allows in a
row and updates after each card, including extra draws from greens, stickies,
doubles, and go-again cards, until the lock is ready, freezes, or runs out.
Open reveals the code privately in a server and normally in a DM. Put green back
returns the last green card to the deck so drawing continues. Reset asks for
typed confirmation and restarts the lock from the beginning. Let keyholder
decide sends the keyholder ChastiSafe's decision prompts; a self lock does not
show that button. The actions are available to the lockee and their keyholder;
anyone else gets a private refusal. The board keeps a running log of the cards
drawn, a running total, and a countdown of the cards left in the deck. The
buttons are removed when the session stops or the draws run out.

## Contexts

User install authorizes the app to your Discord account and enables the same
commands in bot DMs, group DMs, and servers where Locksmith has not been added.

Commands are registered globally with guild, bot DM, and private channel
contexts. Global command changes can take up to an hour to appear after a
deploy. When `GUILD_ID` is set, the bot also registers guild-scoped commands in
that server so updates there are immediate.

In a DM only the lockee can press the draw buttons because the keyholder
cannot see the DM. In a group DM or a server, the keyholder can see and press
them.

## Profiles, rules, and kinks

`/profile`, `/rules`, and `/kinks` are Locksmith documents, separate from
ChastiSafe. Each member can keep one profile, one rules-of-play, and one kinks
document as plain markdown.

- `/profile view [user]`, `/rules view [user]`, and `/kinks view [user]` post
  the document publicly in an embed.
- `/profile edit`, `/rules edit`, and `/kinks edit` open a private modal
  prefilled with the current markdown. Submitting an empty modal clears the
  document.
- Documents are limited to 4000 characters, which is Discord's modal limit.
- Mentions in a document are suppressed, so `@everyone` cannot ping.
- `user` accepts a Discord user ID, a ChastiSafe username such as `zastraea`
  or `zastraea#0`, or the Discord handle saved when the document was last
  edited. ChastiSafe usernames are tried first.

## Documentation in Discord

`/help` opens a private documentation index inside Discord. Each topic is one
embed with a **Back to docs** button and links to the user install, ChastiSafe,
and this repository. Navigation edits the ephemeral message in place, so
reading the docs does not fill the channel or leave anything behind.

The pages are:

| Page | Covers |
| --- | --- |
| Getting started | Installing Locksmith, `/login`, loading a first lock, `/lock status`, and `/lock open` |
| Locks and templates | Templates and loaded locks, sharing, previews, passcodes, generated codes, purposes, and keyholder decisions |
| Drawing and card locks | Greens, the draw interval, cumulative picks, the draw board buttons, freezes, and simulation |
| Cards and effects | Every card, with its emoji and effect |
| Check-ins and reminders | Check-in windows, reminder DMs, `/lock checkin`, and `/lock notify` |
| History and logs | `/history`, `/lock log`, codes in private replies, and ratings |
| Profiles, rules, and kinks | The three markdown documents, limits, and mention suppression |

The card copy follows the ChastiSafe app help. It describes only the features
Locksmith exposes; ChastiSafe-only features such as task rollers, bots, deck
editing, and PINK scripts are mentioned only when a card's effect depends on
them.

## Configuration

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `DISCORD_TOKEN` | yes | | Bot token |
| `GUILD_ID` | no | | Home server for instant guild-scoped commands; global commands are always registered |
| `DATABASE_PATH` | no | `./data/locksmith.db` | SQLite database |
| `STORE_KEY` | no | generated key file | 32-byte base64 or hex key for encrypted codes |
| `CHASTISAFE_BASE_URL` | no | `https://chastisafe.com/api-v1` | API root |
| `NOTIFY_INTERVAL` | no | `30s` | Scheduler wake-up interval |
| `CHECKIN_LEAD_TIME` | no | `1h` | First check-in reminder lead; the 5 minute and overdue reminders always fire |
| `PORT` | no | `8080` | Health server port |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn`, `error` |
| `UMAMI_SITE_ID` | no | | Umami website ID for anonymous usage statistics |
| `UMAMI_ENDPOINT` | no | | Umami base URL, for example `https://umami.example.com` |

When `STORE_KEY` is empty the bot creates `<database dir>/locksmith.key` with
mode 0600. Back up that key with the database; losing it makes stored codes
unreadable.

Production on Railway keeps the key in the `STORE_KEY` service variable, so the
volume holds only `locksmith.db`. Keep a copy of the key outside Railway:
losing the variable makes every stored developer code unreadable.

## Analytics

When both `UMAMI_SITE_ID` and `UMAMI_ENDPOINT` are set, Locksmith sends
anonymous usage events to Umami: one event per handled command, modal, and
component, such as `/lock status` or `component draw`. Events carry only that
label. Discord user IDs, usernames, guild IDs, lock IDs, profiles, rules, kinks,
and stored codes are never sent, so statistics cannot be tied to a member.

The login funnel is explicit: `/login` counts modal opens, `modal login` counts
submissions, and the handler reports `login success` or `login failed: <reason>`
where the reason is one of `rejected`, `not owner`, `unconfigured`,
`unreachable`, `rate limited`, or `empty code`.

Statistics are best effort: events are queued and posted in the background, and
a slow or unavailable Umami instance never delays or fails an interaction. Local
runs stay out of production statistics when the two variables are empty. Umami
drops traffic it flags as bots, so the client sends a browser-shaped user agent
with a `Locksmith/1` suffix.

## Development

```sh
cp .env.example .env   # fill in DISCORD_TOKEN
go run .
```

### Snapshot tests

Command and modal handlers have golden tests in `internal/feature`. They run
against fixed Discord and ChastiSafe responses in `internal/feature/testdata`,
so the tests never touch the network. Each golden records the outbound Discord
calls in order, including the deferral and every reply chunk.

```sh
go test ./...             # check snapshots and unit tests
mise run test-update      # rewrite goldens after an intentional change
```

Review a golden diff before committing it. A changed reply, embed, button, or
call order is the signal the snapshot exists to catch.

### Application emoji

Card icons ship in
[`chastisafe-go`](https://github.com/zastraeaxyz/chastisafe-go) under
`assets/cards/png`. Upload them to the Discord application instead of adding
emoji by hand:

```sh
mise run emojis            # upload missing icons
mise run emojis --dry-run  # show what would change
mise run emojis --replace  # recreate changed icons (new IDs)
mise run emojis --prune    # delete application emoji without an asset
```

The command uses `DISCORD_TOKEN`, scales each icon to 128x128, and skips names
that already exist. Discord cannot change an existing emoji's image, so
`--replace` deletes and recreates it.

Locksmith resolves emoji IDs from the application on every READY event, so
nothing needs to be committed after an upload. If an emoji the bot needs is
missing, startup fails with the names to upload.

## Deploy

The bot deploys to the `locksmith` service in the Railway `zxyz` project from
the repo's Dockerfile. SQLite lives on a volume mounted at `/data`.

```sh
railway up
```
