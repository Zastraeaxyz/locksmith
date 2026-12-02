package feature

// The documentation module renders the /help pages. The pages are static, so a
// page needs no ChastiSafe call and works before a member logs in.
//
// Card copy follows the ChastiSafe web app help: green cards are progress, red
// cards make the lockee wait out the regularity time, and the special cards
// change the deck, freeze draws, or do whatever the keyholder scripted. Keep
// that source in mind when editing a card line; the short labels in cards.go
// are not enough on their own.

import (
	"context"
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
	cs "github.com/zastraeaxyz/chastisafe-go"

	"locksmith/internal/bot"
)

const (
	docsNamespace = "docs"
	chastisafeURL = "https://chastisafe.com"
)

// docsPage is one topic in /help.
type docsPage struct {
	// Key is the command choice value and part of the button custom ID.
	Key string
	// Title is the embed title, the index button label, and the choice name.
	Title string
	// Blurb is the one-line summary on the index.
	Blurb string
	// Description is the embed body.
	Description string
	// Fields builds grouped content when the page is rendered. The card page
	// needs this because application emoji IDs are resolved at runtime.
	Fields func() []*discordgo.MessageEmbedField
}

// docsPages is the ordered list shown on the index and in the page buttons.
var docsPages = []docsPage{
	{
		Key:   "start",
		Title: "Getting started",
		Blurb: "Install Locksmith, log in, and load your first lock.",
		Description: docText(
			"**1. Add Locksmith to your account**",
			"Use the **Install to your account** button below. A user install lets the same commands work in DMs, group DMs, and servers that do not have Locksmith. A server install adds the bot to that server.",
			"",
			"**2. Log in once**",
			"Run `/login` and paste your ChastiSafe developer code. It is stored encrypted for your account and is never shown to another member. `/logout` removes it.",
			"",
			"**3. Load a lock**",
			"Open a share link from a keyholder, or run `/lock load link:<share link>`. Check the private preview, press **Load lock**, then set your device to the code Locksmith replies with and forget it. Locksmith generates the code, so you cannot choose one you would remember.",
			"If you do not have Locksmith yet, the preview offers an install button instead.",
			"",
			"**4. See where you stand**",
			"`/lock status` lists your active locks, cards left, greens needed, draws available, timers, and the next check-in.",
			"",
			"**5. Open it**",
			"When a card lock has enough greens, or a timer reaches zero, run `/lock open` to see the code. In a server the reply is private. In a DM it is a normal message.",
		),
	},
	{
		Key:         "commands",
		Title:       "Commands",
		Blurb:       "Every command, its options, and its caveats.",
		Description: commandDocsText(),
	},
	{
		Key:   "locks",
		Title: "Locks and templates",
		Blurb: "Share, preview, load, and open a lock.",
		Description: docText(
			"**Templates and locks**",
			"A template is the lock definition you create on chastisafe.com or with `/template create`. A lock is one loaded copy of a template on your account. Editing a template does not change a lock that is already running.",
			"",
			"**Keyholders**",
			"Create or edit a template with `/template create` or `/template edit`. Run `/template view` to see exactly what lockees see and the private keyholder settings. Then share it with `/lock share ref:<template>` or the **Share** button on the keyholder view. The post shows the lock name, type, cards or timer, greens needed, draw interval, check-ins, allowed purposes, and whether a passcode is required.",
			"",
			"**Lockees**",
			"Press **Load with Locksmith** on a share post, or run `/lock load link:<share link>`. Locksmith shows a private preview with **Load lock**, **Simulation** for card locks, and **Open in ChastiSafe**. Nothing starts until **Load lock** is pressed.",
			"If the template uses a keyholder passcode, the form asks for it. Locksmith then generates the device code from your ChastiSafe code settings and shows it once, privately.",
			"",
			"**Lock codes**",
			"Locksmith never shows a keyholder's passcode. The device code is generated at load time and is hidden again while the lock runs. `/lock open` shows it when the lock is ready. A private `/history` reply also keeps completed codes; a public reply never includes them.",
			"",
			"**Purposes**",
			"A purpose labels a lock: chastity, test, bondage, task, loyalty, or emergency. `TEST` locks are useful for trying a setup and stay out of history by default.",
			"",
			"**Keyholder decisions**",
			"When the lock is ready, the draw board has **Let keyholder decide**. A self lock does not show that button, because there is no one else to ask.",
		),
	},
	{
		Key:   "templates",
		Title: "Keyholder templates",
		Blurb: "Create, view, edit, and delete a template from Discord.",
		Description: docText(
			"**Who can use this**",
			"Templates belong to a keyholder's ChastiSafe account, so `/template` needs your own `/login`. A lockee's code cannot create or change your templates. Run these commands in a server channel or a DM with Locksmith; a group DM cannot keep the private reply private.",
			"",
			"**Creating one**",
			"Run `/template create`. The first form asks for a name, card or timer, description, status, and an optional passcode. Closed choices use select menus; names, counts, durations, and penalties are typed. The private panel then opens one section at a time: Basics, Loading, Cards or Timer, Check-ins, Resets, Hygiene, Extras, and Purposes.",
			"• **Loading** sets visibility, start-frozen, contact-before-load, double-locking, and whether lockees may update the lock.",
			"• **Cards** edits one range per card. Choose a card, then set its minimum and maximum in the modal; 0 and 0 removes it. **Card rules** sets greens needed, the draw interval, and cumulative picks.",
			"• **Timer** sets the minimum and maximum timer.",
			"• **Check-ins** sets the period, tolerance, first check-in, and missed penalty.",
			"• **Resets** and **Hygiene** set automatic resets and hygienic unlocks.",
			"• **Extras** sets trust time, fake locks, a task roller ID, and a missed task penalty.",
			"",
			"Nothing reaches ChastiSafe until **Review & create** is confirmed. The draft lives in memory only and expires after 30 minutes, so a restart discards it.",
			"",
			"**Viewing and sharing**",
			"`/template view ref:<template>` has two parts. **Lockee view** is exactly what a share post shows. **Keyholder only** adds status, visibility, the passcode, double-locking, lockee updates, cumulative picks, check-ins and penalties, auto resets, hygiene, trust time, fake locks, the task roller, and the background. The view has **Share**, **Edit**, **Delete**, and **Open in ChastiSafe** buttons.",
			"",
			"**Editing and deleting**",
			"`/template edit` opens the same form prefilled. Changes affect future loads only; a running lock is not changed. `/template delete` asks you to type `YES DELETE`. Deleting a template can stop updates for lockees using it, and actions such as reset may stop working.",
		),
	},
	{
		Key:   "drawing",
		Title: "Drawing and card locks",
		Blurb: "How card locks work and what every draw board button does.",
		Description: docText(
			"**The goal**",
			"A card lock opens when you have drawn enough green cards. The template sets the number: 1, 2 to 100, or all greens. A deck can hold 1 to 200 greens.",
			"",
			"**Draws and regularity**",
			"The template sets a draw interval. A card lock accrues a pick over that interval. With cumulative picks, unused picks stack, so several draws can be available at once. Without cumulative picks, you never have more than one draw waiting.",
			"Only red, sticky, freeze, arctic, and stun consume a pick. Green, yellow, double, reset, dice, pink, and go again do not, so the lockee can keep drawing.",
			"",
			"**Starting the board**",
			"Run `/lock draw`. The board is public so a keyholder or the channel can watch. It logs cards, totals, and how many draws are left.",
			"Add `auto:true` to draw auto. The board takes every draw the lock allows in a row and updates after each card, including extra draws from greens, stickies, doubles, and go-again cards. It stops when the lock is ready, freezes, or runs out.",
			"",
			"**While the lock runs**",
			"• **Draw** picks the next card.",
			"• **Stop** closes the board. The lock keeps running.",
			"",
			"**Viewing the deck**",
			"Run `/lock deck` to see the deck composition. Drawn cards show their revealed faces, and cards still in a hidden deck show card backs. `ref:` picks another active card lock, and `public:true` posts the grid in the channel.",
			"",
			"**Progress**",
			"Run `/lock progress` for a day-by-day report of signed deck changes, greens left, and estimated remaining time. See the Commands page for every option and caveat.",
			"",
			"**When it is ready**",
			"• **Open** shows the code privately in a server.",
			"• **Put green back** returns the last green to the deck, so drawing continues.",
			"• **Reset** asks for typed confirmation and restarts the card deck.",
			"• **Let keyholder decide** sends the decision to the keyholder.",
			"",
			"Only the lockee and keyholder can press board buttons. Anyone else gets a private refusal.",
			"",
			"**Frozen locks**",
			"While frozen, draws do not accumulate. A freeze card holds for 2 to 4 times the draw interval and hides the exact time. `/lock status` and the board show how long the lock has been frozen and the maximum freeze, 4x the interval. A keyholder freeze lasts until the keyholder unfreezes the lock, and `/lock status` names it as a keyholder freeze. A card freeze only counts while no draw is available: ChastiSafe can leave its frozen flag set after the freeze ends, so an available pick means the lock can be drawn. Locksmith reads the frozen state from ChastiSafe every time, so a freeze that has just ended clears on the next check. Reminders stay on through a freeze: Locksmith keeps watching, notes a keyholder freeze, and DMs you when draws resume.",
			"",
			"**Simulation**",
			"Card templates have a **Simulation** button on share posts and previews. It shows ChastiSafe's estimate: average duration, average cards, ranges, draw interval, and how many runs were used. If the keyholder turned simulation off, the button explains that instead.",
		),
	},
	{
		Key:   "cards",
		Title: "Cards and effects",
		Blurb: "Every card, its emoji, and what it does.",
		Description: docText(
			"**Every card in a card lock**",
			"A card lock draws from a deck. Greens are your progress; most other cards change the deck or make you wait. The deck does not show which yellow card is next.",
		),
		Fields: cardDocsFields,
	},
	{
		Key:   "checkins",
		Title: "Check-ins and reminders",
		Blurb: "Check-in windows, reminder DMs, and notifications.",
		Description: docText(
			"**Check-ins**",
			"A lock can require a check-in at a regular interval. The template sets the period; ChastiSafe's tolerance is the late window after the due moment. Missing one is visible to your keyholder, who decides what happens.",
			"",
			"**Reminders**",
			"When a lock is watched, Locksmith DMs you:",
			"• a first reminder before the check-in is due,",
			"• a final reminder 5 minutes before,",
			"• one more when it is due,",
			"• and a short note when your keyholder changes the lock, including a freeze.",
			"The **Check-in** button appears once the check-in is due and stays through the overdue period. It disappears after it succeeds.",
			"",
			"**Checking in by hand**",
			"Run `/lock checkin`. `ref` suggests locks that need a check-in. If the check-in is not due yet, Locksmith tells you when it is instead of calling ChastiSafe too early.",
			"",
			"**What is watched**",
			"`/lock load` subscribes you automatically. A lock loaded in the ChastiSafe app is picked up when Locksmith next starts, or immediately with `/lock notify`, which watches the newest active card lock, even a frozen one, or the next check-in lock. A member watches one lock at a time; a new subscription replaces the old one.",
			"",
			"**Freezes do not stop reminders**",
			"A freeze pauses draws, not notifications. Locksmith keeps checking a frozen lock and announces the first draw after it ends. At 4x the draw interval, the longest a freeze card holds, it checks once more a minute later instead of assuming the freeze overran. Opening the draw board, drawing, or running `/lock status` after the freeze ends cancels the queued freeze notice right away and schedules the next draw reminder. There is nothing to run and nothing to turn back on.",
			"",
			"**Notification DMs are temporary**",
			"A newer draw, check-in, or keyholder update notification replaces the old DM, and anything older than a day is deleted. `/lock notify enabled:false`, `/logout`, or a new subscription clears the rest.",
		),
	},
	{
		Key:   "history",
		Title: "History and logs",
		Blurb: "Completed locks, draw logs, and ratings.",
		Description: docText(
			"**History**",
			"`/history` lists your completed locks, newest first, with duration, unlock reason, keyholder, rating, and the code when the reply is private.",
			"`TEST` locks and locks older than a year are hidden by default. Add `include_test:true` or `include_old:true` to bring them back. Add `public:true` to post the reply without codes.",
			"",
			"**Stats**",
			"`/stats` adds your completed locks to your running locks and shows total time locked, your longest lock, and your longest streak. It skips `TEST` and abandoned locks. A new lock loaded within 24 hours of the previous lock ending keeps the streak going, and a streak counts full 24-hour periods.",
			"",
			"**Lock log**",
			"`/lock log` shows draws from the last five minutes, and always at least the last ten. Older picks appear under **Earlier draws**. Draws within a minute of each other share one line of card icons, so a run reads compactly.",
			"• `full:true` shows every event.",
			"• `ref:` picks a running or previous lock.",
			"• `public:true` posts the reply in the channel.",
			"A hygiene unlock's code is redacted in a public log, because a log reply can be permanent.",
			"",
			"**Ratings**",
			"`/lock rate` rates your most recently completed lock.",
		),
	},
	{
		Key:   "documents",
		Title: "Profiles, rules, and kinks",
		Blurb: "Your markdown documents and who can see them.",
		Description: docText(
			"**Your documents**",
			"Locksmith keeps three plain markdown documents per member, separate from ChastiSafe:",
			"• `/profile view [user]` and `/profile edit` for your profile.",
			"• `/rules view [user]` and `/rules edit` for your rules of play.",
			"• `/kinks view [user]` and `/kinks edit` for your kinks.",
			"",
			"**Viewing**",
			"View posts the document publicly in an embed. `user` accepts a Discord user ID, a ChastiSafe username such as `zastraea` or `zastraea#0`, or the Discord handle saved when the document was last edited.",
			"",
			"**Editing**",
			"Edit opens a private modal prefilled with your current markdown. Submitting an empty modal clears the document. Documents are capped at 4000 characters, Discord's modal limit.",
			"",
			"Mentions in a document are suppressed, so `@everyone` cannot ping through a profile.",
		),
	},
}

// docText joins lines with newlines. The page bodies read better as a list of
// lines than as one escaped string.
func docText(lines ...string) string {
	return strings.Join(lines, "\n")
}

// cardDocsFields groups the card list so the page stays readable and every
// field stays inside Discord's 1024 character field limit.
func cardDocsFields() []*discordgo.MessageEmbedField {
	return []*discordgo.MessageEmbedField{
		{
			Name: "Progress",
			Value: docText(
				docCard(cs.CardGreen, "Counts toward the greens you need. When you reach the required number, the lock is ready and `/lock open` shows the code."),
				"",
				docCard(cs.CardRed, "You must wait out the lock's regularity time before the next draw. With cumulative picks, several waits can stack."),
			),
		},
		{
			Name: "Yellow cards",
			Value: docText(
				docCard(cs.CardYellowP1, "Adds a red to the deck."),
				docCard(cs.CardYellowP2, "Adds 2 reds to the deck."),
				docCard(cs.CardYellowP3, "Adds 3 reds to the deck."),
				docCard(cs.CardYellowM1, "Removes a red from the deck."),
				docCard(cs.CardYellowM2, "Removes 2 reds from the deck."),
				"",
				cardEmojiMarkup(cs.CardYellow)+" **Yellow +?**: A random or hidden yellow. Its exact effect is not visible until it is drawn.",
				"",
				"The deck does not reveal which yellows remain.",
			),
		},
		{
			Name: "Deck changers",
			Value: docText(
				docCard(cs.CardSticky, "Acts like a red, but returns to the deck, so it can be drawn again."),
				docCard(cs.CardReset, "Rebuilds the deck from the original card ranges. Reset cards stay, and the total locked time does not reset."),
				docCard(cs.CardDoubleUp, "Doubles reds and yellows in the deck. Other card types are not doubled."),
				docCard(cs.CardGoAgain, "Does nothing and lets you draw again. It is added when a lock hides its cards, to disguise the deck size."),
			),
		},
		{
			Name: "Freezes and pauses",
			Value: docText(
				docCard(cs.CardFreeze, "Blocks draws for 2 to 4 times the draw interval. The exact time is hidden."),
				docCard(cs.CardArctic, "A freeze that goes back into the deck, so it can freeze you again."),
				docCard(cs.CardStun, "A freeze that also wipes stacked draws. Draws start accumulating again after your first draw once it ends."),
				docCard(cs.CardDice, "Rolls the dice the template chose and records the result. A keyholder lock freezes until the keyholder unfreezes it; a self lock freezes like a normal freeze."),
			),
		},
		{
			Name: "Wildcard",
			Value: docText(
				docCard(cs.CardPink, "The joker. The keyholder writes a PINK script, so it can do almost anything. The effect runs in ChastiSafe, not in Locksmith."),
			),
		},
	}
}

// commandDocsFields groups every command page into readable fields.
func commandDocsText() string {
	return docText(
		"# Every command",
		"Options in `[brackets]` are optional. Each command lists its reply privacy and its own caveats.",
		"",
		"## Account",
		"**/login** opens a private modal for your ChastiSafe developer code. The code is stored encrypted and is never shown to another member.",
		"**/logout** removes the saved code, ends the watch, and clears notification DMs.",
		"",
		"## Settings",
		"**/settings** opens a private settings message. The timezone menu sets where `/lock progress` days start: pick a region and city, or type an IANA name or an offset such as `UTC+2`. The default is UTC.",
		"",
		"## Locks",
		"**/lock status [public]** lists active locks with cards left, greens needed, draws available, timers, and the next check-in.",
		"**/lock load link:<url>** shows a private preview, then loads it. It asks privately for a keyholder passcode and replies with a generated device code.",
		"**/lock open [ref]** opens a ready lock and shows the device code. The reply is private in servers and normal in DMs.",
		"**/lock share ref:<template>** lets a keyholder publish a template with load, simulation, and ChastiSafe buttons.",
		"**/template create|edit|view|delete** manages your own lock templates. See the Keyholder templates page.",
		"**/lock rate** rates your most recently completed lock.",
		"",
		"## Check-ins and alerts",
		"**/lock checkin [ref] [public]** records a due check-in. `ref` suggests locks that need one. Early presses explain when it is due.",
		"**/lock notify [enabled]** turns draw, check-in, and keyholder change DMs on or off. One lock is watched at a time, and a missing watch is restored at startup.",
		"Notifications are temporary: a newer message replaces the old one, and messages older than a day are deleted.",
		"",
		"## Cards",
		"**/lock draw [auto]** opens the public draw board. **Draw** picks, **Stop** closes. Ready boards offer **Open**, **Put green back**, **Reset**, and **Let keyholder decide**. `auto:true` takes every available draw. Only red, sticky, freeze, arctic, and stun consume a draw; the other cards let the lockee keep drawing.",
		"**/lock deck [ref] [public]** shows the known deck as icons. Hidden cards show backs.",
		"**/lock log [full] [ref] [public]** shows draws from the last five minutes or the whole log. Codes are redacted in public logs.",
		"**/lock progress [ref] [days] [public]** shows signed daily deck changes, draws used, frozen time, greens left, stun losses, and estimated remaining time. `days` limits the report, and days use your `/settings` timezone.",
		"",
		"### Progress details",
		"Signed changes: cards removed from the deck are negative, cards added are positive.",
		"The green tally is drawn over the goal, or `32/?` when an all-greens deck hides its total.",
		"A visible deck is exact. A hidden deck uses stored counts; faces are never read. A double up is exact only when counts exist before and after it. Missing counts show unknown, not a guessed range.",
		"Greens left is estimated from the observed draw mix for hidden decks. Remaining yellows use the observed red/yellow mix and their average known red effect.",
		"Keyholder freeze time is exact. Card freeze time is estimated within 2 to 4 intervals and marked `~`.",
		"Estimated remaining time is consuming cards plus projected yellow reds plus known stun losses, times the draw interval. It excludes freezes, extra draws, doublers, and resets, and is omitted when the requirement cannot be met.",
		"",
		"## History and member documents",
		"**/history [include_test] [include_old] [public]** lists completed locks, newest first. Private replies include codes; public replies never do. TEST locks and locks older than a year are hidden by default.",
		"**/stats [public]** shows total time locked, your longest lock, and your longest streak. TEST and abandoned locks are skipped; the History page has the streak rule.",
		"**/profile view [user]**, **/rules view [user]**, and **/kinks view [user]** share a member document.",
		"**/profile edit**, **/rules edit**, and **/kinks edit** open a private modal. Mentions are suppressed.",
		"",
		"## Bot",
		"**/help [page]** opens these pages privately.",
		"**/changelog** shows recent changes. **/about** introduces Locksmith and links ChastiSafe and the repository.",
	)
}

// docCard renders one card line with its application emoji and log label. An
// unresolved emoji is left out rather than starting the line with a space.
func docCard(card cs.Card, effect string) string {
	emoji := cardEmojiMarkup(card)
	if emoji != "" {
		emoji += " "
	}
	return emoji + "**" + cardLogLabel(card) + "**: " + effect
}

// docsCommand opens the documentation. The page option is generated from the
// registry, so a new page appears in both the index and the command.
func docsCommand() *discordgo.ApplicationCommand {
	choices := make([]*discordgo.ApplicationCommandOptionChoice, 0, len(docsPages))
	for _, page := range docsPages {
		choices = append(choices, &discordgo.ApplicationCommandOptionChoice{
			Name:  page.Title,
			Value: page.Key,
		})
	}
	return &discordgo.ApplicationCommand{
		Name:        "help",
		Description: "Read the Locksmith documentation",
		Options: []*discordgo.ApplicationCommandOption{
			{
				Type:        discordgo.ApplicationCommandOptionString,
				Name:        "page",
				Description: "Open a specific page",
				Required:    false,
				Choices:     choices,
			},
		},
	}
}

// handleDocsCommand posts the index or a requested page privately, so reading
// the docs does not fill the channel. Page buttons edit the ephemeral reply.
func (f *Feature) handleDocsCommand(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	key := docsIndexKey
	if page, ok := stringOption(i.ApplicationCommandData().Options, "page"); ok {
		key = page
	}
	return bot.ReplyEmbed(s, i,
		[]*discordgo.MessageEmbed{docsEmbed(key)},
		docsComponents(key, sessionClientID(s)),
		true,
	)
}

// docsIndexKey is the pseudo page for the index.
const docsIndexKey = "index"

// handleDocsComponent moves an open docs message to another page in place.
func (f *Feature) handleDocsComponent(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	key, ok := docsCustomIDKey(i.MessageComponentData().CustomID)
	if !ok {
		return bot.ReplyEphemeral(s, i, "This page is out of date. Run `/help` again.")
	}

	if err := bot.DeferUpdate(s, i); err != nil {
		return err
	}
	return bot.EditMessage(s, i, "",
		[]*discordgo.MessageEmbed{docsEmbed(key)},
		docsComponents(key, sessionClientID(s)),
	)
}

// docsCustomIDKey validates a docs button and returns its page key.
func docsCustomIDKey(customID string) (string, bool) {
	if customID == docsNamespace+":"+docsIndexKey {
		return docsIndexKey, true
	}
	key := strings.TrimPrefix(customID, docsNamespace+":page:")
	if key == customID || key == "" {
		return "", false
	}
	if _, ok := docsPageByKey(key); !ok {
		return "", false
	}
	return key, true
}

// docsPageByKey finds a page by its command value.
func docsPageByKey(key string) (*docsPage, bool) {
	key = strings.TrimSpace(key)
	for idx := range docsPages {
		if docsPages[idx].Key == key {
			return &docsPages[idx], true
		}
	}
	return nil, false
}

// docsEmbed renders the index or one page.
func docsEmbed(key string) *discordgo.MessageEmbed {
	if key == docsIndexKey {
		return docsIndexEmbed()
	}
	page, ok := docsPageByKey(key)
	if !ok {
		return docsIndexEmbed()
	}

	var fields []*discordgo.MessageEmbedField
	if page.Fields != nil {
		fields = page.Fields()
	}

	footer := fmt.Sprintf("Locksmith docs · Page %d of %d", docsPageNumber(page.Key), len(docsPages))
	if page.Key == "cards" {
		footer += " · Card effects follow the ChastiSafe app help"
	}
	return &discordgo.MessageEmbed{
		Title:       page.Title,
		URL:         repoURL,
		Color:       embedColor,
		Description: page.Description,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: footer},
	}
}

// docsIndexEmbed lists every page with a one-line summary.
func docsIndexEmbed() *discordgo.MessageEmbed {
	var b strings.Builder
	b.WriteString("Your ChastiSafe locks, inside Discord.\n\n")
	b.WriteString("These pages explain what Locksmith does, how a lock moves from template to open, and what every card does. Pick a page below.\n\n")
	for idx, page := range docsPages {
		if idx > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "**%s** · %s", page.Title, page.Blurb)
	}
	b.WriteString("\n\n")
	b.WriteString("-# Every topic page has a **Back to docs** button and links at the bottom.")

	return &discordgo.MessageEmbed{
		Title:       "Locksmith docs",
		URL:         repoURL,
		Color:       embedColor,
		Description: b.String(),
		Footer:      &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Locksmith docs · %d pages", len(docsPages))},
	}
}

// docsPageNumber returns the one-based position of a page.
func docsPageNumber(key string) int {
	for idx := range docsPages {
		if docsPages[idx].Key == key {
			return idx + 1
		}
	}
	return 0
}

// docsComponents renders the navigation and the links under a page.
func docsComponents(key string, clientID string) []discordgo.MessageComponent {
	rows := make([]discordgo.MessageComponent, 0, 3)
	if key == docsIndexKey {
		rows = append(rows, docsPageRows()...)
	} else {
		rows = append(rows, discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Back to docs",
				Style:    discordgo.SecondaryButton,
				CustomID: docsNamespace + ":" + docsIndexKey,
			},
		}})
	}
	rows = append(rows, discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		discordgo.Button{
			Label: "Install to your account",
			Style: discordgo.LinkButton,
			URL:   userInstallURL(clientID),
		},
		discordgo.Button{
			Label: "ChastiSafe",
			Style: discordgo.LinkButton,
			URL:   chastisafeURL,
		},
		discordgo.Button{
			Label: "Repository",
			Style: discordgo.LinkButton,
			URL:   repoURL,
		},
	}})
	return rows
}

// docsPageRows packs the page buttons into rows of five.
func docsPageRows() []discordgo.MessageComponent {
	const perRow = 5
	rows := make([]discordgo.MessageComponent, 0, (len(docsPages)+perRow-1)/perRow)
	for start := 0; start < len(docsPages); start += perRow {
		end := min(start+perRow, len(docsPages))
		buttons := make([]discordgo.MessageComponent, 0, end-start)
		for _, page := range docsPages[start:end] {
			buttons = append(buttons, discordgo.Button{
				Label:    page.Title,
				Style:    discordgo.SecondaryButton,
				CustomID: docsNamespace + ":page:" + page.Key,
			})
		}
		rows = append(rows, discordgo.ActionsRow{Components: buttons})
	}
	return rows
}
