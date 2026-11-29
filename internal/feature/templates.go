package feature

// The template module is the keyholder side of Locksmith. A keyholder creates,
// edits, views, and deletes the templates on their own ChastiSafe account.
// Creating a template is an account write, so unlike a draw it needs the
// keyholder's own developer code. Every handler verifies that the template
// belongs to the caller before it shows private fields or writes.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	cs "github.com/zastraeaxyz/chastisafe-go"

	"locksmith/internal/bot"
)

const (
	templateNamespace    = "template"
	templateSessionTTL   = 30 * time.Minute
	templateCreatePoll   = 3
	templatePollInterval = 250 * time.Millisecond
)

func templateCommand() *discordgo.ApplicationCommand {
	return &discordgo.ApplicationCommand{
		Name:        "template",
		Description: "Create and manage your ChastiSafe lock templates",
		Options: []*discordgo.ApplicationCommandOption{
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "create",
				Description: "Create a lock template for your lockees",
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "edit",
				Description: "Edit one of your lock templates",
				Options: []*discordgo.ApplicationCommandOption{
					{
						Type:         discordgo.ApplicationCommandOptionString,
						Name:         "ref",
						Description:  "Pick one of your lock templates",
						Required:     true,
						Autocomplete: true,
					},
				},
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "view",
				Description: "Show a template with its keyholder-only settings",
				Options: []*discordgo.ApplicationCommandOption{
					{
						Type:         discordgo.ApplicationCommandOptionString,
						Name:         "ref",
						Description:  "Pick one of your lock templates",
						Required:     true,
						Autocomplete: true,
					},
				},
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "delete",
				Description: "Delete one of your lock templates",
				Options: []*discordgo.ApplicationCommandOption{
					{
						Type:         discordgo.ApplicationCommandOptionString,
						Name:         "ref",
						Description:  "Pick one of your lock templates",
						Required:     true,
						Autocomplete: true,
					},
				},
			},
		},
	}
}

// handleTemplateCommand routes /template subcommands.
func (f *Feature) handleTemplateCommand(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	if !templatePrivateSurface(s, i) {
		return bot.ReplyEphemeral(s, i, templatePrivacyNotice)
	}
	data := i.ApplicationCommandData()
	if len(data.Options) == 0 {
		return bot.ReplyEphemeral(s, i, "Choose a `/template` subcommand.")
	}
	sub := data.Options[0]
	switch sub.Name {
	case "create":
		return f.handleTemplateCreate(ctx, s, i)
	case "edit":
		ref, _ := stringOption(sub.Options, "ref")
		return f.handleTemplateEdit(ctx, s, i, ref)
	case "view":
		ref, _ := stringOption(sub.Options, "ref")
		return f.handleTemplateView(ctx, s, i, ref)
	case "delete":
		ref, _ := stringOption(sub.Options, "ref")
		return f.handleTemplateDelete(ctx, s, i, ref)
	}
	return bot.ReplyEphemeral(s, i, "Unknown `/template` subcommand.")
}

// handleTemplateCreate opens the first form directly. A login check is local,
// so it fits inside Discord's three second window.
func (f *Feature) handleTemplateCreate(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	userID := bot.UserID(i)
	if userID == "" {
		return bot.ReplyEphemeral(s, i, "I cannot tell who you are.")
	}
	if _, _, err := f.clientFor(ctx, userID); err != nil {
		f.track("template create failed: not logged in")
		return bot.ReplyEphemeral(s, i, f.templateLoginMessage(ctx, userID, err))
	}

	session := &templateSession{
		id:        f.newID(),
		ownerID:   userID,
		startedAt: f.now(),
		draft:     newTemplateDraft(templateKindCard),
	}
	f.putTemplateSession(session)

	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: templateBasicsModalData(session),
	})
}

func (f *Feature) handleTemplateEdit(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, ref string) error {
	userID := bot.UserID(i)
	if err := bot.DeferEphemeral(s, i); err != nil {
		return err
	}
	client, cred, err := f.clientFor(ctx, userID)
	if err != nil {
		f.track("template edit failed: not logged in")
		return sendEphemeral(s, i, f.templateLoginMessage(ctx, userID, err))
	}
	templates, err := client.Templates(ctx)
	if err != nil {
		return sendEphemeral(s, i, f.apiFailure(ctx, userID, err))
	}
	resolved, err := resolveOwnedTemplate(ref, templates, cred.ChastiSafeID)
	if err != nil {
		return sendEphemeral(s, i, err.Error())
	}
	full, err := client.TemplateForEdit(ctx, resolved.ID)
	if err != nil {
		return sendEphemeral(s, i, f.templateFailure(ctx, userID, err))
	}
	if full == nil {
		return sendEphemeral(s, i, "That template no longer exists.")
	}
	if err := ownedTemplate(full, cred.ChastiSafeID); err != nil {
		return sendEphemeral(s, i, err.Error())
	}
	session := &templateSession{
		id:        f.newID(),
		ownerID:   userID,
		startedAt: f.now(),
		editing:   true,
		original:  full,
		draft:     draftFromTemplate(full),
	}
	f.putTemplateSession(session)
	return bot.EditMessageAllowed(s, i, "", []*discordgo.MessageEmbed{
		templatePanelEmbed(session.draft, true, ""),
	}, templatePanelComponents(session), noMentions())
}

func (f *Feature) handleTemplateView(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, ref string) error {
	userID := bot.UserID(i)
	if err := bot.DeferEphemeral(s, i); err != nil {
		return err
	}
	client, cred, err := f.clientFor(ctx, userID)
	if err != nil {
		f.track("template view failed: not logged in")
		return sendEphemeral(s, i, f.templateLoginMessage(ctx, userID, err))
	}
	templates, err := client.Templates(ctx)
	if err != nil {
		return sendEphemeral(s, i, f.apiFailure(ctx, userID, err))
	}
	resolved, err := resolveOwnedTemplate(ref, templates, cred.ChastiSafeID)
	if err != nil {
		return sendEphemeral(s, i, err.Error())
	}
	full, err := client.TemplateForEdit(ctx, resolved.ID)
	if err != nil {
		return sendEphemeral(s, i, f.templateFailure(ctx, userID, err))
	}
	if full == nil {
		return sendEphemeral(s, i, "That template no longer exists.")
	}
	if err := ownedTemplate(full, cred.ChastiSafeID); err != nil {
		return sendEphemeral(s, i, err.Error())
	}
	return bot.EditMessageAllowed(s, i, "", templateViewEmbeds(full), templateViewComponents(full, f.baseURL), noMentions())
}

func (f *Feature) handleTemplateDelete(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, ref string) error {
	userID := bot.UserID(i)
	if err := bot.DeferEphemeral(s, i); err != nil {
		return err
	}
	client, cred, err := f.clientFor(ctx, userID)
	if err != nil {
		f.track("template delete failed: not logged in")
		return sendEphemeral(s, i, f.templateLoginMessage(ctx, userID, err))
	}
	templates, err := client.Templates(ctx)
	if err != nil {
		return sendEphemeral(s, i, f.apiFailure(ctx, userID, err))
	}
	template, err := resolveOwnedTemplate(ref, templates, cred.ChastiSafeID)
	if err != nil {
		return sendEphemeral(s, i, err.Error())
	}
	return bot.EditMessage(s, i, "", []*discordgo.MessageEmbed{
		templateDeleteEmbed(template),
	}, []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			templateButton("template:"+templateActionDeleteButton+":"+template.ID.String(), "Delete template", discordgo.DangerButton),
			templateButton("template:canceldelete", "Cancel", discordgo.SecondaryButton),
		}},
	})
}

func templateDeleteEmbed(t *cs.Template) *discordgo.MessageEmbed {
	description := fmt.Sprintf(
		"Delete **%s**? This removes the template from ChastiSafe.\n\n"+
			"You might not be able to update the locks of lockees using it, and some lock actions such as reset may stop working.\n\n"+
			"Press **Delete template**, then type `%s` to confirm.",
		templateName(t), templateDeleteConfirmation,
	)
	return &discordgo.MessageEmbed{
		Title:       "Delete template",
		Description: description,
		Color:       embedColor,
		Footer:      &discordgo.MessageEmbedFooter{Text: "Template " + t.ID.String()},
	}
}

// handleTemplateComponent routes the panel buttons and the view buttons.
func (f *Feature) handleTemplateComponent(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	if !templatePrivateSurface(s, i) {
		return bot.ReplyEphemeral(s, i, templatePrivacyNotice)
	}
	parts := strings.Split(i.MessageComponentData().CustomID, ":")
	if len(parts) < 2 || parts[0] != templateNamespace {
		return bot.ReplyEphemeral(s, i, "This button is out of date.")
	}
	action := parts[1]
	userID := bot.UserID(i)
	if userID == "" {
		return bot.ReplyEphemeral(s, i, "I cannot tell who you are.")
	}

	switch action {
	case templateActionSection, templateActionCard, templateActionCards, templateActionPurposes,
		templateActionReview, templateActionCreate, templateActionBack, templateActionCancel:
		if len(parts) < 3 {
			return bot.ReplyEphemeral(s, i, "This form is out of date.")
		}
		session, ok := f.templateSession(parts[2])
		if !ok {
			return bot.ReplyEphemeral(s, i, "This template form expired. Run `/template create` or `/template edit` again.")
		}
		if session.ownerID != userID {
			return bot.ReplyEphemeral(s, i, "This template form belongs to someone else.")
		}
		switch action {
		case templateActionSection:
			if len(parts) < 4 {
				return bot.ReplyEphemeral(s, i, "This section is out of date.")
			}
			data := templateSectionModalData(session, parts[3])
			if data == nil {
				return bot.ReplyEphemeral(s, i, "This section is out of date.")
			}
			return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseModal,
				Data: data,
			})
		case templateActionCard:
			if len(parts) < 4 {
				return bot.ReplyEphemeral(s, i, "This card is out of date.")
			}
			card := cs.Card(parts[3])
			if !card.Valid() {
				return bot.ReplyEphemeral(s, i, "This card is out of date.")
			}
			return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseModal,
				Data: templateCardModalData(session, card),
			})
		case templateActionCards:
			if err := bot.DeferUpdate(s, i); err != nil {
				return err
			}
			return bot.EditMessage(s, i, "", []*discordgo.MessageEmbed{
				templateCardPanelEmbed(session.draft, ""),
			}, templateCardPanelComponents(session))
		case templateActionPurposes:
			values := i.MessageComponentData().Values
			next := copyDraft(session.draft)
			next.allowedPurposes = purposeMaskFor(values)
			session.draft = next
			if err := bot.DeferUpdate(s, i); err != nil {
				return err
			}
			return bot.EditMessageAllowed(s, i, "", []*discordgo.MessageEmbed{
				templatePanelEmbed(session.draft, session.editing, ""),
			}, templatePanelComponents(session), noMentions())
		case templateActionReview:
			if err := bot.DeferUpdate(s, i); err != nil {
				return err
			}
			return bot.EditMessage(s, i, "", []*discordgo.MessageEmbed{
				templateReviewEmbed(session),
			}, templateReviewComponents(session))
		case templateActionBack:
			if err := bot.DeferUpdate(s, i); err != nil {
				return err
			}
			return bot.EditMessageAllowed(s, i, "", []*discordgo.MessageEmbed{
				templatePanelEmbed(session.draft, session.editing, ""),
			}, templatePanelComponents(session), noMentions())
		case templateActionCancel:
			f.deleteTemplateSession(session.id)
			if err := bot.DeferUpdate(s, i); err != nil {
				return err
			}
			return bot.EditMessage(s, i, "Template form cancelled. Nothing was sent to ChastiSafe.", nil, []discordgo.MessageComponent{})
		case templateActionCreate:
			return f.templateSubmit(ctx, s, i, session)
		}
	case templateActionShare:
		if len(parts) < 3 {
			return bot.ReplyEphemeral(s, i, "This template is out of date.")
		}
		return f.templateShareComponent(ctx, s, i, cs.ID(parts[2]), userID)
	case templateActionEdit:
		if len(parts) < 3 {
			return bot.ReplyEphemeral(s, i, "This template is out of date.")
		}
		return f.templateEditComponent(ctx, s, i, cs.ID(parts[2]), userID)
	case templateActionDeleteButton:
		if len(parts) < 3 {
			return bot.ReplyEphemeral(s, i, "This template is out of date.")
		}
		return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseModal,
			Data: templateDeleteModalData(cs.ID(parts[2])),
		})
	case "canceldelete":
		if err := bot.DeferUpdate(s, i); err != nil {
			return err
		}
		return bot.EditMessage(s, i, "Delete cancelled.", nil, []discordgo.MessageComponent{})
	}
	return bot.ReplyEphemeral(s, i, "This button is out of date.")
}

// templateSubmit creates or saves the draft from the review panel.
func (f *Feature) templateSubmit(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, session *templateSession) error {
	userID := bot.UserID(i)
	if err := bot.DeferUpdate(s, i); err != nil {
		return err
	}
	client, cred, err := f.clientFor(ctx, userID)
	if err != nil {
		return f.templatePanelError(s, i, session, f.templateLoginMessage(ctx, userID, err))
	}

	if session.editing {
		if session.original == nil {
			return f.templatePanelError(s, i, session, "This edit session is out of date. Run `/template edit` again.")
		}
		patch, err := session.draft.templatePatch(session.original)
		if err != nil {
			f.track("template edit failed: validation")
			return f.templatePanelError(s, i, session, err.Error())
		}
		if patch != nil {
			if err := client.UpdateTemplate(ctx, patch); err != nil {
				f.track("template edit failed: api")
				f.log.Info("updating a template failed", "user_id", userID, "template_id", session.original.ID.String(), "err", err)
				return f.templatePanelError(s, i, session, f.templateFailure(ctx, userID, err))
			}
		}
		for _, change := range session.draft.templateCardChanges(session.original) {
			if err := client.UpdateCardRange(ctx, session.original.ID, change); err != nil {
				f.track("template edit failed: card")
				f.clearTemplateCaches(userID)
				f.log.Info("updating a card range failed", "user_id", userID, "template_id", session.original.ID.String(), "card", string(change.Card), "err", err)
				return f.templatePanelError(s, i, session, "Saved the main settings, but a card range failed: "+f.templateFailure(ctx, userID, err))
			}
		}
		f.clearTemplateCaches(userID)
		f.track("template edit success")
		f.deleteTemplateSession(session.id)
		f.log.Info("template updated", "user_id", userID, "template_id", session.original.ID.String())

		template := session.original
		if full, err := client.TemplateForEdit(ctx, session.original.ID); err == nil && full != nil {
			template = full
		}
		if err := ownedTemplate(template, cred.ChastiSafeID); err != nil {
			return sendEphemeral(s, i, err.Error())
		}
		return bot.EditMessageAllowed(s, i, "", templateViewEmbeds(template), templateViewComponents(template, f.baseURL), noMentions())
	}

	payload, err := session.draft.createPayload()
	if err != nil {
		f.track("template create failed: validation")
		return f.templatePanelError(s, i, session, err.Error())
	}
	created, err := f.createTemplate(ctx, client, session.draft.name, payload)
	if err != nil && !errors.Is(err, errTemplateNotListed) {
		f.track("template create failed: api")
		f.log.Info("creating a template failed", "user_id", userID, "err", err)
		return f.templatePanelError(s, i, session, f.templateFailure(ctx, userID, err))
	}

	f.clearTemplateCaches(userID)
	f.track("template create success")
	f.deleteTemplateSession(session.id)
	if created != nil {
		f.log.Info("template created", "user_id", userID, "template_id", created.ID.String())
	} else {
		f.log.Info("template created but not listed", "user_id", userID)
	}

	if errors.Is(err, errTemplateNotListed) || created == nil {
		return bot.EditMessage(s, i,
			fmt.Sprintf("Created **%s**. ChastiSafe has not listed it yet, so run `/template view` in a moment to see it.", session.draft.name),
			nil, []discordgo.MessageComponent{})
	}
	if full, fetchErr := client.TemplateForEdit(ctx, created.ID); fetchErr == nil && full != nil {
		created = full
	}
	return bot.EditMessageAllowed(s, i, "", templateViewEmbeds(created), templateViewComponents(created, f.baseURL), noMentions())
}

func (f *Feature) templatePanelError(s *discordgo.Session, i *discordgo.InteractionCreate, session *templateSession, note string) error {
	return bot.EditMessageAllowed(s, i, "", []*discordgo.MessageEmbed{
		templatePanelEmbed(session.draft, session.editing, "**"+clip(note, 500)+"**"),
	}, templatePanelComponents(session), noMentions())
}

func (f *Feature) templateShareComponent(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, templateID cs.ID, userID string) error {
	client, cred, err := f.clientFor(ctx, userID)
	if err != nil {
		return bot.ReplyEphemeral(s, i, f.templateLoginMessage(ctx, userID, err))
	}
	if err := bot.Defer(s, i, false); err != nil {
		return err
	}
	templates, err := client.Templates(ctx)
	if err != nil {
		return bot.Edit(s, i, f.apiFailure(ctx, userID, err))
	}
	var template *cs.Template
	for idx := range templates {
		if templates[idx].ID == templateID {
			template = &templates[idx]
			break
		}
	}
	if template == nil {
		return bot.Edit(s, i, "That template no longer exists.")
	}
	if err := shareableTemplate(template, cred.ChastiSafeID); err != nil {
		return bot.Edit(s, i, err.Error())
	}
	return f.respondShareTemplate(s, i, template, userID, interactionName(i))
}

func (f *Feature) templateEditComponent(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, templateID cs.ID, userID string) error {
	if err := bot.DeferUpdate(s, i); err != nil {
		return err
	}
	client, cred, err := f.clientFor(ctx, userID)
	if err != nil {
		return bot.Edit(s, i, f.templateLoginMessage(ctx, userID, err))
	}
	templates, err := client.Templates(ctx)
	if err != nil {
		return bot.Edit(s, i, f.apiFailure(ctx, userID, err))
	}
	var resolved *cs.Template
	for idx := range templates {
		if templates[idx].ID == templateID {
			resolved = &templates[idx]
			break
		}
	}
	if resolved == nil {
		return bot.Edit(s, i, "That template no longer exists.")
	}
	if err := ownedTemplate(resolved, cred.ChastiSafeID); err != nil {
		return bot.Edit(s, i, err.Error())
	}
	full, err := client.TemplateForEdit(ctx, resolved.ID)
	if err != nil {
		return bot.Edit(s, i, f.templateFailure(ctx, userID, err))
	}
	if full == nil {
		return bot.Edit(s, i, "That template no longer exists.")
	}
	session := &templateSession{
		id:        f.newID(),
		ownerID:   userID,
		startedAt: f.now(),
		editing:   true,
		original:  full,
		draft:     draftFromTemplate(full),
	}
	f.putTemplateSession(session)
	return bot.EditMessageAllowed(s, i, "", []*discordgo.MessageEmbed{
		templatePanelEmbed(session.draft, true, ""),
	}, templatePanelComponents(session), noMentions())
}

// handleTemplateModal routes modal submits for the create and edit forms and
// for delete confirmation.
func (f *Feature) handleTemplateModal(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	if !templatePrivateSurface(s, i) {
		return bot.ReplyEphemeral(s, i, templatePrivacyNotice)
	}
	parts := strings.Split(i.ModalSubmitData().CustomID, ":")
	if len(parts) < 3 || parts[0] != templateNamespace {
		return bot.ReplyEphemeral(s, i, "This form is out of date.")
	}
	action := parts[1]
	userID := bot.UserID(i)
	if userID == "" {
		return bot.ReplyEphemeral(s, i, "I cannot tell who you are.")
	}

	if action == templateActionDelete {
		return f.templateDeleteConfirm(ctx, s, i, userID, cs.ID(parts[2]))
	}

	session, ok := f.templateSession(parts[2])
	if !ok {
		return bot.ReplyEphemeral(s, i, "This template form expired. Run `/template create` or `/template edit` again.")
	}
	if session.ownerID != userID {
		return bot.ReplyEphemeral(s, i, "This template form belongs to someone else.")
	}

	components := i.ModalSubmitData().Components
	newMessage := i.Message == nil

	switch action {
	case templateActionBasic:
		next := copyDraft(session.draft)
		if err := applyTemplateBasics(next, components, session.editing); err != nil {
			return f.templateFormUpdate(s, i, session, true, newMessage, "**"+err.Error()+"**")
		}
		session.draft = next
		return f.templateFormUpdate(s, i, session, false, newMessage, "")
	case templateActionSection:
		if len(parts) < 4 {
			return bot.ReplyEphemeral(s, i, "This section is out of date.")
		}
		section := parts[3]
		next := copyDraft(session.draft)
		if err := applyTemplateSection(next, section, components); err != nil {
			return f.templateFormUpdate(s, i, session, false, newMessage, "**"+err.Error()+"**")
		}
		session.draft = next
		return f.templateFormUpdate(s, i, session, false, newMessage, "")
	case templateActionCard:
		if len(parts) < 4 {
			return bot.ReplyEphemeral(s, i, "This card is out of date.")
		}
		card := cs.Card(parts[3])
		if !card.Valid() {
			return bot.ReplyEphemeral(s, i, "This card is out of date.")
		}
		next := copyDraft(session.draft)
		if err := applyTemplateCard(next, card, components); err != nil {
			return f.templateFormUpdate(s, i, session, true, newMessage, "**"+err.Error()+"**")
		}
		session.draft = next
		return f.templateFormUpdate(s, i, session, true, newMessage, "")
	}
	return bot.ReplyEphemeral(s, i, "This form is out of date.")
}

// templateFormUpdate replaces the panel or, on the first Basics submit, makes
// a new private panel.
func (f *Feature) templateFormUpdate(s *discordgo.Session, i *discordgo.InteractionCreate, session *templateSession, cards bool, newMessage bool, note string) error {
	if newMessage {
		if err := bot.DeferEphemeral(s, i); err != nil {
			return err
		}
	} else if err := bot.DeferUpdate(s, i); err != nil {
		return err
	}
	if cards {
		return bot.EditMessage(s, i, "", []*discordgo.MessageEmbed{
			templateCardPanelEmbed(session.draft, note),
		}, templateCardPanelComponents(session))
	}
	return bot.EditMessageAllowed(s, i, "", []*discordgo.MessageEmbed{
		templatePanelEmbed(session.draft, session.editing, note),
	}, templatePanelComponents(session), noMentions())
}

func (f *Feature) templateDeleteConfirm(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, userID string, templateID cs.ID) error {
	if strings.TrimSpace(modalValue(i.ModalSubmitData().Components, templateActionDeleteInput)) != templateDeleteConfirmation {
		return bot.ReplyEphemeral(s, i, "Delete cancelled. Type `YES DELETE` exactly to confirm.")
	}
	if err := bot.DeferUpdate(s, i); err != nil {
		return err
	}
	client, cred, err := f.clientFor(ctx, userID)
	if err != nil {
		return bot.Edit(s, i, f.templateLoginMessage(ctx, userID, err))
	}
	templates, err := client.Templates(ctx)
	if err != nil {
		return bot.Edit(s, i, f.apiFailure(ctx, userID, err))
	}
	var found *cs.Template
	for idx := range templates {
		if templates[idx].ID == templateID {
			found = &templates[idx]
			break
		}
	}
	if found == nil {
		return bot.Edit(s, i, "That template no longer exists.")
	}
	if err := ownedTemplate(found, cred.ChastiSafeID); err != nil {
		return bot.Edit(s, i, err.Error())
	}
	if err := client.DeleteTemplate(ctx, templateID); err != nil {
		f.track("template delete failed: api")
		f.log.Info("deleting a template failed", "user_id", userID, "template_id", templateID.String(), "err", err)
		return bot.Edit(s, i, f.templateFailure(ctx, userID, err))
	}
	f.clearTemplateCaches(userID)
	f.track("template delete success")
	f.log.Info("template deleted", "user_id", userID, "template_id", templateID.String())
	return bot.Edit(s, i, fmt.Sprintf("Deleted **%s**. ChastiSafe may no longer update or reset locks that were loaded from it.", templateName(found)))
}

// handleTemplateAutocomplete suggests the caller's own templates, including
// disabled ones, for edit, view, and delete.
func (f *Feature) handleTemplateAutocomplete(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	data := i.ApplicationCommandData()
	if len(data.Options) == 0 {
		return bot.Autocomplete(s, i, nil)
	}
	ref, ok := focusedStringValue(data.Options[0].Options)
	if !ok {
		return bot.Autocomplete(s, i, nil)
	}
	userID := bot.UserID(i)
	if userID == "" {
		return bot.Autocomplete(s, i, nil)
	}
	ctx, cancel := context.WithTimeout(ctx, autocompleteTimeout)
	defer cancel()

	client, cred, err := f.clientFor(ctx, userID)
	if err != nil {
		return bot.Autocomplete(s, i, nil)
	}
	templates, ok := f.templateCache.get(userID)
	if !ok {
		templates, err = client.Templates(ctx)
		if err != nil {
			return bot.Autocomplete(s, i, nil)
		}
		f.templateCache.put(userID, templates)
	}
	return bot.Autocomplete(s, i, buildRefChoices(ref, templateCandidates(templates, cred.ChastiSafeID)))
}

// templateCandidates lists every template the caller owns, disabled included.
func templateCandidates(templates []cs.Template, chastisafeID string) []refChoice {
	out := make([]refChoice, 0, len(templates))
	for idx := range templates {
		template := &templates[idx]
		if ownedTemplate(template, chastisafeID) != nil {
			continue
		}
		out = append(out, refChoice{id: template.ID, name: templateName(template)})
	}
	return out
}

// resolveOwnedTemplate resolves a reference against only the caller's
// templates.
func resolveOwnedTemplate(ref string, templates []cs.Template, chastisafeID string) (*cs.Template, error) {
	owned := make([]cs.Template, 0, len(templates))
	for idx := range templates {
		if ownedTemplate(&templates[idx], chastisafeID) == nil {
			owned = append(owned, templates[idx])
		}
	}
	if len(owned) == 0 {
		return nil, errors.New("You do not manage any lock templates. Run `/template create` first.")
	}
	return resolveShareTemplate(ref, owned)
}

// ownedTemplate refuses a template that belongs to another keyholder.
func ownedTemplate(template *cs.Template, chastisafeID string) error {
	if template == nil {
		return errors.New("Lock template not found.")
	}
	owner := template.KeyholderID.String()
	if owner != "" && owner != "0" && chastisafeID != "" && owner != chastisafeID {
		return fmt.Errorf("**%s** belongs to another keyholder, so you cannot manage it.", templateName(template))
	}
	return nil
}

// templateFailure turns a template write error into a private reply.
func (f *Feature) templateFailure(ctx context.Context, userID string, err error) string {
	switch {
	case errors.Is(err, errTemplateNotListed):
		return "ChastiSafe created the template but has not listed it yet."
	case errors.Is(err, cs.ErrRefNotFound):
		return "That template no longer exists."
	case errors.Is(err, cs.ErrNotKeyholder):
		return "ChastiSafe says this account does not own that template."
	case errors.Is(err, cs.ErrNotAllowed):
		return "ChastiSafe does not allow that change for this template."
	default:
		return f.apiFailure(ctx, userID, err)
	}
}

// templateLoginMessage explains the keyholder credential rule in context.
func (f *Feature) templateLoginMessage(ctx context.Context, userID string, err error) string {
	if errors.Is(err, errNotLoggedIn) {
		return "Managing templates uses your own ChastiSafe account. Run `/login` with your keyholder developer code, then try again."
	}
	return f.apiFailure(ctx, userID, err)
}

func (f *Feature) clearTemplateCaches(userID string) {
	f.templateCache.forget(userID)
	f.forgetLockAutocomplete(userID)
}

var errTemplateNotListed = errors.New("locksmith: template created but not listed")

// createTemplate sends one create payload and finds the new template in the
// account list. A create response carries no ID.
func (f *Feature) createTemplate(ctx context.Context, client *cs.Client, name string, payload map[string]any) (*cs.Template, error) {
	before, err := client.Templates(ctx)
	if err != nil {
		return nil, err
	}
	oldIDs := make(map[string]struct{}, len(before))
	for _, template := range before {
		oldIDs[template.ID.String()] = struct{}{}
	}
	if err := client.CreateTemplate(ctx, payload); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < templateCreatePoll; attempt++ {
		templates, err := client.Templates(ctx)
		if err == nil {
			matches := newTemplateMatches(templates, oldIDs, name)
			switch len(matches) {
			case 1:
				return &matches[0], nil
			case 0:
				// The list can lag behind the write.
			default:
				return &matches[0], nil
			}
		}
		if attempt < templateCreatePoll-1 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(templatePollInterval):
			}
		}
	}
	return &cs.Template{LockName: strings.TrimSpace(name), Status: "ENABLED"}, errTemplateNotListed
}

func newTemplateMatches(templates []cs.Template, oldIDs map[string]struct{}, name string) []cs.Template {
	want := strings.ToLower(strings.TrimSpace(name))
	out := make([]cs.Template, 0, 1)
	for _, template := range templates {
		if _, exists := oldIDs[template.ID.String()]; exists {
			continue
		}
		if strings.ToLower(strings.TrimSpace(template.LockName)) == want {
			out = append(out, template)
		}
	}
	return out
}

const templatePrivacyNotice = "Keyholder template commands need a server channel or a DM with Locksmith. A group DM cannot keep this reply private."

// templatePrivateSurface reports whether an ephemeral reply is really private.
// Ephemeral is ignored in a group DM, which can include the lockee, so the
// keyholder view and forms are refused there.
func templatePrivateSurface(s *discordgo.Session, i *discordgo.InteractionCreate) bool {
	if i == nil {
		return true
	}
	if i.GuildID != "" {
		return true
	}
	switch i.Context {
	case discordgo.InteractionContextPrivateChannel:
		return false
	case discordgo.InteractionContextBotDM:
		return true
	}
	if s != nil && s.State != nil {
		if channel, err := s.State.Channel(i.ChannelID); err == nil && channel != nil {
			return channel.Type == discordgo.ChannelTypeDM
		}
	}
	return true
}

// putTemplateSession stores a session and prunes expired ones.
func (f *Feature) putTemplateSession(session *templateSession) {
	f.templateMu.Lock()
	defer f.templateMu.Unlock()
	now := f.now()
	for id, existing := range f.templateSessions {
		if now.Sub(existing.startedAt) > templateSessionTTL {
			delete(f.templateSessions, id)
		}
	}
	f.templateSessions[session.id] = session
}

func (f *Feature) templateSession(id string) (*templateSession, bool) {
	f.templateMu.Lock()
	defer f.templateMu.Unlock()
	session, ok := f.templateSessions[id]
	if !ok {
		return nil, false
	}
	if f.now().Sub(session.startedAt) > templateSessionTTL {
		delete(f.templateSessions, id)
		return nil, false
	}
	return session, true
}

func (f *Feature) deleteTemplateSession(id string) {
	f.templateMu.Lock()
	delete(f.templateSessions, id)
	f.templateMu.Unlock()
}
