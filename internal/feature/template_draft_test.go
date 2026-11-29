package feature

import (
	"strings"
	"testing"
	"time"

	cs "github.com/zastraeaxyz/chastisafe-go"
)

func sampleTemplateDraft() *templateDraft {
	d := newTemplateDraft(templateKindCard)
	d.name = "Quiet Week"
	d.description = "A quiet week."
	d.passcode = "letmein"
	d.cards[cs.CardGreen] = templateCardRange{Min: 2, Max: 2}
	d.cards[cs.CardRed] = templateCardRange{Min: 1, Max: 3}
	d.requiredGreens = 2
	d.regularity = 6 * time.Hour
	d.checkInPeriod = 24 * time.Hour
	d.checkInTolerance = 2 * time.Hour
	d.firstCheckIn = 12 * time.Hour
	d.checkInMiss = "pillory"
	d.autoResetPeriod = 7 * 24 * time.Hour
	d.autoResetCount = 2
	d.hygienePeriod = 48 * time.Hour
	d.hygieneDuration = time.Hour
	d.trustTime = 3 * time.Hour
	d.fakesMin = 1
	d.fakesMax = 3
	d.taskRollerID = "roller-1"
	d.taskMissPenalty = "corner"
	d.botID = "bot-1"
	d.botName = "Keeper"
	d.pinkScript = "pink()"
	d.allowedPurposes = cs.PurposeMaskChastity | cs.PurposeMaskBondage
	return d
}

func TestTemplateCreatePayloadCard(t *testing.T) {
	d := sampleTemplateDraft()
	payload, err := d.createPayload()
	if err != nil {
		t.Fatalf("createPayload: %v", err)
	}
	if payload["lockname"] != "Quiet Week" {
		t.Fatalf("lockname = %v", payload["lockname"])
	}
	if payload["locktype"] != "CARDLOCK" {
		t.Fatalf("locktype = %v", payload["locktype"])
	}
	if payload["regularity"] != 360 {
		t.Fatalf("regularity = %v, want 360", payload["regularity"])
	}
	if payload["checkinperiod"] != 1440 {
		t.Fatalf("checkinperiod = %v, want 1440", payload["checkinperiod"])
	}
	if payload["autoresetperiod"] != 7*24*60 {
		t.Fatalf("autoresetperiod = %v", payload["autoresetperiod"])
	}
	if payload["trusttime"] != 10800 {
		t.Fatalf("trusttime = %v, want 10800", payload["trusttime"])
	}
	if payload["passcode"] != "letmein" {
		t.Fatalf("passcode = %v", payload["passcode"])
	}
	if payload["allowedpurposes"] != int(cs.PurposeMaskChastity|cs.PurposeMaskBondage) {
		t.Fatalf("allowedpurposes = %v", payload["allowedpurposes"])
	}
	if payload["requiredgreens"] != 2 {
		t.Fatalf("requiredgreens = %v", payload["requiredgreens"])
	}
	cards, ok := payload["cards"].([]map[string]any)
	if !ok || len(cards) != 2 {
		t.Fatalf("cards = %#v", payload["cards"])
	}
	if cards[0]["name"] != "GREEN" || cards[0]["min"] != 2 || cards[0]["max"] != 2 {
		t.Fatalf("first card = %#v", cards[0])
	}
}

func TestTemplateCreatePayloadTimer(t *testing.T) {
	d := newTemplateDraft(templateKindTimer)
	d.name = "Timer"
	if _, err := d.createPayload(); err == nil || !strings.Contains(err.Error(), "maximum timer") {
		t.Fatalf("missing timer error = %v", err)
	}
	d.timerMin = 12 * time.Hour
	d.timerMax = 2 * 24 * time.Hour
	payload, err := d.createPayload()
	if err != nil {
		t.Fatalf("createPayload: %v", err)
	}
	if payload["locktype"] != "TIMEDLOCK" {
		t.Fatalf("locktype = %v", payload["locktype"])
	}
	if payload["timerMin"] != 43200 || payload["timerMax"] != 172800 {
		t.Fatalf("timer = %v to %v", payload["timerMin"], payload["timerMax"])
	}
	if cards, ok := payload["cards"].([]map[string]any); !ok || len(cards) != 0 {
		t.Fatalf("timer cards = %#v", payload["cards"])
	}
}

func TestTemplateCreatePayloadValidation(t *testing.T) {
	d := newTemplateDraft(templateKindCard)
	if _, err := d.createPayload(); err == nil || !strings.Contains(err.Error(), "name") {
		t.Fatalf("empty name error = %v", err)
	}
	d.name = "No cards"
	if _, err := d.createPayload(); err == nil || !strings.Contains(err.Error(), "card range") {
		t.Fatalf("empty deck error = %v", err)
	}
	d.cards[cs.CardRed] = templateCardRange{Min: 3, Max: 1}
	if _, err := d.createPayload(); err == nil || !strings.Contains(err.Error(), "invalid range") {
		t.Fatalf("bad range error = %v", err)
	}
}

func TestTemplatePatchOnlyChangedFields(t *testing.T) {
	original := &cs.Template{
		ID:              "tpl-1",
		LockName:        "Old",
		LockType:        "TIMEDLOCK",
		TimerMax:        3600,
		Description:     "Old description",
		Status:          "ENABLED",
		Hidden:          "no",
		StartFrozen:     "no",
		Cumulative:      "yes",
		Regularity:      60,
		CheckInPeriod:   1440,
		AllowUpdates:    true,
		Passcode:        "old-code",
		AllowedPurposes: cs.PurposeMaskChastity,
	}
	d := draftFromTemplate(original)
	d.name = "New"
	d.passcode = ""

	patch, err := d.templatePatch(original)
	if err != nil {
		t.Fatalf("templatePatch: %v", err)
	}
	if patch["lockname"] != "New" {
		t.Fatalf("lockname = %v", patch["lockname"])
	}
	if _, ok := patch["description"]; ok {
		t.Fatalf("unchanged description was sent: %v", patch["description"])
	}
	if value, ok := patch["passcode"]; !ok || value != nil {
		t.Fatalf("passcode clear = %v, present=%v", value, ok)
	}
	if _, ok := patch["regularity"]; ok {
		t.Fatalf("unchanged regularity was sent")
	}
}

func TestTemplatePatchEmpty(t *testing.T) {
	original := &cs.Template{ID: "tpl-1", LockName: "Same", LockType: "TIMEDLOCK", TimerMax: 3600, Status: "ENABLED"}
	d := draftFromTemplate(original)
	patch, err := d.templatePatch(original)
	if err != nil {
		t.Fatalf("templatePatch: %v", err)
	}
	if patch != nil {
		t.Fatalf("patch = %#v, want nil", patch)
	}
}

func TestTemplateCardChanges(t *testing.T) {
	original := &cs.Template{
		ID:             "tpl-1",
		LockType:       "CARDLOCK",
		RequiredGreens: 1,
		DiceCount:      2,
		DiceFaces:      6,
		PinkScript:     "old",
		Cards: []cs.TemplateCard{
			{Name: cs.CardGreen, Min: 1, Max: 2},
			{Name: cs.CardRed, Min: 1, Max: 2},
			{Name: cs.CardDice, Min: 0, Max: 1},
			{Name: cs.CardPink, Min: 0, Max: 1},
		},
	}
	d := draftFromTemplate(original)
	d.cards[cs.CardRed] = templateCardRange{Min: 2, Max: 4}
	d.requiredGreens = 5
	d.diceCount = 3
	d.pinkScript = "new"

	changes := d.templateCardChanges(original)
	byCard := make(map[cs.Card]cs.CardRange, len(changes))
	for _, change := range changes {
		byCard[change.Card] = change
	}
	if len(changes) != 4 {
		t.Fatalf("changes = %d, want 4: %#v", len(changes), changes)
	}
	if red := byCard[cs.CardRed]; red.Min != 2 || red.Max != 4 {
		t.Fatalf("red = %#v", red)
	}
	if green := byCard[cs.CardGreen]; green.GreensRequired == nil || *green.GreensRequired != 5 {
		t.Fatalf("green = %#v", green)
	}
	dice := byCard[cs.CardDice]
	if dice.DiceCount == nil || *dice.DiceCount != 3 {
		t.Fatalf("dice = %#v", dice)
	}
	pink := byCard[cs.CardPink]
	if pink.PinkScript == nil || *pink.PinkScript != "new" {
		t.Fatalf("pink = %#v", pink)
	}
}

func TestDraftFromTemplateUnits(t *testing.T) {
	template := &cs.Template{
		ID:                  "tpl-1",
		LockName:            "Timer",
		LockType:            "TIMEDLOCK",
		Status:              "DISABLED",
		Hidden:              "yes",
		StartFrozen:         "randomize",
		Cumulative:          "no",
		TimerMin:            60,
		TimerMax:            7200,
		CheckInPeriod:       1440,
		CheckInTolerance:    60,
		HygieneUnlockPeriod: 2880,
		TrustTime:           3600,
		AllowedPurposes:     cs.PurposeMaskTask,
	}
	d := draftFromTemplate(template)
	if d.kind != templateKindTimer {
		t.Fatalf("kind = %q", d.kind)
	}
	if d.timerMin != time.Minute || d.timerMax != 2*time.Hour {
		t.Fatalf("timer = %s to %s", d.timerMin, d.timerMax)
	}
	if d.checkInPeriod != 24*time.Hour || d.checkInTolerance != time.Hour {
		t.Fatalf("check-in = %s / %s", d.checkInPeriod, d.checkInTolerance)
	}
	if d.hygienePeriod != 48*time.Hour || d.trustTime != time.Hour {
		t.Fatalf("hygiene = %s, trust = %s", d.hygienePeriod, d.trustTime)
	}
	if d.hidden != templateYes || d.startFrozen != templateRandom {
		t.Fatalf("hidden = %q, frozen = %q", d.hidden, d.startFrozen)
	}

	boolean := draftFromTemplate(&cs.Template{ID: "tpl-2", LockName: "Bool", Hidden: "true", StartFrozen: "false", Cumulative: "true"})
	if boolean.hidden != templateYes || boolean.startFrozen != templateNo || boolean.cumulative != templateYes {
		t.Fatalf("boolean tri-states = %q / %q / %q", boolean.hidden, boolean.startFrozen, boolean.cumulative)
	}
	if d.status != "DISABLED" {
		t.Fatalf("status = %q", d.status)
	}
}

func TestTemplateInputParsers(t *testing.T) {
	if got, err := parseTemplateDuration("1d 6h"); err != nil || got != 30*time.Hour {
		t.Fatalf("duration = %s, err = %v", got, err)
	}
	if got, err := parseTemplateDuration("off"); err != nil || got != 0 {
		t.Fatalf("off = %s, err = %v", got, err)
	}
	if _, err := parseTemplateDuration("soon"); err == nil {
		t.Fatal("bad duration accepted")
	}
	if _, err := parseTemplateMinutes("90s"); err == nil {
		t.Fatal("sub-minute value accepted")
	}
	if got, err := parseTemplateGreens("all"); err != nil || got != templateAllGreens {
		t.Fatalf("greens all = %d, err = %v", got, err)
	}
	if got, err := parseTemplateGreens("all greens"); err != nil || got != templateAllGreens {
		t.Fatalf("greens all greens = %d, err = %v", got, err)
	}
	if _, err := parseTemplateGreens("1001"); err == nil {
		t.Fatal("1001 accepted as a count")
	}
	if got, err := parseTemplateTriState("hidden"); err != nil || got != templateYes {
		t.Fatalf("hidden = %q, err = %v", got, err)
	}
	if got, err := parseTemplateTriState("visible"); err != nil || got != templateNo {
		t.Fatalf("visible = %q, err = %v", got, err)
	}
	if got, err := parseTemplateTriState("random"); err != nil || got != templateRandom {
		t.Fatalf("random = %q, err = %v", got, err)
	}
	if got, err := parseTemplateBool("no"); err != nil || got {
		t.Fatalf("no = %v, err = %v", got, err)
	}
	if got, err := parseTemplateStatus("disabled"); err != nil || got != "DISABLED" {
		t.Fatalf("status = %q, err = %v", got, err)
	}
}

func TestTemplateSessionExpiry(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	f := New(Options{Now: func() time.Time { return now }})
	session := &templateSession{
		id:        "session",
		ownerID:   "user",
		startedAt: now,
		draft:     newTemplateDraft(templateKindCard),
	}
	f.putTemplateSession(session)
	if _, ok := f.templateSession("session"); !ok {
		t.Fatal("fresh session was not found")
	}
	now = now.Add(templateSessionTTL + time.Second)
	if _, ok := f.templateSession("session"); ok {
		t.Fatal("expired session was returned")
	}
}

func TestOwnedTemplate(t *testing.T) {
	if err := ownedTemplate(nil, "me"); err == nil {
		t.Fatal("nil template accepted")
	}
	if err := ownedTemplate(&cs.Template{KeyholderID: "other"}, "me"); err == nil {
		t.Fatal("another keyholder's template accepted")
	}
	if err := ownedTemplate(&cs.Template{KeyholderID: "me"}, "me"); err != nil {
		t.Fatalf("own template: %v", err)
	}
}

func TestTemplateCandidatesIncludeDisabled(t *testing.T) {
	templates := []cs.Template{
		{ID: "tpl-1", LockName: "Mine", KeyholderID: "me"},
		{ID: "tpl-2", LockName: "Off", KeyholderID: "me", Status: "DISABLED"},
		{ID: "tpl-3", LockName: "Other", KeyholderID: "other"},
	}
	choices := templateCandidates(templates, "me")
	if len(choices) != 2 {
		t.Fatalf("choices = %d, want 2", len(choices))
	}
}
