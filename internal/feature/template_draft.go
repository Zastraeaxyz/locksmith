package feature

// The template draft is the in-memory form state behind /template create and
// /template edit. It mirrors the fields the ChastiSafe web client sends, so a
// draft can be turned into one create payload or a minimal update patch.
//
// Nothing here touches Discord or the network. The payload builders and the
// parsers are pure so the form rules have one test surface.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	cs "github.com/zastraeaxyz/chastisafe-go"
)

const (
	// templateAllGreens is ChastiSafe's sentinel for "every green".
	templateAllGreens = 1001
	// templateDefaultBackground matches the web client's default.
	templateDefaultBackground = "pexels-pixabay-65650.jpg"

	templateNo     = "no"
	templateYes    = "yes"
	templateRandom = "randomize"
)

// templateKind is the two shapes the ChastiSafe create form offers.
type templateKind string

const (
	templateKindCard  templateKind = "card"
	templateKindTimer templateKind = "timer"
)

// templateCardRange is one card's minimum and maximum in a draft deck.
type templateCardRange struct {
	Min int
	Max int
}

// templateDraft is one unsaved or editing template. Durations are typed so the
// rest of the form never deals with ChastiSafe's mixed units.
type templateDraft struct {
	name        string
	kind        templateKind
	description string
	status      string
	passcode    string

	hidden           string
	startFrozen      string
	contactKeyholder bool
	blockLocked      bool
	allowUpdates     bool

	timerMin time.Duration
	timerMax time.Duration

	cards          map[cs.Card]templateCardRange
	regularity     time.Duration
	cumulative     string
	requiredGreens int
	diceCount      int
	diceFaces      int

	checkInPeriod    time.Duration
	checkInTolerance time.Duration
	firstCheckIn     time.Duration
	checkInMiss      string

	autoResetPeriod time.Duration
	autoResetCount  int

	hygienePeriod   time.Duration
	hygieneDuration time.Duration
	firstHygiene    time.Duration
	hygieneRelock   string

	trustTime       time.Duration
	fakesMin        int
	fakesMax        int
	taskRollerID    cs.ID
	taskMissPenalty string
	botID           cs.ID
	botName         string
	background      string
	pinkScript      string
	allowedPurposes cs.PurposeMask
}

// newTemplateDraft returns the defaults the ChastiSafe form starts with.
func newTemplateDraft(kind templateKind) *templateDraft {
	cumulative := templateNo
	requiredGreens := 0
	if kind == templateKindCard {
		cumulative = templateYes
		requiredGreens = templateAllGreens
	}
	return &templateDraft{
		kind:            kind,
		status:          "ENABLED",
		hidden:          templateNo,
		startFrozen:     templateNo,
		allowUpdates:    true,
		cumulative:      cumulative,
		requiredGreens:  requiredGreens,
		diceCount:       1,
		diceFaces:       6,
		background:      templateDefaultBackground,
		cards:           make(map[cs.Card]templateCardRange),
		allowedPurposes: cs.PurposeMaskChastity | cs.PurposeMaskTest,
	}
}

// copyDraft returns a deep copy so a failed section cannot half-apply.
func copyDraft(d *templateDraft) *templateDraft {
	if d == nil {
		return nil
	}
	out := *d
	out.cards = make(map[cs.Card]templateCardRange, len(d.cards))
	for card, value := range d.cards {
		out.cards[card] = value
	}
	return &out
}

// draftFromTemplate turns the private edit shape into form state.
func draftFromTemplate(t *cs.Template) *templateDraft {
	if t == nil {
		return nil
	}
	kind := templateKindTimer
	if t.IsCardLock() {
		kind = templateKindCard
	}
	d := &templateDraft{
		name:             strings.TrimSpace(t.LockName),
		kind:             kind,
		description:      t.Description,
		status:           strings.ToUpper(strings.TrimSpace(t.Status)),
		passcode:         t.Passcode,
		hidden:           normalizeTriState(t.Hidden),
		startFrozen:      normalizeTriState(t.StartFrozen),
		contactKeyholder: t.ContactKeyholder,
		blockLocked:      t.BlockLocked,
		allowUpdates:     t.AllowUpdates,
		timerMin:         time.Duration(t.TimerMin) * time.Second,
		timerMax:         time.Duration(t.TimerMax) * time.Second,
		cards:            make(map[cs.Card]templateCardRange, len(t.Cards)),
		regularity:       time.Duration(t.Regularity) * time.Minute,
		cumulative:       normalizeTriState(t.Cumulative),
		requiredGreens:   t.RequiredGreens,
		diceCount:        t.DiceCount,
		diceFaces:        t.DiceFaces,
		checkInPeriod:    time.Duration(t.CheckInPeriod) * time.Minute,
		checkInTolerance: time.Duration(t.CheckInTolerance) * time.Minute,
		firstCheckIn:     time.Duration(t.FirstCheckIn) * time.Minute,
		checkInMiss:      string(t.CheckInMissPenalty),
		autoResetPeriod:  time.Duration(t.AutoResetPeriod) * time.Minute,
		autoResetCount:   t.AutoResetCount,
		hygienePeriod:    time.Duration(t.HygieneUnlockPeriod) * time.Minute,
		hygieneDuration:  time.Duration(t.HygieneUnlockDuration) * time.Minute,
		firstHygiene:     time.Duration(t.FirstHygieneUnlock) * time.Minute,
		hygieneRelock:    string(t.HygieneRelockPenalty),
		trustTime:        time.Duration(t.TrustTime) * time.Second,
		fakesMin:         t.FakesMin,
		fakesMax:         t.FakesMax,
		taskRollerID:     normalizeID(t.TaskRollerID),
		taskMissPenalty:  string(t.TaskMissPenalty),
		botID:            normalizeID(t.BotID),
		botName:          t.BotName,
		background:       t.Background,
		pinkScript:       t.PinkScript,
		allowedPurposes:  t.AllowedPurposes,
	}
	for _, card := range t.Cards {
		if card.Max <= 0 && card.Min <= 0 {
			continue
		}
		d.cards[card.Name] = templateCardRange{Min: card.Min, Max: card.Max}
	}
	if d.status == "" {
		d.status = "ENABLED"
	}
	if d.cumulative == "" {
		d.cumulative = templateNo
	}
	if d.diceCount <= 0 {
		d.diceCount = 1
	}
	if d.diceFaces <= 0 {
		d.diceFaces = 6
	}
	return d
}

func normalizeTriState(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case templateYes, "true", "1", "on":
		return templateYes
	case templateRandom, "random":
		return templateRandom
	default:
		return templateNo
	}
}

func normalizeID(value cs.ID) cs.ID {
	if strings.TrimSpace(value.String()) == "0" {
		return ""
	}
	return cs.ID(strings.TrimSpace(value.String()))
}

func normalizeStatus(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "DISABLED") {
		return "DISABLED"
	}
	return "ENABLED"
}

// templatePayload builds one ChastiSafe create payload. It starts from the
// defaults the web form sends and fills every field the draft exposes.
func (d *templateDraft) createPayload() (map[string]any, error) {
	if d == nil {
		return nil, errors.New("template is empty")
	}
	name := strings.TrimSpace(d.name)
	if name == "" {
		return nil, errors.New("Give the template a name.")
	}
	if d.kind != templateKindCard && d.kind != templateKindTimer {
		return nil, errors.New("Choose a card or timer lock.")
	}
	if d.timerMin < 0 || d.timerMax < 0 {
		return nil, errors.New("Timer bounds cannot be negative.")
	}
	if d.timerMax > 0 && d.timerMin > d.timerMax {
		return nil, errors.New("The minimum timer is larger than the maximum timer.")
	}
	if d.kind == templateKindTimer && d.timerMax <= 0 {
		return nil, errors.New("Set a maximum timer before creating a timer lock.")
	}
	regularity, err := wholeMinutes(d.regularity)
	if err != nil {
		return nil, fmt.Errorf("Draw interval: %w", err)
	}
	for _, entry := range []struct {
		label string
		value time.Duration
	}{
		{"Check-in period", d.checkInPeriod},
		{"Check-in tolerance", d.checkInTolerance},
		{"First check-in", d.firstCheckIn},
		{"Auto reset period", d.autoResetPeriod},
		{"Hygiene period", d.hygienePeriod},
		{"Hygiene duration", d.hygieneDuration},
		{"First hygiene unlock", d.firstHygiene},
	} {
		if _, err := wholeMinutes(entry.value); err != nil {
			return nil, fmt.Errorf("%s: %w", entry.label, err)
		}
	}
	for _, entry := range []struct {
		label string
		value time.Duration
	}{
		{"Minimum timer", d.timerMin},
		{"Maximum timer", d.timerMax},
		{"Trust time", d.trustTime},
	} {
		if _, err := wholeSeconds(entry.value); err != nil {
			return nil, fmt.Errorf("%s: %w", entry.label, err)
		}
	}

	status := normalizeStatus(d.status)
	hidden := normalizeTriState(d.hidden)
	startFrozen := normalizeTriState(d.startFrozen)
	cumulative := normalizeTriState(d.cumulative)
	if d.cumulative == "" {
		cumulative = templateNo
	}

	allowed := d.allowedPurposes
	if allowed == 0 {
		allowed = cs.PurposeMaskChastity | cs.PurposeMaskTest
	}

	lockType := "TIMEDLOCK"
	requiredGreens := 0
	cards := make([]map[string]any, 0, len(d.cards))
	if d.kind == templateKindCard {
		lockType = "CARDLOCK"
		requiredGreens = d.requiredGreens
		if requiredGreens < 0 || requiredGreens > templateAllGreens {
			return nil, errors.New("Greens required must be all or a number from 0 to 1000.")
		}
		usable := 0
		for _, card := range templateCardOrder {
			value, ok := d.cards[card]
			if !ok || (value.Min <= 0 && value.Max <= 0) {
				continue
			}
			if value.Min < 0 || value.Max < 0 || value.Min > value.Max {
				return nil, fmt.Errorf("%s has an invalid range.", card.Label())
			}
			if value.Max > 0 {
				usable++
			}
			cards = append(cards, map[string]any{
				"name": string(card),
				"min":  value.Min,
				"max":  value.Max,
			})
		}
		if usable == 0 {
			return nil, errors.New("Add at least one card range before creating a card lock.")
		}
	} else if len(d.cards) > 0 {
		for _, value := range d.cards {
			if value.Max > 0 {
				return nil, errors.New("A timer lock cannot have card ranges.")
			}
		}
	}

	diceCount := d.diceCount
	if diceCount <= 0 {
		diceCount = 1
	}
	diceFaces := d.diceFaces
	if diceFaces <= 0 {
		diceFaces = 6
	}
	background := strings.TrimSpace(d.background)
	if background == "" {
		background = templateDefaultBackground
	}
	trustSeconds, _ := wholeSeconds(d.trustTime)
	timerMin, _ := wholeSeconds(d.timerMin)
	timerMax, _ := wholeSeconds(d.timerMax)

	return map[string]any{
		"id":                       "id",
		"keyholder":                nil,
		"lockname":                 name,
		"locktype":                 lockType,
		"hidden":                   hidden,
		"startfrozen":              startFrozen,
		"checkinperiod":            minutesValue(d.checkInPeriod),
		"checkintolerance":         minutesValue(d.checkInTolerance),
		"firstcheckin":             minutesValue(d.firstCheckIn),
		"checkInMissPenalty":       strings.TrimSpace(d.checkInMiss),
		"timerMin":                 timerMin,
		"timerMax":                 timerMax,
		"cumulative":               cumulative,
		"regularity":               regularity,
		"autoresetperiod":          minutesValue(d.autoResetPeriod),
		"autoresetcount":           max(d.autoResetCount, 0),
		"cards":                    cards,
		"requiredgreens":           requiredGreens,
		"botid":                    optionalID(d.botID),
		"botname":                  optionalString(d.botName),
		"contactkeyholder":         d.contactKeyholder,
		"blocklocked":              d.blockLocked,
		"blocktestlocks":           false,
		"fakesmin":                 max(d.fakesMin, 0),
		"fakesmax":                 max(d.fakesMax, 0),
		"trusttime":                trustSeconds,
		"dicecount":                diceCount,
		"dicefaces":                diceFaces,
		"lockees":                  0,
		"hygieneunlockperiod":      minutesValue(d.hygienePeriod),
		"hygieneunlockduration":    minutesValue(d.hygieneDuration),
		"firsthygieneunlock":       minutesValue(d.firstHygiene),
		"hygieneRelockMissPenalty": strings.TrimSpace(d.hygieneRelock),
		"taskrollerid":             optionalID(d.taskRollerID),
		"taskMissPenalty":          strings.TrimSpace(d.taskMissPenalty),
		"status":                   status,
		"allowedpurposes":          int(allowed),
		"minimumduration":          0,
		"minimumdurationenabled":   false,
		"allowupdates":             d.allowUpdates,
		"description":              strings.TrimSpace(d.description),
		"passcode":                 optionalString(d.passcode),
		"pinkscript":               d.pinkScript,
		"background":               background,
	}, nil
}

// validateForSave runs the rules that apply to both create and edit.
func (d *templateDraft) validateForSave() error {
	if d == nil {
		return errors.New("template is empty")
	}
	if strings.TrimSpace(d.name) == "" {
		return errors.New("The template needs a name.")
	}
	if d.timerMin < 0 || d.timerMax < 0 {
		return errors.New("Timer bounds cannot be negative.")
	}
	if d.timerMax > 0 && d.timerMin > d.timerMax {
		return errors.New("The minimum timer is larger than the maximum timer.")
	}
	if d.kind == templateKindTimer && d.timerMax <= 0 {
		return errors.New("Set a maximum timer before saving a timer lock.")
	}
	if d.kind == templateKindCard {
		usable := 0
		for _, value := range d.cards {
			if value.Min < 0 || value.Max < 0 || value.Min > value.Max {
				return errors.New("A card range is invalid. Minimum cannot exceed maximum.")
			}
			if value.Max > 0 {
				usable++
			}
		}
		if usable == 0 {
			return errors.New("Add at least one card range before saving a card lock.")
		}
	}
	return nil
}

// templatePatch builds one update payload with only the fields that differ
// from the template the edit started from.
func (d *templateDraft) templatePatch(original *cs.Template) (map[string]any, error) {
	if d == nil || original == nil {
		return nil, errors.New("template is empty")
	}
	if err := d.validateForSave(); err != nil {
		return nil, err
	}
	payload := map[string]any{"templateId": original.ID}

	setString := func(key, value, old string) {
		if strings.TrimSpace(value) != strings.TrimSpace(old) {
			payload[key] = strings.TrimSpace(value)
		}
	}
	setBool := func(key string, value, old bool) {
		if value != old {
			payload[key] = value
		}
	}
	setInt := func(key string, value, old int) {
		if value != old {
			payload[key] = value
		}
	}
	setMinutes := func(key string, value time.Duration, oldMinutes int) error {
		minutes, err := wholeMinutes(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if minutes != oldMinutes {
			payload[key] = minutes
		}
		return nil
	}
	setSeconds := func(key string, value time.Duration, oldSeconds int) error {
		seconds, err := wholeSeconds(value)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if seconds != oldSeconds {
			payload[key] = seconds
		}
		return nil
	}

	setString("lockname", d.name, original.LockName)
	setString("description", d.description, original.Description)
	if strings.TrimSpace(d.passcode) != strings.TrimSpace(original.Passcode) {
		payload["passcode"] = optionalString(d.passcode)
	}
	setString("status", normalizeStatus(d.status), normalizeStatus(original.Status))
	setString("hidden", normalizeTriState(d.hidden), normalizeTriState(original.Hidden))
	setString("startfrozen", normalizeTriState(d.startFrozen), normalizeTriState(original.StartFrozen))
	setBool("contactkeyholder", d.contactKeyholder, original.ContactKeyholder)
	setBool("blocklocked", d.blockLocked, original.BlockLocked)
	setBool("allowupdates", d.allowUpdates, original.AllowUpdates)
	setString("cumulative", normalizeTriState(d.cumulative), normalizeTriState(original.Cumulative))

	if err := setMinutes("regularity", d.regularity, original.Regularity); err != nil {
		return nil, err
	}
	if err := setSeconds("timerMin", d.timerMin, original.TimerMin); err != nil {
		return nil, err
	}
	if err := setSeconds("timerMax", d.timerMax, original.TimerMax); err != nil {
		return nil, err
	}
	if err := setMinutes("checkinperiod", d.checkInPeriod, original.CheckInPeriod); err != nil {
		return nil, err
	}
	if err := setMinutes("checkintolerance", d.checkInTolerance, original.CheckInTolerance); err != nil {
		return nil, err
	}
	if err := setMinutes("firstcheckin", d.firstCheckIn, original.FirstCheckIn); err != nil {
		return nil, err
	}
	setString("checkInMissPenalty", d.checkInMiss, string(original.CheckInMissPenalty))
	if err := setMinutes("autoresetperiod", d.autoResetPeriod, original.AutoResetPeriod); err != nil {
		return nil, err
	}
	setInt("autoresetcount", max(d.autoResetCount, 0), original.AutoResetCount)
	if err := setMinutes("hygieneunlockperiod", d.hygienePeriod, original.HygieneUnlockPeriod); err != nil {
		return nil, err
	}
	if err := setMinutes("hygieneunlockduration", d.hygieneDuration, original.HygieneUnlockDuration); err != nil {
		return nil, err
	}
	if err := setMinutes("firsthygieneunlock", d.firstHygiene, original.FirstHygieneUnlock); err != nil {
		return nil, err
	}
	setString("hygieneRelockMissPenalty", d.hygieneRelock, string(original.HygieneRelockPenalty))
	if err := setSeconds("trusttime", d.trustTime, original.TrustTime); err != nil {
		return nil, err
	}
	setInt("fakesmin", max(d.fakesMin, 0), original.FakesMin)
	setInt("fakesmax", max(d.fakesMax, 0), original.FakesMax)
	if normalizeID(d.taskRollerID) != normalizeID(original.TaskRollerID) {
		payload["taskrollerid"] = optionalID(d.taskRollerID)
	}
	setString("taskMissPenalty", d.taskMissPenalty, string(original.TaskMissPenalty))
	if normalizeID(d.botID) != normalizeID(original.BotID) {
		payload["botid"] = optionalID(d.botID)
	}
	setString("botname", d.botName, original.BotName)
	if d.allowedPurposes != original.AllowedPurposes {
		payload["allowedpurposes"] = int(d.allowedPurposes)
	}
	setString("background", d.background, original.Background)

	if len(payload) == 1 {
		return nil, nil
	}
	return payload, nil
}

// templateCardChanges returns the card ranges that need an updatecardrange
// call after an edit.
func (d *templateDraft) templateCardChanges(original *cs.Template) []cs.CardRange {
	if d == nil || original == nil || d.kind != templateKindCard {
		return nil
	}
	old := make(map[cs.Card]templateCardRange, len(original.Cards))
	for _, card := range original.Cards {
		if card.Max > 0 || card.Min > 0 {
			old[card.Name] = templateCardRange{Min: card.Min, Max: card.Max}
		}
	}
	usable := func(value templateCardRange) bool {
		return value.Max > 0 || value.Min > 0
	}

	var out []cs.CardRange
	for _, card := range templateCardOrder {
		newValue, newSet := d.cards[card]
		oldValue, oldSet := old[card]
		newSet = newSet && usable(newValue)
		oldSet = oldSet && usable(oldValue)

		changed := newSet != oldSet
		if newSet && oldSet && (newValue.Min != oldValue.Min || newValue.Max != oldValue.Max) {
			changed = true
		}

		change := cs.CardRange{Card: card}
		if newSet {
			change.Min = newValue.Min
			change.Max = newValue.Max
		}

		switch card {
		case cs.CardGreen:
			if oldSet || newSet {
				if d.requiredGreens != original.RequiredGreens {
					changed = true
				}
				// The web dialog always sends the green requirement with a
				// green range, so a range-only edit cannot clear it.
				greens := d.requiredGreens
				change.GreensRequired = &greens
			}
		case cs.CardDice:
			if oldSet || newSet {
				if d.diceCount != original.DiceCount || d.diceFaces != original.DiceFaces {
					changed = true
				}
				count := d.diceCount
				faces := d.diceFaces
				change.DiceCount = &count
				change.DiceFaces = &faces
			}
		case cs.CardPink:
			if oldSet || newSet {
				if d.pinkScript != original.PinkScript {
					changed = true
				}
				script := d.pinkScript
				change.PinkScript = &script
			}
		}

		if changed {
			out = append(out, change)
		}
	}
	return out
}

func minutesValue(value time.Duration) int {
	return int(value / time.Minute)
}

func wholeMinutes(value time.Duration) (int, error) {
	if value == 0 {
		return 0, nil
	}
	if value%time.Minute != 0 {
		return 0, errors.New("must be a whole number of minutes")
	}
	return int(value / time.Minute), nil
}

func wholeSeconds(value time.Duration) (int, error) {
	if value%time.Second != 0 {
		return 0, errors.New("must be a whole number of seconds")
	}
	return int(value / time.Second), nil
}

func optionalString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.TrimSpace(value)
}

func optionalID(value cs.ID) any {
	if strings.TrimSpace(value.String()) == "" || value.String() == "0" {
		return nil
	}
	return value
}

// parseTemplateDuration accepts ChastiSafe-style durations and the off words
// the form uses for an optional window.
func parseTemplateDuration(raw string) (time.Duration, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "", "off", "none", "0":
		return 0, nil
	}
	duration, err := cs.ParseDuration(strings.ReplaceAll(value, " ", ""))
	if err != nil {
		return 0, errors.New("use a duration such as 90m, 12h, or 1d 6h")
	}
	if duration < 0 {
		return 0, errors.New("duration cannot be negative")
	}
	return duration, nil
}

// parseTemplateMinutes parses a duration and requires whole minutes, which is
// what ChastiSafe stores for schedules.
func parseTemplateMinutes(raw string) (time.Duration, error) {
	duration, err := parseTemplateDuration(raw)
	if err != nil {
		return 0, err
	}
	if _, err := wholeMinutes(duration); err != nil {
		return 0, err
	}
	return duration, nil
}

func parseTemplateInt(raw string, minValue, maxValue int) (int, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return 0, errors.New("enter a number")
	}
	number, err := strconv.Atoi(value)
	if err != nil {
		return 0, errors.New("enter a whole number")
	}
	if number < minValue || number > maxValue {
		return 0, fmt.Errorf("use a number from %d to %d", minValue, maxValue)
	}
	return number, nil
}

// parseTemplateGreens accepts a count or the word all.
func parseTemplateGreens(raw string) (int, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "", "all", "every", "all greens":
		return templateAllGreens, nil
	}
	return parseTemplateInt(value, 0, templateAllGreens-1)
}

func templateGreensValue(greens int) string {
	if greens == templateAllGreens {
		return "all"
	}
	return strconv.Itoa(greens)
}

func templateVisibilityText(value string) string {
	switch normalizeTriState(value) {
	case templateYes:
		return "hidden"
	case templateRandom:
		return "random"
	default:
		return "visible"
	}
}

func parseTemplateTriState(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case templateNo, "visible", "not frozen", "not cumulative":
		return templateNo, nil
	case templateYes, "hidden", "frozen", "starts frozen", "cumulative":
		return templateYes, nil
	case templateRandom, "random":
		return templateRandom, nil
	}
	return "", errors.New("choose yes, no, or random")
}

func parseTemplateStatus(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "enabled", "enable", "on":
		return "ENABLED", nil
	case "disabled", "disable", "off":
		return "DISABLED", nil
	}
	return "", errors.New("choose enabled or disabled")
}

// templateCardOrder is the order the card editor and card summary use.
var templateCardOrder = []cs.Card{
	cs.CardGreen, cs.CardRed, cs.CardSticky, cs.CardDoubleUp, cs.CardReset,
	cs.CardYellowP1, cs.CardYellowP2, cs.CardYellowP3, cs.CardYellowM1, cs.CardYellowM2,
	cs.CardFreeze, cs.CardArctic, cs.CardStun, cs.CardDice, cs.CardPink, cs.CardGoAgain,
}

var templatePurposeOrder = []struct {
	Purpose cs.Purpose
	Mask    cs.PurposeMask
	Label   string
}{
	{cs.PurposeChastity, cs.PurposeMaskChastity, "Chastity"},
	{cs.PurposeTest, cs.PurposeMaskTest, "Test"},
	{cs.PurposeBondage, cs.PurposeMaskBondage, "Bondage"},
	{cs.PurposeTask, cs.PurposeMaskTask, "Task"},
	{cs.PurposeLoyalty, cs.PurposeMaskLoyalty, "Loyalty"},
	{cs.PurposeEmergency, cs.PurposeMaskEmergency, "Emergency"},
}

func purposeMaskFor(values []string) cs.PurposeMask {
	var mask cs.PurposeMask
	for _, value := range values {
		switch strings.ToUpper(strings.TrimSpace(value)) {
		case string(cs.PurposeChastity):
			mask |= cs.PurposeMaskChastity
		case string(cs.PurposeTest):
			mask |= cs.PurposeMaskTest
		case string(cs.PurposeBondage):
			mask |= cs.PurposeMaskBondage
		case string(cs.PurposeTask):
			mask |= cs.PurposeMaskTask
		case string(cs.PurposeLoyalty):
			mask |= cs.PurposeMaskLoyalty
		case string(cs.PurposeEmergency):
			mask |= cs.PurposeMaskEmergency
		}
	}
	return mask
}

// templateCards returns the draft deck in editor order.
func (d *templateDraft) templateCards() []cs.TemplateCard {
	out := make([]cs.TemplateCard, 0, len(d.cards))
	for _, card := range templateCardOrder {
		value, ok := d.cards[card]
		if !ok || (value.Min <= 0 && value.Max <= 0) {
			continue
		}
		out = append(out, cs.TemplateCard{Name: card, Min: value.Min, Max: value.Max})
	}
	return out
}
