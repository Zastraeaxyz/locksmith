package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
	cs "github.com/zastraeaxyz/chastisafe-go"
)

func templateTestComponents(values map[string]string) []discordgo.MessageComponent {
	out := make([]discordgo.MessageComponent, 0, len(values))
	for id, value := range values {
		out = append(out, &discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			&discordgo.TextInput{CustomID: id, Value: value},
		}})
	}
	return out
}

func TestTemplateDraftCopyIsDeep(t *testing.T) {
	d := newTemplateDraft(templateKindCard)
	d.cards[cs.CardRed] = templateCardRange{Min: 1, Max: 2}
	copy := copyDraft(d)
	copy.cards[cs.CardRed] = templateCardRange{Min: 3, Max: 4}
	if d.cards[cs.CardRed].Min != 1 {
		t.Fatalf("original changed: %#v", d.cards[cs.CardRed])
	}
}

func TestApplyTemplateBasics(t *testing.T) {
	d := newTemplateDraft(templateKindCard)
	if err := applyTemplateBasics(d, templateTestComponents(map[string]string{
		"name":        "  Quiet Week  ",
		"kind":        "timer",
		"description": "A quiet week.",
		"status":      "disabled",
		"passcode":    " ask-me ",
	}), false); err != nil {
		t.Fatalf("applyTemplateBasics: %v", err)
	}
	if d.name != "Quiet Week" || d.kind != templateKindTimer || d.status != "DISABLED" || d.passcode != "ask-me" {
		t.Fatalf("draft = %+v", d)
	}
	if d.requiredGreens != 0 || d.cumulative != templateNo {
		t.Fatalf("timer defaults = %+v", d)
	}

	d.name = ""
	if err := applyTemplateBasics(d, templateTestComponents(map[string]string{
		"name":   "",
		"kind":   "card",
		"status": "enabled",
	}), false); err == nil {
		t.Fatal("empty name accepted")
	}
	if err := applyTemplateBasics(d, templateTestComponents(map[string]string{
		"name":   "Name",
		"kind":   "cylinder",
		"status": "enabled",
	}), false); err == nil {
		t.Fatal("unknown type accepted")
	}
}

func TestApplyTemplateLoading(t *testing.T) {
	d := newTemplateDraft(templateKindCard)
	err := applyTemplateLoading(d, templateTestComponents(map[string]string{
		"hidden":      "hidden",
		"startfrozen": "random",
		"contact":     "yes",
		"block":       "yes",
		"updates":     "no",
	}))
	if err != nil {
		t.Fatalf("applyTemplateLoading: %v", err)
	}
	if d.hidden != templateYes || d.startFrozen != templateRandom {
		t.Fatalf("visibility = %q / %q", d.hidden, d.startFrozen)
	}
	if !d.contactKeyholder || !d.blockLocked || d.allowUpdates {
		t.Fatalf("booleans = %+v", d)
	}
	if err := applyTemplateLoading(d, templateTestComponents(map[string]string{
		"hidden":      "maybe",
		"startfrozen": "no",
		"contact":     "no",
		"block":       "no",
		"updates":     "yes",
	})); err == nil {
		t.Fatal("invalid visibility accepted")
	}
}

func TestApplyTemplateTiming(t *testing.T) {
	card := newTemplateDraft(templateKindCard)
	if err := applyTemplateTiming(card, templateTestComponents(map[string]string{
		"regularity": "1d 6h",
		"cumulative": "no",
		"greens":     "all",
	})); err != nil {
		t.Fatalf("card timing: %v", err)
	}
	if card.regularity.Hours() != 30 || card.requiredGreens != templateAllGreens || card.cumulative != templateNo {
		t.Fatalf("card timing = %+v", card)
	}

	timer := newTemplateDraft(templateKindTimer)
	if err := applyTemplateTiming(timer, templateTestComponents(map[string]string{
		"timermin": "12h",
		"timermax": "2d",
	})); err != nil {
		t.Fatalf("timer timing: %v", err)
	}
	if timer.timerMin.Hours() != 12 || timer.timerMax.Hours() != 48 {
		t.Fatalf("timer = %s to %s", timer.timerMin, timer.timerMax)
	}
	if err := applyTemplateTiming(timer, templateTestComponents(map[string]string{
		"timermin": "3d",
		"timermax": "1d",
	})); err == nil {
		t.Fatal("minimum above maximum accepted")
	}
}

func TestApplyTemplateCard(t *testing.T) {
	d := newTemplateDraft(templateKindCard)
	if err := applyTemplateCard(d, cs.CardRed, templateTestComponents(map[string]string{
		"min": "1",
		"max": "3",
	})); err != nil {
		t.Fatalf("applyTemplateCard: %v", err)
	}
	if d.cards[cs.CardRed] != (templateCardRange{Min: 1, Max: 3}) {
		t.Fatalf("red = %#v", d.cards[cs.CardRed])
	}
	if err := applyTemplateCard(d, cs.CardRed, templateTestComponents(map[string]string{
		"min": "0",
		"max": "0",
	})); err != nil {
		t.Fatalf("remove card: %v", err)
	}
	if _, ok := d.cards[cs.CardRed]; ok {
		t.Fatal("removed card is still present")
	}
	if err := applyTemplateCard(d, cs.CardRed, templateTestComponents(map[string]string{
		"min": "4",
		"max": "2",
	})); err == nil {
		t.Fatal("minimum above maximum accepted")
	}
}

func TestApplyTemplateSections(t *testing.T) {
	d := newTemplateDraft(templateKindCard)
	err := applyTemplateCheckins(d, templateTestComponents(map[string]string{
		"period":    "1d",
		"tolerance": "2h",
		"first":     "12h",
		"penalty":   " pillory ",
	}))
	if err != nil {
		t.Fatalf("check-ins: %v", err)
	}
	if d.checkInPeriod.Hours() != 24 || d.checkInTolerance.Hours() != 2 || d.checkInMiss != "pillory" {
		t.Fatalf("check-ins = %+v", d)
	}
	if err := applyTemplateResets(d, templateTestComponents(map[string]string{
		"period": "7d",
		"count":  "2",
	})); err != nil {
		t.Fatalf("resets: %v", err)
	}
	if d.autoResetPeriod.Hours() != 168 || d.autoResetCount != 2 {
		t.Fatalf("resets = %+v", d)
	}
	if err := applyTemplateHygiene(d, templateTestComponents(map[string]string{
		"period":   "2d",
		"duration": "1h",
		"first":    "1d",
		"penalty":  "relock",
	})); err != nil {
		t.Fatalf("hygiene: %v", err)
	}
	if d.hygienePeriod.Hours() != 48 || d.hygieneDuration.Hours() != 1 || d.hygieneRelock != "relock" {
		t.Fatalf("hygiene = %+v", d)
	}
	if err := applyTemplateExtras(d, templateTestComponents(map[string]string{
		"trust":       "3h",
		"fakesmin":    "1",
		"fakesmax":    "2",
		"taskroller":  " roller-1 ",
		"taskpenalty": "corner",
	})); err != nil {
		t.Fatalf("extras: %v", err)
	}
	if d.trustTime.Hours() != 3 || d.fakesMin != 1 || d.fakesMax != 2 || d.taskRollerID != "roller-1" || d.taskMissPenalty != "corner" {
		t.Fatalf("extras = %+v", d)
	}
	if err := applyTemplateExtras(d, templateTestComponents(map[string]string{
		"trust":    "3h",
		"fakesmin": "5",
		"fakesmax": "2",
	})); err == nil {
		t.Fatal("fake lock minimum above maximum accepted")
	}
}

func TestTemplatePanelShowsState(t *testing.T) {
	d := sampleTemplateDraft()
	embed := templatePanelEmbed(d, false, "")
	if embed.Title != "New lock template" {
		t.Fatalf("title = %q", embed.Title)
	}
	var text strings.Builder
	for _, field := range embed.Fields {
		text.WriteString(field.Value)
		text.WriteString("\n")
	}
	body := text.String()
	for _, want := range []string{"Quiet Week", "Card lock", "Cards: green 2, red 1-3", "Every 1d", "CHASTITY, BONDAGE", "Passcode: set"} {
		if !strings.Contains(body, want) {
			t.Errorf("panel missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "letmein") {
		t.Errorf("panel leaked the passcode:\n%s", body)
	}

	edit := templatePanelEmbed(d, true, "**Name is required.**")
	if edit.Title != "Edit: Quiet Week" {
		t.Fatalf("edit title = %q", edit.Title)
	}
	if !strings.Contains(edit.Description, "Name is required") {
		t.Fatalf("edit description = %q", edit.Description)
	}
}

func TestTemplatePanelComponents(t *testing.T) {
	session := &templateSession{id: "session", draft: sampleTemplateDraft()}
	rows := templatePanelComponents(session)
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	for _, row := range rows {
		action, ok := row.(discordgo.ActionsRow)
		if !ok {
			t.Fatalf("row type = %T", row)
		}
		if len(action.Components) > 5 {
			t.Fatalf("row has %d components", len(action.Components))
		}
	}
	last, ok := rows[2].(discordgo.ActionsRow)
	if !ok {
		t.Fatalf("last row type = %T", rows[2])
	}
	menu, ok := last.Components[0].(*discordgo.SelectMenu)
	if !ok {
		t.Fatalf("purpose component type = %T", last.Components[0])
	}
	if menu.CustomID != "template:purposes:session" || menu.MaxValues != len(templatePurposeOrder) {
		t.Fatalf("purpose menu = %+v", menu)
	}
	first, ok := rows[0].(discordgo.ActionsRow)
	if !ok {
		t.Fatalf("first row type = %T", rows[0])
	}
	foundCards := false
	for _, component := range first.Components {
		button, ok := component.(discordgo.Button)
		if ok && button.CustomID == "template:cards:session" {
			foundCards = true
		}
	}
	if !foundCards {
		t.Fatal("the card range editor is not reachable from the panel")
	}
	second, ok := rows[1].(discordgo.ActionsRow)
	if !ok {
		t.Fatalf("second row type = %T", rows[1])
	}
	foundRules := false
	for _, component := range second.Components {
		button, ok := component.(discordgo.Button)
		if ok && button.CustomID == "template:section:session:timing" {
			foundRules = true
		}
	}
	if !foundRules {
		t.Fatal("card rules are not reachable from the panel")
	}
}

func TestTemplateModalLimits(t *testing.T) {
	session := &templateSession{id: "session", draft: newTemplateDraft(templateKindCard)}
	sections := []string{
		templateSectionBasic, templateSectionLoading, templateSectionTiming,
		templateSectionCheckins, templateSectionResets, templateSectionHygiene,
		templateSectionExtras,
	}
	for _, section := range sections {
		data := templateSectionModalData(session, section)
		if data == nil {
			t.Fatalf("section %q has no modal", section)
		}
		if len(data.Components) == 0 || len(data.Components) > 5 {
			t.Fatalf("section %q has %d components", section, len(data.Components))
		}
		if len([]rune(data.Title)) > 45 {
			t.Fatalf("section %q title too long: %q", section, data.Title)
		}
	}
	timer := templateSession{id: "session", draft: newTemplateDraft(templateKindTimer)}
	if data := templateSectionModalData(&timer, templateSectionTiming); data == nil || len(data.Components) != 2 {
		t.Fatalf("timer modal = %#v", data)
	}
	card := templateCardModalData(session, cs.CardPink)
	if len(card.Components) != 3 {
		t.Fatalf("pink modal = %d rows", len(card.Components))
	}
}

func TestTemplateViewEmbeds(t *testing.T) {
	template := &cs.Template{
		ID:                    "tpl-1",
		LockName:              "Quiet Week",
		Keyholder:             "Keeper",
		KeyholderID:           "kh",
		LockType:              "CARDLOCK",
		Status:                "ENABLED",
		Cards:                 []cs.TemplateCard{{Name: cs.CardGreen, Min: 2, Max: 2}},
		RequiredGreens:        2,
		Regularity:            360,
		CheckInPeriod:         1440,
		AllowedPurposes:       cs.PurposeMaskChastity,
		Passcode:              "letmein",
		ContactKeyholder:      true,
		Hidden:                "yes",
		StartFrozen:           "randomize",
		AutoResetPeriod:       10080,
		AutoResetCount:        2,
		HygieneUnlockPeriod:   2880,
		HygieneUnlockDuration: 60,
		TrustTime:             3600,
		FakesMin:              1,
		FakesMax:              2,
		TaskRollerID:          "roller",
		BotName:               "Keeper bot",
		Background:            "back.jpg",
		Lockees:               3,
	}
	embeds := templateViewEmbeds(template)
	if len(embeds) != 2 {
		t.Fatalf("embeds = %d, want 2", len(embeds))
	}
	lockee := embeds[0]
	if !strings.Contains(lockee.Title, "lockee view") {
		t.Fatalf("first title = %q", lockee.Title)
	}
	for _, want := range []string{"Cards: green 2", "Greens needed: 2", "Passcode: required", "Contact your keyholder"} {
		if !strings.Contains(lockee.Description, want) {
			t.Errorf("lockee view missing %q:\n%s", want, lockee.Description)
		}
	}
	if strings.Contains(lockee.Description, "letmein") {
		t.Errorf("lockee view leaked the passcode")
	}
	if lockee.Footer == nil || !strings.Contains(lockee.Footer.Text, "3 loaded") {
		t.Fatalf("footer = %+v", lockee.Footer)
	}

	var keyholder strings.Builder
	for _, field := range embeds[1].Fields {
		keyholder.WriteString(field.Value)
		keyholder.WriteString("\n")
	}
	body := keyholder.String()
	for _, want := range []string{"`letmein`", "hidden", "random", "Auto reset", "Hygiene", "Trust time", "Task roller", "Keeper bot"} {
		if !strings.Contains(body, want) {
			t.Errorf("keyholder view missing %q:\n%s", want, body)
		}
	}
}

func TestTemplateViewComponents(t *testing.T) {
	template := &cs.Template{ID: "tpl-1"}
	components := templateViewComponents(template, "https://chastisafe.com/api-v1")
	if len(components) != 1 {
		t.Fatalf("components = %d", len(components))
	}
	row, ok := components[0].(discordgo.ActionsRow)
	if !ok {
		t.Fatalf("row type = %T", components[0])
	}
	if len(row.Components) != 4 {
		t.Fatalf("buttons = %d, want 4", len(row.Components))
	}
	first, ok := row.Components[0].(discordgo.Button)
	if !ok || first.CustomID != "template:share:tpl-1" {
		t.Fatalf("share button = %#v", row.Components[0])
	}
	last, ok := row.Components[3].(discordgo.Button)
	if !ok || last.Style != discordgo.LinkButton {
		t.Fatalf("link button = %#v", row.Components[3])
	}
}

func TestTemplateDeleteEmbed(t *testing.T) {
	embed := templateDeleteEmbed(&cs.Template{ID: "tpl-1", LockName: "Quiet Week"})
	for _, want := range []string{"Quiet Week", "reset may stop working", "YES DELETE"} {
		if !strings.Contains(embed.Description, want) {
			t.Errorf("delete embed missing %q:\n%s", want, embed.Description)
		}
	}
}

func TestTemplateCardPanelFitsDiscordLimits(t *testing.T) {
	session := &templateSession{id: "session", draft: sampleTemplateDraft()}
	rows := templateCardPanelComponents(session)
	if len(rows) > 5 {
		t.Fatalf("rows = %d, want at most 5", len(rows))
	}
	count := 0
	for _, row := range rows {
		action, ok := row.(discordgo.ActionsRow)
		if !ok {
			t.Fatalf("row type = %T", row)
		}
		count += len(action.Components)
	}
	if count != len(templateCardOrder)+1 {
		t.Fatalf("buttons = %d, want %d", count, len(templateCardOrder)+1)
	}
}

func TestTemplatePrivateSurface(t *testing.T) {
	cases := []struct {
		name string
		i    *discordgo.InteractionCreate
		want bool
	}{
		{name: "nil", i: nil, want: true},
		{name: "guild", i: &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{GuildID: "guild"}}, want: true},
		{name: "bot DM", i: &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{Context: discordgo.InteractionContextBotDM}}, want: true},
		{name: "group DM", i: &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{Context: discordgo.InteractionContextPrivateChannel}}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := templatePrivateSurface(nil, tc.i); got != tc.want {
				t.Fatalf("templatePrivateSurface = %v, want %v", got, tc.want)
			}
		})
	}
}

func templateLabelComponent(customID, value string, selectMenu bool) discordgo.MessageComponent {
	if selectMenu {
		return &discordgo.Label{
			Label: customID,
			Component: &discordgo.SelectMenu{
				CustomID: customID,
				Values:   []string{value},
			},
		}
	}
	return &discordgo.Label{
		Label:     customID,
		Component: &discordgo.TextInput{CustomID: customID, Value: value},
	}
}

func TestModalLabelValues(t *testing.T) {
	components := []discordgo.MessageComponent{
		templateLabelComponent("kind", "timer", true),
		templateLabelComponent("name", "Fresh Lock", false),
	}
	if got := modalChoiceValue(components, "kind"); got != "timer" {
		t.Fatalf("select value = %q", got)
	}
	if got := modalValue(components, "name"); got != "Fresh Lock" {
		t.Fatalf("text value = %q", got)
	}
}

func TestTemplateBasicsModalUsesSelects(t *testing.T) {
	session := &templateSession{id: "session", draft: newTemplateDraft(templateKindCard)}
	data := templateBasicsModalData(session)
	if len(data.Components) != 5 {
		t.Fatalf("components = %d, want 5", len(data.Components))
	}
	selects := 0
	texts := 0
	for _, component := range data.Components {
		label, ok := component.(*discordgo.Label)
		if !ok {
			t.Fatalf("component type = %T, want Label", component)
		}
		switch label.Component.(type) {
		case *discordgo.SelectMenu:
			selects++
		case *discordgo.TextInput:
			texts++
		}
	}
	if selects != 2 || texts != 3 {
		t.Fatalf("selects = %d, texts = %d, want 2 and 3", selects, texts)
	}
}

func TestTemplateLoadingModalUsesSelects(t *testing.T) {
	session := &templateSession{id: "session", draft: newTemplateDraft(templateKindCard)}
	data := templateSectionModalData(session, templateSectionLoading)
	if len(data.Components) != 5 {
		t.Fatalf("components = %d, want 5", len(data.Components))
	}
	for _, component := range data.Components {
		label, ok := component.(*discordgo.Label)
		if !ok {
			t.Fatalf("component type = %T, want Label", component)
		}
		menu, ok := label.Component.(*discordgo.SelectMenu)
		if !ok {
			t.Fatalf("%s is %T, want SelectMenu", label.Label, label.Component)
		}
		if menu.Required == nil || !*menu.Required {
			t.Fatalf("%s is not required", label.Label)
		}
	}
}

func TestTemplateCardRulesModalUsesSelect(t *testing.T) {
	session := &templateSession{id: "session", draft: newTemplateDraft(templateKindCard)}
	data := templateSectionModalData(session, templateSectionTiming)
	found := false
	for _, component := range data.Components {
		label, ok := component.(*discordgo.Label)
		if !ok {
			continue
		}
		menu, ok := label.Component.(*discordgo.SelectMenu)
		if ok && menu.CustomID == "cumulative" {
			found = true
		}
	}
	if !found {
		t.Fatal("card rules has no cumulative select")
	}
}

func TestModalSubmitLabelUnmarshal(t *testing.T) {
	raw := `{
		"custom_id": "template:basic:session",
		"components": [
			{"type": 18, "label": "Lock type", "component": {"type": 3, "custom_id": "kind", "values": ["timer"]}},
			{"type": 18, "label": "Lock name", "component": {"type": 4, "custom_id": "name", "value": "Fresh Lock"}}
		]
	}`
	var data discordgo.ModalSubmitInteractionData
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got := modalChoiceValue(data.Components, "kind"); got != "timer" {
		t.Fatalf("select value = %q, want timer", got)
	}
	if got := modalValue(data.Components, "name"); got != "Fresh Lock" {
		t.Fatalf("text value = %q, want Fresh Lock", got)
	}
}
