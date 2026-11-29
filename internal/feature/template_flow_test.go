package feature

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
	cs "github.com/zastraeaxyz/chastisafe-go"
)

func templateModalInteraction(customID string, values map[string]string, withMessage bool) *discordgo.InteractionCreate {
	interaction := &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		ID:        testInteractionID,
		AppID:     testAppID,
		Type:      discordgo.InteractionModalSubmit,
		Data:      discordgo.ModalSubmitInteractionData{CustomID: customID, Components: templateTestComponents(values)},
		ChannelID: testChannelID,
		User:      &discordgo.User{ID: testUserID},
		Token:     testInteractionToken,
	}}
	if withMessage {
		interaction.Message = &discordgo.Message{
			ID:        "4000000000000000001",
			ChannelID: testChannelID,
		}
	}
	return interaction
}

func templateComponentInteraction(customID string, values []string) *discordgo.InteractionCreate {
	return &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		ID:    testInteractionID,
		AppID: testAppID,
		Type:  discordgo.InteractionMessageComponent,
		Data: discordgo.MessageComponentInteractionData{
			CustomID:      customID,
			ComponentType: discordgo.SelectMenuComponent,
			Values:        values,
		},
		ChannelID: testChannelID,
		Message: &discordgo.Message{
			ID:        "4000000000000000001",
			ChannelID: testChannelID,
		},
		User:  &discordgo.User{ID: testUserID},
		Token: testInteractionToken,
	}}
}

func runTemplateInteraction(t *testing.T, env *snapshotEnv, handler handlerFunc, interaction *discordgo.InteractionCreate) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := handler(ctx, env.session, interaction); err != nil {
		t.Fatalf("handler: %v", err)
	}
}

func TestTemplateCreateFlow(t *testing.T) {
	env := templateSnapshotEnv(t)
	before := readFixture(t, "chastisafe/locks.json")
	var templates []map[string]any
	if err := json.Unmarshal(before, &templates); err != nil {
		t.Fatalf("decoding templates: %v", err)
	}
	created := map[string]any{
		"id":              "new-template",
		"keyholder":       "<self>",
		"keyholderId":     testUserID,
		"lockname":        "Fresh Lock",
		"locktype":        "CARDLOCK",
		"hidden":          "false",
		"startfrozen":     "false",
		"cumulative":      "true",
		"regularity":      60,
		"cards":           []map[string]any{{"name": "GREEN", "min": 2, "max": 2}, {"name": "RED", "min": 1, "max": 3}},
		"requiredgreens":  2,
		"status":          "ENABLED",
		"allowedpurposes": 3,
		"allowupdates":    true,
		"description":     "Fresh",
		"passcode":        "code",
	}
	templates = append(templates, created)
	after, err := json.Marshal(templates)
	if err != nil {
		t.Fatalf("encoding templates: %v", err)
	}
	env.api.serveSequence(t, http.MethodGet, testChastiSafeBaseURL+"/locks", 200,
		before, after, after, after, after)
	env.api.serveBody(t, http.MethodPost, testChastiSafeBaseURL+"/create", 200, []byte("{}"))
	env.api.serveBody(t, http.MethodGet, testChastiSafeBaseURL+"/getlockforedit/new-template", 200, after[:0])

	// Open the first form. The handler creates the session and responds with a
	// modal, so the panel does not exist yet.
	runTemplateInteraction(t, env, env.feature.handleTemplateCommand, loadInteraction(t, "template_create"))

	// Submit the basics. There is no source message, so the handler creates a
	// new private panel.
	runTemplateInteraction(t, env, env.feature.handleTemplateModal, templateModalInteraction(
		"template:basic:template-session",
		map[string]string{
			"name":        "Fresh Lock",
			"kind":        "card",
			"description": "Fresh",
			"status":      "enabled",
			"passcode":    "code",
		}, false))

	session, ok := env.feature.templateSession("template-session")
	if !ok {
		t.Fatal("session was not created")
	}
	if session.draft.name != "Fresh Lock" || session.draft.kind != templateKindCard {
		t.Fatalf("draft = %+v", session.draft)
	}

	// Open the card editor and set a red range.
	runTemplateInteraction(t, env, env.feature.handleTemplateComponent,
		templateComponentInteraction("template:cards:template-session", nil))
	runTemplateInteraction(t, env, env.feature.handleTemplateModal, templateModalInteraction(
		"template:card:template-session:RED",
		map[string]string{"min": "1", "max": "3"}, true))
	if session.draft.cards[cs.CardRed].Max != 3 {
		t.Fatalf("red = %#v", session.draft.cards[cs.CardRed])
	}
	if session.draft.cards[cs.CardGreen].Max != 0 {
		t.Fatalf("green = %#v", session.draft.cards[cs.CardGreen])
	}

	// Add a green range, choose purposes, and review.
	runTemplateInteraction(t, env, env.feature.handleTemplateModal, templateModalInteraction(
		"template:card:template-session:GREEN",
		map[string]string{"min": "2", "max": "2"}, true))
	runTemplateInteraction(t, env, env.feature.handleTemplateComponent,
		templateComponentInteraction("template:purposes:template-session", []string{"CHASTITY", "TASK"}))
	if session.draft.allowedPurposes != cs.PurposeMaskChastity|cs.PurposeMaskTask {
		t.Fatalf("purposes = %v", session.draft.allowedPurposes)
	}
	runTemplateInteraction(t, env, env.feature.handleTemplateComponent,
		templateComponentInteraction("template:review:template-session", nil))

	// Create it. The fake list adds the new template after the create call.
	runTemplateInteraction(t, env, env.feature.handleTemplateComponent,
		templateComponentInteraction("template:create:template-session", nil))
	if _, ok := env.feature.templateSession("template-session"); ok {
		t.Fatal("session survived a successful create")
	}

	calls := env.api.transcript()
	if !hasDiscordCall(calls, http.MethodPost, "/api/v9/interactions/"+testInteractionID+"/"+testInteractionToken+"/callback") {
		t.Fatal("create did not respond to Discord")
	}
	last := calls[len(calls)-1]
	if last.Method != http.MethodPatch || !strings.HasSuffix(last.Path, "/messages/@original") {
		t.Fatalf("last call = %s %s", last.Method, last.Path)
	}
	if !strings.Contains(string(last.Body), "Fresh Lock") {
		t.Fatalf("final reply does not name the new template:\n%s", last.Body)
	}
}

func hasDiscordCall(calls []discordCall, method, path string) bool {
	for _, call := range calls {
		if call.Method == method && call.Path == path {
			return true
		}
	}
	return false
}

func TestTemplateEditFlow(t *testing.T) {
	env := templateSnapshotEnv(t)
	original := readFixture(t, "chastisafe/template_edit.json")
	var updated map[string]any
	if err := json.Unmarshal(original, &updated); err != nil {
		t.Fatalf("decoding template: %v", err)
	}
	updated["lockname"] = "Renamed Lock"
	updated["description"] = "Updated description"
	updated["passcode"] = "newcode"
	updated["regularity"] = 30
	updated["cumulative"] = "false"
	updated["requiredgreens"] = 5
	updated["cards"] = []map[string]any{
		{"name": "GREEN", "min": 2, "max": 4},
		{"name": "RED", "min": 2, "max": 5},
		{"name": "FREEZE", "min": 0, "max": 1},
		{"name": "DICE", "min": 1, "max": 1},
		{"name": "PINK", "min": 0, "max": 1},
	}
	updatedBody, err := json.Marshal(updated)
	if err != nil {
		t.Fatalf("encoding template: %v", err)
	}
	env.api.serveSequence(t, http.MethodGet, testChastiSafeBaseURL+"/getlockforedit/"+testTemplateID, 200,
		original, updatedBody)
	env.api.serveBody(t, http.MethodPost, testChastiSafeBaseURL+"/updatetemplate", 200, []byte("{}"))
	env.api.serveBody(t, http.MethodPost, testChastiSafeBaseURL+"/updatecardrange", 200, []byte("{}"))

	runTemplateInteraction(t, env, env.feature.handleTemplateCommand, loadInteraction(t, "template_edit"))

	runTemplateInteraction(t, env, env.feature.handleTemplateModal, templateModalInteraction(
		"template:section:template-session:basic",
		map[string]string{
			"name":        "Renamed Lock",
			"description": "Updated description",
			"status":      "enabled",
			"passcode":    "newcode",
		}, true))
	runTemplateInteraction(t, env, env.feature.handleTemplateModal, templateModalInteraction(
		"template:section:template-session:timing",
		map[string]string{
			"regularity": "30m",
			"cumulative": "no",
			"greens":     "5",
		}, true))
	runTemplateInteraction(t, env, env.feature.handleTemplateModal, templateModalInteraction(
		"template:card:template-session:RED",
		map[string]string{"min": "2", "max": "5"}, true))

	runTemplateInteraction(t, env, env.feature.handleTemplateComponent,
		templateComponentInteraction("template:review:template-session", nil))
	runTemplateInteraction(t, env, env.feature.handleTemplateComponent,
		templateComponentInteraction("template:create:template-session", nil))
	if _, ok := env.feature.templateSession("template-session"); ok {
		t.Fatal("session survived a successful save")
	}

	calls := env.api.transcript()
	last := calls[len(calls)-1]
	if last.Method != http.MethodPatch || !strings.HasSuffix(last.Path, "/messages/@original") {
		t.Fatalf("last call = %s %s", last.Method, last.Path)
	}
	body := string(last.Body)
	for _, want := range []string{"Renamed Lock", "red 2-5", "Greens needed: 5"} {
		if !strings.Contains(body, want) {
			t.Errorf("final reply missing %q:\n%s", want, body)
		}
	}
}

func TestTemplateDeleteConfirm(t *testing.T) {
	env := templateSnapshotEnv(t)
	env.api.serveBody(t, http.MethodGet, testChastiSafeBaseURL+"/delete/"+testTemplateID, 200, []byte("{}"))

	runTemplateInteraction(t, env, env.feature.handleTemplateCommand, loadInteraction(t, "template_delete"))
	runTemplateInteraction(t, env, env.feature.handleTemplateModal, templateModalInteraction(
		"template:deleteconfirm:"+testTemplateID,
		map[string]string{"confirm": "YES DELETE"}, true))

	calls := env.api.transcript()
	last := calls[len(calls)-1]
	if last.Method != http.MethodPatch || !strings.HasSuffix(last.Path, "/messages/@original") {
		t.Fatalf("last call = %s %s", last.Method, last.Path)
	}
	if !strings.Contains(string(last.Body), "Deleted") {
		t.Fatalf("delete reply = %s", last.Body)
	}
}

func TestTemplateDeleteWrongConfirmation(t *testing.T) {
	env := templateSnapshotEnv(t)
	runTemplateInteraction(t, env, env.feature.handleTemplateCommand, loadInteraction(t, "template_delete"))
	// No delete route is registered, so a delete call would fail the test.
	runTemplateInteraction(t, env, env.feature.handleTemplateModal, templateModalInteraction(
		"template:deleteconfirm:"+testTemplateID,
		map[string]string{"confirm": "no"}, false))

	calls := env.api.transcript()
	if len(calls) == 0 {
		t.Fatal("no Discord response")
	}
	last := calls[len(calls)-1]
	if last.Method != http.MethodPost || !strings.Contains(string(last.Body), "Delete cancelled") {
		t.Fatalf("last call = %s %s\n%s", last.Method, last.Path, last.Body)
	}
}
