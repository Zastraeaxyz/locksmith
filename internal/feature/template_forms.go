package feature

// This file builds the small modals that edit one template section and parses
// their values back into the draft. Discord does not allow a modal submit to
// open another modal, so a validation error is shown on the panel, never as a
// second form.

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	cs "github.com/zastraeaxyz/chastisafe-go"
)

// Modal and component action names. Keeping them in one place makes the
// custom ID parser and the builders agree.
const (
	templateActionBasic        = "basic"
	templateActionSection      = "section"
	templateActionCard         = "card"
	templateActionDelete       = "deleteconfirm"
	templateActionCards        = "cards"
	templateActionPurposes     = "purposes"
	templateActionReview       = "review"
	templateActionCreate       = "create"
	templateActionBack         = "back"
	templateActionCancel       = "cancel"
	templateActionShare        = "share"
	templateActionEdit         = "edit"
	templateActionDeleteButton = "delete"
	templateActionDeleteInput  = "confirm"

	templateSectionBasic    = "basic"
	templateSectionLoading  = "loading"
	templateSectionTiming   = "timing"
	templateSectionCheckins = "checkins"
	templateSectionResets   = "resets"
	templateSectionHygiene  = "hygiene"
	templateSectionExtras   = "extras"

	templateDeleteConfirmation = "YES DELETE"
)

// templateBasicsModalData is the first form. On create it also chooses the
// lock type, because the card and timer sections differ from then on.
func templateBasicsModalData(session *templateSession) *discordgo.InteractionResponseData {
	d := session.draft
	rows := []discordgo.MessageComponent{
		templateTextRow("name", "Lock name", d.name, "A name only you and your lockees see", false, 100, true),
	}
	if !session.editing {
		rows = append(rows, templateTextRow("kind", "Lock type", string(d.kind), "card or timer", false, 12, true))
	}
	rows = append(rows,
		templateTextRow("description", "Description", d.description, "Shown to lockees on the share post", true, 4000, false),
		templateTextRow("status", "Lock status", d.status, "enabled or disabled", false, 12, true),
		templateTextRow("passcode", "Passcode", d.passcode, "Optional. Lockees must ask you for it", false, 100, false),
	)
	return templateModal("Lock basics", templateNamespace+":"+templateActionBasic+":"+session.id, rows)
}

// templateSectionModalData builds the form for one section.
func templateSectionModalData(session *templateSession, section string) *discordgo.InteractionResponseData {
	d := session.draft
	customID := templateNamespace + ":" + templateActionSection + ":" + session.id + ":" + section

	switch section {
	case templateSectionBasic:
		return templateBasicsModalData(session)
	case templateSectionLoading:
		return templateModal("Loading", customID, []discordgo.MessageComponent{
			templateTextRow("hidden", "Hidden at load", templateVisibilityText(d.hidden), "visible, hidden, or random", false, 16, true),
			templateTextRow("startfrozen", "Start frozen", templateTriStateText(d.startFrozen), "yes, no, or random", false, 16, true),
			templateTextRow("contact", "Contact keyholder", templateBoolText(d.contactKeyholder), "yes or no", false, 8, true),
			templateTextRow("block", "Block double-locking", templateBoolText(d.blockLocked), "yes or no", false, 8, true),
			templateTextRow("updates", "Lockee updates", templateBoolText(d.allowUpdates), "yes or no", false, 8, true),
		})
	case templateSectionTiming:
		if d.kind == templateKindTimer {
			return templateModal("Timer range", customID, []discordgo.MessageComponent{
				templateTextRow("timermin", "Minimum timer", templateDurationValue(d.timerMin), "e.g. 12h, or 0 for none", false, 32, false),
				templateTextRow("timermax", "Maximum timer", templateDurationValue(d.timerMax), "e.g. 2d, or 0 for none", false, 32, false),
			})
		}
		return templateModal("Card rules", customID, []discordgo.MessageComponent{
			templateTextRow("regularity", "Draw interval", templateDurationValue(d.regularity), "e.g. 6h, or 0 for manual draws", false, 32, false),
			templateTextRow("cumulative", "Cumulative picks", templateTriStateText(d.cumulative), "yes, no, or random", false, 16, true),
			templateTextRow("greens", "Greens needed", templateGreensValue(d.requiredGreens), "A number, or all", false, 32, false),
		})
	case templateSectionCheckins:
		return templateModal("Check-ins", customID, []discordgo.MessageComponent{
			templateTextRow("period", "Check-in period", templateDurationValue(d.checkInPeriod), "e.g. 1d, or 0 for none", false, 32, false),
			templateTextRow("tolerance", "Tolerance", templateDurationValue(d.checkInTolerance), "How late a check-in may be", false, 32, false),
			templateTextRow("first", "First check-in", templateDurationValue(d.firstCheckIn), "Time before the first one", false, 32, false),
			templateTextRow("penalty", "Missed penalty", d.checkInMiss, "Optional penalty text", false, 200, false),
		})
	case templateSectionResets:
		return templateModal("Auto resets", customID, []discordgo.MessageComponent{
			templateTextRow("period", "Reset period", templateDurationValue(d.autoResetPeriod), "e.g. 7d, or 0 for none", false, 32, false),
			templateTextRow("count", "Reset count", fmt.Sprintf("%d", d.autoResetCount), "How many times to reset", false, 8, false),
		})
	case templateSectionHygiene:
		return templateModal("Hygiene unlocks", customID, []discordgo.MessageComponent{
			templateTextRow("period", "Unlock period", templateDurationValue(d.hygienePeriod), "e.g. 1d, or 0 for none", false, 32, false),
			templateTextRow("duration", "Unlock duration", templateDurationValue(d.hygieneDuration), "How long the unlock lasts", false, 32, false),
			templateTextRow("first", "First unlock", templateDurationValue(d.firstHygiene), "Time before the first one", false, 32, false),
			templateTextRow("penalty", "Late relock penalty", d.hygieneRelock, "Optional penalty text", false, 200, false),
		})
	case templateSectionExtras:
		return templateModal("Extras", customID, []discordgo.MessageComponent{
			templateTextRow("trust", "Trust time", templateDurationValue(d.trustTime), "e.g. 1d, or 0 for none", false, 32, false),
			templateTextRow("fakesmin", "Fake locks min", fmt.Sprintf("%d", d.fakesMin), "0 for none", false, 8, false),
			templateTextRow("fakesmax", "Fake locks max", fmt.Sprintf("%d", d.fakesMax), "0 for none", false, 8, false),
			templateTextRow("taskroller", "Task roller ID", string(d.taskRollerID), "Optional ChastiSafe task roller ID", false, 100, false),
			templateTextRow("taskpenalty", "Missed task penalty", d.taskMissPenalty, "Optional penalty text", false, 200, false),
		})
	}
	return nil
}

// templateCardModalData edits one card range. DICE and PINK add their own
// fields, matching the web client's card dialog.
func templateCardModalData(session *templateSession, card cs.Card) *discordgo.InteractionResponseData {
	d := session.draft
	value := d.cards[card]
	rows := []discordgo.MessageComponent{
		templateTextRow("min", "Minimum count", fmt.Sprintf("%d", value.Min), "0 to remove", false, 8, false),
		templateTextRow("max", "Maximum count", fmt.Sprintf("%d", value.Max), "0 to remove", false, 8, false),
	}
	switch card {
	case cs.CardDice:
		rows = append(rows,
			templateTextRow("dicecount", "Dice count", fmt.Sprintf("%d", d.diceCount), "How many dice", false, 8, false),
			templateTextRow("dicefaces", "Dice faces", fmt.Sprintf("%d", d.diceFaces), "How many faces", false, 8, false),
		)
	case cs.CardPink:
		rows = append(rows, templateTextRow("script", "Pink script", d.pinkScript, "Optional script", true, 2000, false))
	}
	title := clip(card.Label(), 45)
	return templateModal(title, templateNamespace+":"+templateActionCard+":"+session.id+":"+string(card), rows)
}

// templateDeleteModalData asks for a typed confirmation.
func templateDeleteModalData(templateID cs.ID) *discordgo.InteractionResponseData {
	return templateModal("Delete template", templateNamespace+":"+templateActionDelete+":"+templateID.String(),
		[]discordgo.MessageComponent{
			templateTextRow(templateActionDeleteInput, "Type YES DELETE", "", templateDeleteConfirmation, false, 20, true),
		},
	)
}

func templateModal(title, customID string, rows []discordgo.MessageComponent) *discordgo.InteractionResponseData {
	return &discordgo.InteractionResponseData{
		Title:      clip(title, 45),
		CustomID:   customID,
		Components: rows,
	}
}

func templateTextRow(customID, label, value, placeholder string, paragraph bool, maxLen int, required bool) discordgo.MessageComponent {
	style := discordgo.TextInputShort
	if paragraph {
		style = discordgo.TextInputParagraph
	}
	if maxLen <= 0 || maxLen > 4000 {
		maxLen = 200
	}
	return &discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		&discordgo.TextInput{
			CustomID:    customID,
			Label:       clip(label, 45),
			Style:       style,
			Value:       clip(value, maxLen),
			Placeholder: clip(placeholder, 100),
			MinLength:   0,
			MaxLength:   maxLen,
			Required:    required,
		},
	}}
}

func templateDurationValue(value time.Duration) string {
	if value <= 0 {
		return ""
	}
	return cs.FormatShortDuration(value)
}

func parseTemplateKind(raw string) (templateKind, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "card", "card lock", "cardlock":
		return templateKindCard, nil
	case "timer", "timer lock", "timedlock":
		return templateKindTimer, nil
	}
	return "", errors.New("choose card or timer")
}

func parseTemplateBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "yes", "y", "true", "on":
		return true, nil
	case "no", "n", "false", "off":
		return false, nil
	}
	return false, errors.New("choose yes or no")
}

func templateBoolText(value bool) string {
	if value {
		return templateYes
	}
	return templateNo
}

// applyTemplateBasics parses the first form. The caller works on a copy.
func applyTemplateBasics(d *templateDraft, components []discordgo.MessageComponent, editing bool) error {
	name := strings.TrimSpace(modalValue(components, "name"))
	if name == "" {
		return errors.New("The template needs a name.")
	}
	status, err := parseTemplateStatus(modalValue(components, "status"))
	if err != nil {
		return err
	}
	if !editing {
		kind, err := parseTemplateKind(modalValue(components, "kind"))
		if err != nil {
			return err
		}
		switch kind {
		case templateKindCard:
			if d.kind != templateKindCard {
				d.cumulative = templateYes
				d.requiredGreens = templateAllGreens
				d.cards = make(map[cs.Card]templateCardRange)
			}
			d.kind = templateKindCard
		case templateKindTimer:
			d.kind = templateKindTimer
			d.cumulative = templateNo
			d.requiredGreens = 0
			d.cards = make(map[cs.Card]templateCardRange)
		}
	}
	d.name = name
	d.description = strings.TrimSpace(modalValue(components, "description"))
	d.status = status
	d.passcode = strings.TrimSpace(modalValue(components, "passcode"))
	return nil
}

func applyTemplateSection(d *templateDraft, section string, components []discordgo.MessageComponent) error {
	switch section {
	case templateSectionLoading:
		return applyTemplateLoading(d, components)
	case templateSectionTiming:
		return applyTemplateTiming(d, components)
	case templateSectionCheckins:
		return applyTemplateCheckins(d, components)
	case templateSectionResets:
		return applyTemplateResets(d, components)
	case templateSectionHygiene:
		return applyTemplateHygiene(d, components)
	case templateSectionExtras:
		return applyTemplateExtras(d, components)
	}
	return nil
}

func applyTemplateLoading(d *templateDraft, components []discordgo.MessageComponent) error {
	hidden, err := parseTemplateTriState(modalValue(components, "hidden"))
	if err != nil {
		return fmt.Errorf("Visible at load: %w", err)
	}
	frozen, err := parseTemplateTriState(modalValue(components, "startfrozen"))
	if err != nil {
		return fmt.Errorf("Start frozen: %w", err)
	}
	contact, err := parseTemplateBool(modalValue(components, "contact"))
	if err != nil {
		return fmt.Errorf("Contact keyholder: %w", err)
	}
	block, err := parseTemplateBool(modalValue(components, "block"))
	if err != nil {
		return fmt.Errorf("Block double-locking: %w", err)
	}
	updates, err := parseTemplateBool(modalValue(components, "updates"))
	if err != nil {
		return fmt.Errorf("Lockee updates: %w", err)
	}
	d.hidden = hidden
	d.startFrozen = frozen
	d.contactKeyholder = contact
	d.blockLocked = block
	d.allowUpdates = updates
	return nil
}

func applyTemplateTiming(d *templateDraft, components []discordgo.MessageComponent) error {
	if d.kind == templateKindTimer {
		timerMin, err := parseTemplateDuration(modalValue(components, "timermin"))
		if err != nil {
			return fmt.Errorf("Minimum timer: %w", err)
		}
		timerMax, err := parseTemplateDuration(modalValue(components, "timermax"))
		if err != nil {
			return fmt.Errorf("Maximum timer: %w", err)
		}
		if _, err := wholeSeconds(timerMin); err != nil {
			return fmt.Errorf("Minimum timer: %w", err)
		}
		if _, err := wholeSeconds(timerMax); err != nil {
			return fmt.Errorf("Maximum timer: %w", err)
		}
		if timerMax > 0 && timerMin > timerMax {
			return errors.New("The minimum timer is larger than the maximum.")
		}
		d.timerMin = timerMin
		d.timerMax = timerMax
		return nil
	}

	regularity, err := parseTemplateMinutes(modalValue(components, "regularity"))
	if err != nil {
		return fmt.Errorf("Draw interval: %w", err)
	}
	cumulative, err := parseTemplateTriState(modalValue(components, "cumulative"))
	if err != nil {
		return fmt.Errorf("Cumulative picks: %w", err)
	}
	greens, err := parseTemplateGreens(modalValue(components, "greens"))
	if err != nil {
		return fmt.Errorf("Greens needed: %w", err)
	}
	d.regularity = regularity
	d.cumulative = cumulative
	d.requiredGreens = greens
	return nil
}

func applyTemplateCheckins(d *templateDraft, components []discordgo.MessageComponent) error {
	period, err := parseTemplateMinutes(modalValue(components, "period"))
	if err != nil {
		return fmt.Errorf("Check-in period: %w", err)
	}
	tolerance, err := parseTemplateMinutes(modalValue(components, "tolerance"))
	if err != nil {
		return fmt.Errorf("Tolerance: %w", err)
	}
	first, err := parseTemplateMinutes(modalValue(components, "first"))
	if err != nil {
		return fmt.Errorf("First check-in: %w", err)
	}
	d.checkInPeriod = period
	d.checkInTolerance = tolerance
	d.firstCheckIn = first
	d.checkInMiss = strings.TrimSpace(modalValue(components, "penalty"))
	return nil
}

func applyTemplateResets(d *templateDraft, components []discordgo.MessageComponent) error {
	period, err := parseTemplateMinutes(modalValue(components, "period"))
	if err != nil {
		return fmt.Errorf("Reset period: %w", err)
	}
	count, err := parseTemplateInt(modalValue(components, "count"), 0, 1000)
	if err != nil {
		return fmt.Errorf("Reset count: %w", err)
	}
	d.autoResetPeriod = period
	d.autoResetCount = count
	return nil
}

func applyTemplateHygiene(d *templateDraft, components []discordgo.MessageComponent) error {
	period, err := parseTemplateMinutes(modalValue(components, "period"))
	if err != nil {
		return fmt.Errorf("Unlock period: %w", err)
	}
	duration, err := parseTemplateMinutes(modalValue(components, "duration"))
	if err != nil {
		return fmt.Errorf("Unlock duration: %w", err)
	}
	first, err := parseTemplateMinutes(modalValue(components, "first"))
	if err != nil {
		return fmt.Errorf("First unlock: %w", err)
	}
	d.hygienePeriod = period
	d.hygieneDuration = duration
	d.firstHygiene = first
	d.hygieneRelock = strings.TrimSpace(modalValue(components, "penalty"))
	return nil
}

func applyTemplateExtras(d *templateDraft, components []discordgo.MessageComponent) error {
	trust, err := parseTemplateDuration(modalValue(components, "trust"))
	if err != nil {
		return fmt.Errorf("Trust time: %w", err)
	}
	if _, err := wholeSeconds(trust); err != nil {
		return fmt.Errorf("Trust time: %w", err)
	}
	fakesMin, err := parseTemplateInt(modalValue(components, "fakesmin"), 0, 100)
	if err != nil {
		return fmt.Errorf("Fake locks min: %w", err)
	}
	fakesMax, err := parseTemplateInt(modalValue(components, "fakesmax"), 0, 100)
	if err != nil {
		return fmt.Errorf("Fake locks max: %w", err)
	}
	if fakesMax > 0 && fakesMin > fakesMax {
		return errors.New("Fake locks minimum is larger than the maximum.")
	}
	d.trustTime = trust
	d.fakesMin = fakesMin
	d.fakesMax = fakesMax
	d.taskRollerID = cs.ID(strings.TrimSpace(modalValue(components, "taskroller")))
	d.taskMissPenalty = strings.TrimSpace(modalValue(components, "taskpenalty"))
	return nil
}

func applyTemplateCard(d *templateDraft, card cs.Card, components []discordgo.MessageComponent) error {
	minValue, err := parseTemplateInt(modalValue(components, "min"), 0, 999)
	if err != nil {
		return fmt.Errorf("Minimum count: %w", err)
	}
	maxValue, err := parseTemplateInt(modalValue(components, "max"), 0, 999)
	if err != nil {
		return fmt.Errorf("Maximum count: %w", err)
	}
	if maxValue > 0 && minValue > maxValue {
		return errors.New("The minimum count is larger than the maximum.")
	}

	if minValue == 0 && maxValue == 0 {
		delete(d.cards, card)
	} else {
		d.cards[card] = templateCardRange{Min: minValue, Max: maxValue}
	}

	switch card {
	case cs.CardDice:
		count, err := parseTemplateInt(modalValue(components, "dicecount"), 1, 99)
		if err != nil {
			return fmt.Errorf("Dice count: %w", err)
		}
		faces, err := parseTemplateInt(modalValue(components, "dicefaces"), 1, 99)
		if err != nil {
			return fmt.Errorf("Dice faces: %w", err)
		}
		d.diceCount = count
		d.diceFaces = faces
	case cs.CardPink:
		d.pinkScript = modalValue(components, "script")
	}
	return nil
}
