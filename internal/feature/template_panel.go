package feature

// The template panel is the private message behind /template create and
// /template edit. It renders the draft, opens one section at a time, and keeps
// every change in memory until the keyholder presses Create or Save.

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	cs "github.com/zastraeaxyz/chastisafe-go"
)

// templateSession is one open create or edit form.
type templateSession struct {
	id        string
	ownerID   string
	startedAt time.Time
	editing   bool
	original  *cs.Template
	draft     *templateDraft
}

// templatePanelEmbed summarises the draft. It is the only view the keyholder
// needs while filling the form.
func templatePanelEmbed(d *templateDraft, editing bool, note string) *discordgo.MessageEmbed {
	title := "New lock template"
	action := "Nothing is sent to ChastiSafe until you press **Review & create**."
	if editing {
		title = "Edit: " + displayOr(d.name, "template")
		action = "Changes are sent only when you press **Review & save**."
	}

	description := action
	if strings.TrimSpace(note) != "" {
		description = note + "\n\n" + action
	}

	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: description,
		Color:       embedColor,
	}
	embed.Fields = []*discordgo.MessageEmbedField{
		{
			Name:  "Basics",
			Value: clip(templateBasicsSummary(d), 1024),
		},
		{
			Name:  "Loading",
			Value: clip(templateLoadingSummary(d), 1024),
		},
		{
			Name:  templateTimingFieldName(d),
			Value: clip(templateTimingSummary(d), 1024),
		},
		{
			Name:  "Check-ins",
			Value: clip(templateCheckinSummary(d), 1024),
		},
		{
			Name:  "Purposes",
			Value: clip(templatePurposesSummary(d), 1024),
		},
		{
			Name:  "Resets and hygiene",
			Value: clip(templateResetsSummary(d), 1024),
		},
		{
			Name:  "Extras",
			Value: clip(templateExtrasSummary(d), 1024),
		},
	}
	return embed
}

func templateBasicsSummary(d *templateDraft) string {
	kind := "Timer lock"
	if d.kind == templateKindCard {
		kind = "Card lock"
	}
	passcode := "not set"
	if strings.TrimSpace(d.passcode) != "" {
		passcode = "set"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Name: **%s**\n", displayOr(d.name, "not set"))
	fmt.Fprintf(&b, "Type: %s\n", kind)
	fmt.Fprintf(&b, "Status: %s\n", displayOr(d.status, "ENABLED"))
	fmt.Fprintf(&b, "Passcode: %s\n", passcode)
	if description := strings.TrimSpace(d.description); description != "" {
		fmt.Fprintf(&b, "Description: %s", clip(description, 300))
	}
	return strings.TrimSpace(b.String())
}

func templateLoadingSummary(d *templateDraft) string {
	visibility := "Visible"
	switch normalizeTriState(d.hidden) {
	case templateYes:
		visibility = "Hidden"
	case templateRandom:
		visibility = "Random"
	}
	frozen := "Not frozen"
	switch normalizeTriState(d.startFrozen) {
	case templateYes:
		frozen = "Starts frozen"
	case templateRandom:
		frozen = "Random"
	}
	yesNo := func(value bool) string {
		if value {
			return "yes"
		}
		return "no"
	}
	return fmt.Sprintf(
		"%s at load\nStart frozen: %s\nContact keyholder: %s\nBlock double-locking: %s\nLockee updates: %s",
		visibility, frozen, yesNo(d.contactKeyholder), yesNo(d.blockLocked), yesNo(d.allowUpdates),
	)
}

func templateTimingFieldName(d *templateDraft) string {
	if d.kind == templateKindCard {
		return "Cards"
	}
	return "Timer"
}

func templateTimingSummary(d *templateDraft) string {
	if d.kind == templateKindTimer {
		return fmt.Sprintf(
			"Timer: %s to %s",
			templateDurationText(d.timerMin), templateDurationText(d.timerMax),
		)
	}
	var b strings.Builder
	cards := templateCardsText(d.templateCards())
	if cards == "" {
		b.WriteString("No card ranges yet. Open **Cards** and add at least one.\n")
	} else {
		fmt.Fprintf(&b, "Cards: %s\n", cards)
	}
	fmt.Fprintf(&b, "Greens needed: %s\n", greensText(d.requiredGreens))
	fmt.Fprintf(&b, "Draw interval: %s\n", templateEveryText(d.regularity))
	fmt.Fprintf(&b, "Cumulative picks: %s", templateTriStateText(d.cumulative))
	return b.String()
}

func templateCheckinSummary(d *templateDraft) string {
	if d.checkInPeriod <= 0 {
		return "No periodic check-ins."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Every %s", templateDurationText(d.checkInPeriod))
	if d.checkInTolerance > 0 {
		fmt.Fprintf(&b, ", tolerance %s", templateDurationText(d.checkInTolerance))
	}
	if d.firstCheckIn > 0 {
		fmt.Fprintf(&b, "\nFirst check-in after %s", templateDurationText(d.firstCheckIn))
	}
	if penalty := strings.TrimSpace(d.checkInMiss); penalty != "" {
		fmt.Fprintf(&b, "\nMissed check-in penalty: %s", clip(penalty, 200))
	}
	return b.String()
}

func templatePurposesSummary(d *templateDraft) string {
	if d.allowedPurposes == 0 {
		return "None selected. ChastiSafe will default to Chastity and Test."
	}
	return cs.FormatPurposes(d.allowedPurposes)
}

func templateResetsSummary(d *templateDraft) string {
	var b strings.Builder
	if d.autoResetPeriod > 0 && d.autoResetCount > 0 {
		fmt.Fprintf(&b, "Auto reset: %d times every %s\n", d.autoResetCount, templateDurationText(d.autoResetPeriod))
	} else {
		b.WriteString("Auto reset: off\n")
	}
	if d.hygienePeriod > 0 && d.hygieneDuration > 0 {
		fmt.Fprintf(&b, "Hygiene: every %s for %s", templateDurationText(d.hygienePeriod), templateDurationText(d.hygieneDuration))
		if d.firstHygiene > 0 {
			fmt.Fprintf(&b, ", first after %s", templateDurationText(d.firstHygiene))
		}
		if penalty := strings.TrimSpace(d.hygieneRelock); penalty != "" {
			fmt.Fprintf(&b, "\nLate relock penalty: %s", clip(penalty, 200))
		}
	} else {
		b.WriteString("Hygiene unlocks: off")
	}
	return b.String()
}

func templateExtrasSummary(d *templateDraft) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Trust time: %s\n", templateDurationText(d.trustTime))
	fmt.Fprintf(&b, "Fake locks: %d to %d\n", d.fakesMin, d.fakesMax)
	if normalizeID(d.taskRollerID) != "" {
		fmt.Fprintf(&b, "Task roller: `%s`\n", d.taskRollerID)
	}
	if penalty := strings.TrimSpace(d.taskMissPenalty); penalty != "" {
		fmt.Fprintf(&b, "Missed task penalty: %s", clip(penalty, 200))
	}
	return strings.TrimSpace(b.String())
}

func templateDurationText(value time.Duration) string {
	if value <= 0 {
		return "off"
	}
	return cs.FormatShortDuration(value)
}

func templateEveryText(value time.Duration) string {
	if value <= 0 {
		return "off"
	}
	return "every " + cs.FormatShortDuration(value)
}

func templateTriStateText(value string) string {
	switch normalizeTriState(value) {
	case templateYes:
		return "yes"
	case templateRandom:
		return "random"
	default:
		return "no"
	}
}

// templatePanelComponents is the section menu and the action row.
func templatePanelComponents(session *templateSession) []discordgo.MessageComponent {
	sid := session.id
	review := "Review & create"
	if session.editing {
		review = "Review & save"
	}

	first := []discordgo.MessageComponent{
		templateButton("template:section:"+sid+":basic", "Basics", discordgo.SecondaryButton),
		templateButton("template:section:"+sid+":loading", "Loading", discordgo.SecondaryButton),
		templateButton("template:section:"+sid+":checkins", "Check-ins", discordgo.SecondaryButton),
		templateButton("template:section:"+sid+":resets", "Resets", discordgo.SecondaryButton),
	}
	second := make([]discordgo.MessageComponent, 0, 5)
	if session.draft.kind == templateKindCard {
		first = append(first, templateButton("template:cards:"+sid, "Cards", discordgo.SecondaryButton))
		second = append(second, templateButton("template:section:"+sid+":timing", "Card rules", discordgo.SecondaryButton))
	} else {
		first = append(first, templateButton("template:section:"+sid+":timing", "Timer", discordgo.SecondaryButton))
	}
	second = append(second,
		templateButton("template:section:"+sid+":hygiene", "Hygiene", discordgo.SecondaryButton),
		templateButton("template:section:"+sid+":extras", "Extras", discordgo.SecondaryButton),
		templateButton("template:review:"+sid, review, discordgo.PrimaryButton),
		templateButton("template:cancel:"+sid, "Cancel", discordgo.DangerButton),
	)

	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: first},
		discordgo.ActionsRow{Components: second},
		templatePurposesRow(sid, session.draft),
	}
}

// templatePurposesRow is a multi-select because purposes are optional and
// independent.
func templatePurposesRow(sid string, d *templateDraft) discordgo.MessageComponent {
	menu := &discordgo.SelectMenu{
		CustomID:    "template:purposes:" + sid,
		Placeholder: "Allowed lock purposes",
		MinValues:   intPtr(0),
		MaxValues:   len(templatePurposeOrder),
	}
	for _, entry := range templatePurposeOrder {
		menu.Options = append(menu.Options, discordgo.SelectMenuOption{
			Label:   entry.Label,
			Value:   string(entry.Purpose),
			Default: d.allowedPurposes.Has(entry.Purpose),
		})
	}
	return discordgo.ActionsRow{Components: []discordgo.MessageComponent{menu}}
}

func templateButton(customID, label string, style discordgo.ButtonStyle) discordgo.Button {
	return discordgo.Button{
		CustomID: customID,
		Label:    clip(label, 80),
		Style:    style,
	}
}

// templateReviewComponents is the final confirmation row.
func templateReviewComponents(session *templateSession) []discordgo.MessageComponent {
	action := "Create template"
	if session.editing {
		action = "Save changes"
	}
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			templateButton("template:create:"+session.id, action, discordgo.SuccessButton),
			templateButton("template:back:"+session.id, "Back", discordgo.SecondaryButton),
			templateButton("template:cancel:"+session.id, "Cancel", discordgo.DangerButton),
		}},
	}
}

// templateCardPanelEmbed lists every card in the deck editor.
func templateCardPanelEmbed(d *templateDraft, note string) *discordgo.MessageEmbed {
	description := "Choose a card to set its range. A range of 0 to 0 removes the card. DICE and PINK open extra fields."
	if strings.TrimSpace(note) != "" {
		description = note + "\n\n" + description
	}
	embed := &discordgo.MessageEmbed{
		Title:       "Cards",
		Description: description,
		Color:       embedColor,
	}
	var b strings.Builder
	for _, card := range templateCardOrder {
		value, ok := d.cards[card]
		if !ok || (value.Min <= 0 && value.Max <= 0) {
			fmt.Fprintf(&b, "%s: none\n", card.Short())
			continue
		}
		fmt.Fprintf(&b, "%s: %d to %d\n", card.Short(), value.Min, value.Max)
	}
	embed.Fields = []*discordgo.MessageEmbedField{
		{Name: "Deck", Value: clip(strings.TrimSpace(b.String()), 1024)},
	}
	if d.kind == templateKindCard {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  "Deck rules",
			Value: fmt.Sprintf("Greens needed: %s\nDraw interval: %s\nCumulative picks: %s", greensText(d.requiredGreens), templateEveryText(d.regularity), templateTriStateText(d.cumulative)),
		})
	}
	return embed
}

// templateCardPanelComponents puts one button per card and a way back.
func templateCardPanelComponents(session *templateSession) []discordgo.MessageComponent {
	sid := session.id
	buttons := make([]discordgo.MessageComponent, 0, len(templateCardOrder)+1)
	for _, card := range templateCardOrder {
		label := card.Short() + " -"
		if value, ok := session.draft.cards[card]; ok && (value.Min > 0 || value.Max > 0) {
			label = fmt.Sprintf("%s %d-%d", card.Short(), value.Min, value.Max)
		}
		buttons = append(buttons, templateButton(
			"template:card:"+sid+":"+string(card), label, discordgo.SecondaryButton,
		))
	}
	buttons = append(buttons, templateButton("template:back:"+sid, "Back", discordgo.PrimaryButton))

	rows := make([]discordgo.MessageComponent, 0, 5)
	for start := 0; start < len(buttons); start += 5 {
		end := min(start+5, len(buttons))
		rows = append(rows, discordgo.ActionsRow{Components: buttons[start:end]})
	}
	return rows
}

// templateReviewEmbed is the panel with a clear confirmation note.
func templateReviewEmbed(session *templateSession) *discordgo.MessageEmbed {
	note := "Review the template, then create it on ChastiSafe."
	action := "Press **Create template**."
	if session.editing {
		note = "Review the changes, then save them to ChastiSafe."
		action = "Press **Save changes**."
	}
	embed := templatePanelEmbed(session.draft, session.editing, note+" "+action)
	embed.Title = "Review template"
	return embed
}

// templateViewEmbeds separates what a lockee sees from what only the
// keyholder sees. The first embed reuses the share copy so the two surfaces
// cannot drift.
func templateViewEmbeds(t *cs.Template) []*discordgo.MessageEmbed {
	lockee := &discordgo.MessageEmbed{
		Title:       templateName(t) + " · lockee view",
		Color:       embedColor,
		Description: clip(templateDetails(t, ""), 4096),
	}
	footer := "Template " + t.ID.String()
	if t.IsCardLock() {
		footer += " · card lock"
	} else {
		footer += " · timer lock"
	}
	if t.Lockees > 0 {
		footer += fmt.Sprintf(" · %d loaded", t.Lockees)
	}
	lockee.Footer = &discordgo.MessageEmbedFooter{Text: footer}

	keyholder := &discordgo.MessageEmbed{
		Title:  "Keyholder only",
		Color:  0x9B59B6,
		Fields: templateKeyholderFields(t),
	}
	return []*discordgo.MessageEmbed{lockee, keyholder}
}

func templateKeyholderFields(t *cs.Template) []*discordgo.MessageEmbedField {
	yesNo := func(value bool) string {
		if value {
			return "yes"
		}
		return "no"
	}
	passcode := "not set"
	if strings.TrimSpace(t.Passcode) != "" {
		passcode = "`" + t.Passcode + "`"
	}

	visibility := "visible"
	switch normalizeTriState(t.Hidden) {
	case templateYes:
		visibility = "hidden"
	case templateRandom:
		visibility = "random"
	}
	frozen := "not frozen"
	switch normalizeTriState(t.StartFrozen) {
	case templateYes:
		frozen = "starts frozen"
	case templateRandom:
		frozen = "random"
	}
	loading := fmt.Sprintf(
		"Status: %s\nVisible at load: %s\nStart frozen: %s\nContact keyholder: %s\nBlock double-locking: %s\nLockee updates: %s\nPasscode: %s",
		displayOr(t.Status, "ENABLED"),
		visibility,
		frozen,
		yesNo(t.ContactKeyholder),
		yesNo(t.BlockLocked),
		yesNo(t.AllowUpdates),
		passcode,
	)

	schedule := formatKeyholderSchedule(t)
	extras := formatKeyholderExtras(t)

	fields := []*discordgo.MessageEmbedField{
		{Name: "Loading and access", Value: clip(loading, 1024)},
		{Name: "Schedule", Value: clip(schedule, 1024)},
	}
	if strings.TrimSpace(extras) != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: "Extras", Value: clip(extras, 1024)})
	}
	return fields
}

func formatKeyholderSchedule(t *cs.Template) string {
	var b strings.Builder
	if t.IsCardLock() {
		if cards := templateCardsText(t.Cards); cards != "" {
			fmt.Fprintf(&b, "Cards: %s\n", cards)
		}
		fmt.Fprintf(&b, "Greens needed: %s\n", greensText(t.RequiredGreens))
		fmt.Fprintf(&b, "Draw interval: %s\n", templateEveryText(time.Duration(t.Regularity)*time.Minute))
		fmt.Fprintf(&b, "Cumulative picks: %s\n", templateTriStateText(t.Cumulative))
		if t.DiceCount > 0 || t.DiceFaces > 0 {
			fmt.Fprintf(&b, "Dice: %d d%d\n", t.DiceCount, t.DiceFaces)
		}
	} else {
		fmt.Fprintf(&b, "Timer: %s to %s\n", templateDurationText(time.Duration(t.TimerMin)*time.Second), templateDurationText(time.Duration(t.TimerMax)*time.Second))
	}
	if t.CheckInPeriod > 0 {
		fmt.Fprintf(&b, "Check-ins: every %s", templateDurationText(time.Duration(t.CheckInPeriod)*time.Minute))
		if t.CheckInTolerance > 0 {
			fmt.Fprintf(&b, ", tolerance %s", templateDurationText(time.Duration(t.CheckInTolerance)*time.Minute))
		}
		if t.FirstCheckIn > 0 {
			fmt.Fprintf(&b, ", first %s", templateDurationText(time.Duration(t.FirstCheckIn)*time.Minute))
		}
		b.WriteString("\n")
		if penalty := strings.TrimSpace(string(t.CheckInMissPenalty)); penalty != "" {
			fmt.Fprintf(&b, "Missed check-in penalty: %s\n", clip(penalty, 200))
		}
	}
	if t.AutoResetPeriod > 0 && t.AutoResetCount > 0 {
		fmt.Fprintf(&b, "Auto reset: %d times every %s\n", t.AutoResetCount, templateDurationText(time.Duration(t.AutoResetPeriod)*time.Minute))
	}
	if t.HygieneUnlockPeriod > 0 && t.HygieneUnlockDuration > 0 {
		fmt.Fprintf(&b, "Hygiene: every %s for %s", templateDurationText(time.Duration(t.HygieneUnlockPeriod)*time.Minute), templateDurationText(time.Duration(t.HygieneUnlockDuration)*time.Minute))
		if t.FirstHygieneUnlock > 0 {
			fmt.Fprintf(&b, ", first %s", templateDurationText(time.Duration(t.FirstHygieneUnlock)*time.Minute))
		}
		b.WriteString("\n")
		if penalty := strings.TrimSpace(string(t.HygieneRelockPenalty)); penalty != "" {
			fmt.Fprintf(&b, "Late relock penalty: %s\n", clip(penalty, 200))
		}
	}
	return strings.TrimSpace(b.String())
}

func formatKeyholderExtras(t *cs.Template) string {
	var b strings.Builder
	if t.TrustTime > 0 {
		fmt.Fprintf(&b, "Trust time: %s\n", templateDurationText(time.Duration(t.TrustTime)*time.Second))
	}
	if t.FakesMin > 0 || t.FakesMax > 0 {
		fmt.Fprintf(&b, "Fake locks: %d to %d\n", t.FakesMin, t.FakesMax)
	}
	if normalizeID(t.TaskRollerID) != "" {
		fmt.Fprintf(&b, "Task roller: `%s`\n", t.TaskRollerID)
	}
	if penalty := strings.TrimSpace(string(t.TaskMissPenalty)); penalty != "" {
		fmt.Fprintf(&b, "Missed task penalty: %s\n", clip(penalty, 200))
	}
	if strings.TrimSpace(t.BotName) != "" || normalizeID(t.BotID) != "" {
		fmt.Fprintf(&b, "Bot: %s\n", displayOr(t.BotName, string(t.BotID)))
	}
	if strings.TrimSpace(t.PinkScript) != "" {
		b.WriteString("Pink script: set\n")
	}
	if background := strings.TrimSpace(t.Background); background != "" {
		fmt.Fprintf(&b, "Background: %s", clip(background, 100))
	}
	return strings.TrimSpace(b.String())
}

// templateViewComponents are the actions a keyholder gets on a template.
func templateViewComponents(t *cs.Template, baseURL string) []discordgo.MessageComponent {
	share := templateButton("template:share:"+t.ID.String(), "Share", discordgo.PrimaryButton)
	share.Disabled = templateDisabled(t)
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			share,
			templateButton("template:edit:"+t.ID.String(), "Edit", discordgo.SecondaryButton),
			templateButton("template:delete:"+t.ID.String(), "Delete", discordgo.DangerButton),
			chastisafeLinkButton(baseURL, t.ID),
		}},
	}
}
