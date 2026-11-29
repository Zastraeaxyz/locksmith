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
	fields := []discordgo.MessageComponent{
		templateTextField("name", "Lock name", "A name only you and your lockees see", d.name, "Quiet Week", false, 100, true),
	}
	if !session.editing {
		fields = append(fields, templateChoiceField("kind", "Lock type", "The template shape cannot be changed after creation.",
			templateKindOptions(d.kind)))
	}
	fields = append(fields,
		templateTextField("description", "Description", "Shown to lockees on the share post", d.description, "What this lock is for", true, 4000, false),
		templateChoiceField("status", "Lock status", "Disabled templates cannot be loaded.", templateStatusOptions(d.status)),
		templateTextField("passcode", "Passcode", "Optional. Lockees must ask you for it.", d.passcode, "Leave blank for none", false, 100, false),
	)
	return templateModal("Lock basics", templateNamespace+":"+templateActionBasic+":"+session.id, fields)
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
			templateChoiceField("hidden", "Hidden at load", "Hide cards or the timer from the lockee at load.",
				templateVisibilityOptions(d.hidden)),
			templateChoiceField("startfrozen", "Start frozen", "Start the lock frozen so no draw is available.",
				templateFreezeOptions(d.startFrozen)),
			templateChoiceField("contact", "Contact keyholder", "Ask the lockee to contact you before loading.",
				templateYesNoOptions(d.contactKeyholder)),
			templateChoiceField("block", "Block double-locking", "Stop a lockee who is already locked by someone else.",
				templateYesNoOptions(d.blockLocked)),
			templateChoiceField("updates", "Lockee updates", "Allow the lockee to update the lock in ChastiSafe.",
				templateYesNoOptions(d.allowUpdates)),
		})
	case templateSectionTiming:
		if d.kind == templateKindTimer {
			return templateModal("Timer range", customID, []discordgo.MessageComponent{
				templateTextField("timermin", "Minimum timer", "The shortest a lockee can choose.", templateDurationValue(d.timerMin), "e.g. 12h, or 0 for none", false, 32, false),
				templateTextField("timermax", "Maximum timer", "The longest a lockee can choose.", templateDurationValue(d.timerMax), "e.g. 2d, or 0 for none", false, 32, false),
			})
		}
		return templateModal("Card rules", customID, []discordgo.MessageComponent{
			templateTextField("regularity", "Draw interval", "How long until the next draw is available.", templateDurationValue(d.regularity), "e.g. 6h, or 0 for manual draws", false, 32, false),
			templateChoiceField("cumulative", "Cumulative picks", "Let unused draws stack up.",
				templateCumulativeOptions(d.cumulative)),
			templateTextField("greens", "Greens needed", "A number, or all greens.", templateGreensValue(d.requiredGreens), "A number, or all", false, 32, false),
		})
	case templateSectionCheckins:
		return templateModal("Check-ins", customID, []discordgo.MessageComponent{
			templateTextField("period", "Check-in period", "How often the lockee must check in.", templateDurationValue(d.checkInPeriod), "e.g. 1d, or 0 for none", false, 32, false),
			templateTextField("tolerance", "Tolerance", "How late a check-in may be.", templateDurationValue(d.checkInTolerance), "e.g. 2h", false, 32, false),
			templateTextField("first", "First check-in", "Time before the first check-in.", templateDurationValue(d.firstCheckIn), "e.g. 12h", false, 32, false),
			templateTextField("penalty", "Missed penalty", "Optional penalty text.", d.checkInMiss, "Optional penalty", false, 200, false),
		})
	case templateSectionResets:
		return templateModal("Auto resets", customID, []discordgo.MessageComponent{
			templateTextField("period", "Reset period", "How often the lock resets.", templateDurationValue(d.autoResetPeriod), "e.g. 7d, or 0 for none", false, 32, false),
			templateTextField("count", "Reset count", "How many times the lock resets.", fmt.Sprintf("%d", d.autoResetCount), "0 for none", false, 8, false),
		})
	case templateSectionHygiene:
		return templateModal("Hygiene unlocks", customID, []discordgo.MessageComponent{
			templateTextField("period", "Unlock period", "How often a hygiene unlock is available.", templateDurationValue(d.hygienePeriod), "e.g. 1d, or 0 for none", false, 32, false),
			templateTextField("duration", "Unlock duration", "How long the hygiene unlock lasts.", templateDurationValue(d.hygieneDuration), "e.g. 1h", false, 32, false),
			templateTextField("first", "First unlock", "Time before the first hygiene unlock.", templateDurationValue(d.firstHygiene), "e.g. 1d", false, 32, false),
			templateTextField("penalty", "Late relock penalty", "Optional penalty text.", d.hygieneRelock, "Optional penalty", false, 200, false),
		})
	case templateSectionExtras:
		return templateModal("Extras", customID, []discordgo.MessageComponent{
			templateTextField("trust", "Trust time", "Time before a guaranteed unlock.", templateDurationValue(d.trustTime), "e.g. 1d, or 0 for none", false, 32, false),
			templateTextField("fakesmin", "Fake locks min", "Minimum fake locks.", fmt.Sprintf("%d", d.fakesMin), "0 for none", false, 8, false),
			templateTextField("fakesmax", "Fake locks max", "Maximum fake locks.", fmt.Sprintf("%d", d.fakesMax), "0 for none", false, 8, false),
			templateTextField("taskroller", "Task roller ID", "Optional ChastiSafe task roller ID.", string(d.taskRollerID), "Optional ID", false, 100, false),
			templateTextField("taskpenalty", "Missed task penalty", "Optional penalty text.", d.taskMissPenalty, "Optional penalty", false, 200, false),
		})
	}
	return nil
}

// templateCardModalData edits one card range. DICE and PINK add their own
// fields, matching the web client's card dialog.
func templateCardModalData(session *templateSession, card cs.Card) *discordgo.InteractionResponseData {
	d := session.draft
	value := d.cards[card]
	fields := []discordgo.MessageComponent{
		templateTextField("min", "Minimum count", "Set both counts to 0 to remove the card.", fmt.Sprintf("%d", value.Min), "0 to remove", false, 8, false),
		templateTextField("max", "Maximum count", "The highest this card can appear.", fmt.Sprintf("%d", value.Max), "0 to remove", false, 8, false),
	}
	switch card {
	case cs.CardDice:
		fields = append(fields,
			templateTextField("dicecount", "Dice count", "How many dice a draw throws.", fmt.Sprintf("%d", d.diceCount), "How many dice", false, 8, false),
			templateTextField("dicefaces", "Dice faces", "How many faces each die has.", fmt.Sprintf("%d", d.diceFaces), "How many faces", false, 8, false),
		)
	case cs.CardPink:
		fields = append(fields, templateTextField("script", "Pink script", "Optional script for the pink card.", d.pinkScript, "Optional script", true, 2000, false))
	}
	title := clip(card.Label(), 45)
	return templateModal(title, templateNamespace+":"+templateActionCard+":"+session.id+":"+string(card), fields)
}

// templateDeleteModalData asks for a typed confirmation.
func templateDeleteModalData(templateID cs.ID) *discordgo.InteractionResponseData {
	return templateModal("Delete template", templateNamespace+":"+templateActionDelete+":"+templateID.String(),
		[]discordgo.MessageComponent{
			templateTextField(templateActionDeleteInput, "Type YES DELETE", "This cannot be undone.", "", templateDeleteConfirmation, false, 20, true),
		},
	)
}

func templateModal(title, customID string, fields []discordgo.MessageComponent) *discordgo.InteractionResponseData {
	return &discordgo.InteractionResponseData{
		Title:      clip(title, 45),
		CustomID:   customID,
		Components: fields,
	}
}

// templateTextField wraps a text input in the Label component Discord recommends
// for modals.
func templateTextField(customID, label, description, value, placeholder string, paragraph bool, maxLen int, required bool) discordgo.MessageComponent {
	style := discordgo.TextInputShort
	if paragraph {
		style = discordgo.TextInputParagraph
	}
	if maxLen <= 0 || maxLen > 4000 {
		maxLen = 200
	}
	return &discordgo.Label{
		Label:       clip(label, 45),
		Description: clip(description, 100),
		Component: &discordgo.TextInput{
			CustomID:    customID,
			Style:       style,
			Value:       clip(value, maxLen),
			Placeholder: clip(placeholder, 100),
			MinLength:   0,
			MaxLength:   maxLen,
			Required:    boolPtr(required),
		},
	}
}

// templateChoiceField wraps a select menu in a Label. A modal select must be
// required, so every choice field here always has a selected option.
func templateChoiceField(customID, label, description string, options []discordgo.SelectMenuOption) discordgo.MessageComponent {
	return &discordgo.Label{
		Label:       clip(label, 45),
		Description: clip(description, 100),
		Component: &discordgo.SelectMenu{
			CustomID:  customID,
			MinValues: intPtr(1),
			MaxValues: 1,
			Required:  boolPtr(true),
			Options:   options,
		},
	}
}

func templateKindOptions(selected templateKind) []discordgo.SelectMenuOption {
	return []discordgo.SelectMenuOption{
		templateOption("Card lock", string(templateKindCard), selected == templateKindCard),
		templateOption("Timer lock", string(templateKindTimer), selected == templateKindTimer),
	}
}

func templateStatusOptions(selected string) []discordgo.SelectMenuOption {
	selected = normalizeStatus(selected)
	return []discordgo.SelectMenuOption{
		templateOption("Enabled", "ENABLED", selected == "ENABLED"),
		templateOption("Disabled", "DISABLED", selected == "DISABLED"),
	}
}

func templateVisibilityOptions(selected string) []discordgo.SelectMenuOption {
	selected = normalizeTriState(selected)
	return []discordgo.SelectMenuOption{
		templateOption("Visible", templateNo, selected == templateNo),
		templateOption("Hidden", templateYes, selected == templateYes),
		templateOption("Random", templateRandom, selected == templateRandom),
	}
}

func templateFreezeOptions(selected string) []discordgo.SelectMenuOption {
	selected = normalizeTriState(selected)
	return []discordgo.SelectMenuOption{
		templateOption("Not frozen", templateNo, selected == templateNo),
		templateOption("Starts frozen", templateYes, selected == templateYes),
		templateOption("Random", templateRandom, selected == templateRandom),
	}
}

func templateCumulativeOptions(selected string) []discordgo.SelectMenuOption {
	selected = normalizeTriState(selected)
	return []discordgo.SelectMenuOption{
		templateOption("Not cumulative", templateNo, selected == templateNo),
		templateOption("Cumulative", templateYes, selected == templateYes),
		templateOption("Random", templateRandom, selected == templateRandom),
	}
}

func templateYesNoOptions(selected bool) []discordgo.SelectMenuOption {
	return []discordgo.SelectMenuOption{
		templateOption("No", templateNo, !selected),
		templateOption("Yes", templateYes, selected),
	}
}

func templateOption(label, value string, selected bool) discordgo.SelectMenuOption {
	return discordgo.SelectMenuOption{Label: clip(label, 100), Value: value, Default: selected}
}

// modalSelectValues reads a select's values from a Label or the older
// ActionRow layout.
func modalSelectValues(components []discordgo.MessageComponent, customID string) []string {
	for _, component := range components {
		switch value := component.(type) {
		case *discordgo.Label:
			if menu, ok := value.Component.(*discordgo.SelectMenu); ok && menu.CustomID == customID {
				return menu.Values
			}
		case *discordgo.ActionsRow:
			for _, inner := range value.Components {
				if menu, ok := inner.(*discordgo.SelectMenu); ok && menu.CustomID == customID {
					return menu.Values
				}
			}
		}
	}
	return nil
}

// modalChoiceValue reads the first selected value. Text inputs are accepted as
// a fallback so old forms and unit tests keep working after the move to Labels.
func modalChoiceValue(components []discordgo.MessageComponent, customID string) string {
	if values := modalSelectValues(components, customID); len(values) > 0 {
		return values[0]
	}
	return modalValue(components, customID)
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

// applyTemplateBasics parses the first form. The caller works on a copy.
func applyTemplateBasics(d *templateDraft, components []discordgo.MessageComponent, editing bool) error {
	name := strings.TrimSpace(modalValue(components, "name"))
	if name == "" {
		return errors.New("The template needs a name.")
	}
	status, err := parseTemplateStatus(modalChoiceValue(components, "status"))
	if err != nil {
		return err
	}
	if !editing {
		kind, err := parseTemplateKind(modalChoiceValue(components, "kind"))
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
	hidden, err := parseTemplateTriState(modalChoiceValue(components, "hidden"))
	if err != nil {
		return fmt.Errorf("Visible at load: %w", err)
	}
	frozen, err := parseTemplateTriState(modalChoiceValue(components, "startfrozen"))
	if err != nil {
		return fmt.Errorf("Start frozen: %w", err)
	}
	contact, err := parseTemplateBool(modalChoiceValue(components, "contact"))
	if err != nil {
		return fmt.Errorf("Contact keyholder: %w", err)
	}
	block, err := parseTemplateBool(modalChoiceValue(components, "block"))
	if err != nil {
		return fmt.Errorf("Block double-locking: %w", err)
	}
	updates, err := parseTemplateBool(modalChoiceValue(components, "updates"))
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
	cumulative, err := parseTemplateTriState(modalChoiceValue(components, "cumulative"))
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
