package feature

// The settings module holds per-member preferences that are not part of
// ChastiSafe. /settings opens a private message with one row per setting; the
// timezone row is the first. A new setting adds a store column, a row here, and
// a value branch in the component handler.

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"locksmith/internal/bot"
)

const (
	settingsNamespace = "settings"

	// settingsZoneModal is the custom ID of the modal that accepts a typed
	// zone. It shares the settings namespace with the component handler.
	settingsZoneModal = settingsNamespace + ":zone"

	// timezonePageSize leaves room in Discord's 25 option select for the
	// region, typed-zone, and page navigation entries.
	timezonePageSize = 21
)

// settings select values. A zone is the only kind of value the handler stores;
// the others move the menu or open the typed-zone modal.
const (
	settingsValueRegions  = "regions"
	settingsValueType     = "type"
	settingsValueRegion   = "region:"
	settingsValueZone     = "zone:"
	settingsValuePage     = "page:"
	settingsValueUTC      = "UTC"
	settingsBackToRegions = "◀ Regions"
)

func settingsCommand() *discordgo.ApplicationCommand {
	return &discordgo.ApplicationCommand{
		Name:        "settings",
		Description: "Set your personal Locksmith settings",
	}
}

// handleSettingsCommand opens the private settings message.
func (f *Feature) handleSettingsCommand(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	userID := bot.UserID(i)
	if userID == "" {
		return bot.ReplyEphemeral(s, i, "I cannot tell who you are.")
	}
	if err := bot.DeferEphemeral(s, i); err != nil {
		return err
	}
	return f.renderSettings(ctx, s, i, userID, "", 0, "")
}

// handleSettingsComponent moves the timezone menu or stores the chosen zone.
func (f *Feature) handleSettingsComponent(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	userID := bot.UserID(i)
	if userID == "" {
		return bot.ReplyEphemeral(s, i, "I cannot tell who you are.")
	}
	data := i.MessageComponentData()
	if len(data.Values) == 0 {
		return bot.DeferUpdate(s, i)
	}

	region, page, ok := settingsMenuState(data.CustomID)
	if !ok {
		return bot.ReplyEphemeral(s, i, "This menu is out of date. Run `/settings` again.")
	}

	value := data.Values[0]
	switch {
	case value == settingsValueType:
		// A modal cannot be opened after an update is deferred.
		return f.openTimezoneModal(s, i)
	case value == settingsValueRegions:
		if err := bot.DeferUpdate(s, i); err != nil {
			return err
		}
		return f.renderSettings(ctx, s, i, userID, "", 0, "")
	case strings.HasPrefix(value, settingsValuePage):
		nextRegion, nextPage, ok := parseSettingsPage(value)
		if !ok {
			return bot.ReplyEphemeral(s, i, "This menu is out of date. Run `/settings` again.")
		}
		if err := bot.DeferUpdate(s, i); err != nil {
			return err
		}
		return f.renderSettings(ctx, s, i, userID, nextRegion, nextPage, "")
	case strings.HasPrefix(value, settingsValueRegion):
		nextRegion := strings.TrimPrefix(value, settingsValueRegion)
		if _, ok := timezoneZonesByRegion[nextRegion]; !ok {
			return bot.ReplyEphemeral(s, i, "This menu is out of date. Run `/settings` again.")
		}
		if err := bot.DeferUpdate(s, i); err != nil {
			return err
		}
		return f.renderSettings(ctx, s, i, userID, nextRegion, 0, "")
	case strings.HasPrefix(value, settingsValueZone):
		zone := strings.TrimPrefix(value, settingsValueZone)
		if err := bot.DeferUpdate(s, i); err != nil {
			return err
		}
		return f.saveTimezone(ctx, s, i, userID, zone)
	}

	// The select was rebuilt with a different row. Keep the current view.
	if err := bot.DeferUpdate(s, i); err != nil {
		return err
	}
	return f.renderSettings(ctx, s, i, userID, region, page, "")
}

// handleSettingsModal stores a zone typed into the modal.
func (f *Feature) handleSettingsModal(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) error {
	userID := bot.UserID(i)
	if userID == "" {
		return bot.ReplyEphemeral(s, i, "I cannot tell who you are.")
	}
	raw := modalValue(i.ModalSubmitData().Components, "zone")
	loc, canonical, err := parseTimezone(raw)
	if err != nil {
		return bot.ReplyEphemeral(s, i, err.Error())
	}
	if err := f.storeTimezone(ctx, userID, canonical); err != nil {
		f.log.Warn("saving a timezone", "user_id", userID, "err", err)
		return bot.ReplyEphemeral(s, i, "I could not save your timezone. Try again in a moment.")
	}
	f.track("timezone set")
	return bot.ReplyEphemeral(s, i, timezoneSavedText(canonical, loc, f.now()))
}

// openTimezoneModal shows the typed-zone form.
func (f *Feature) openTimezoneModal(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{
			Title:    "Set your timezone",
			CustomID: settingsZoneModal,
			Components: []discordgo.MessageComponent{
				&discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						&discordgo.TextInput{
							CustomID:    "zone",
							Label:       "Timezone",
							Style:       discordgo.TextInputShort,
							Placeholder: "Europe/Berlin, America/New_York, or UTC+2",
							MinLength:   1,
							MaxLength:   64,
							Required:    boolPtr(true),
						},
					},
				},
			},
		},
	})
}

// saveTimezone stores a zone picked from the menu.
func (f *Feature) saveTimezone(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, userID, raw string) error {
	loc, canonical, err := parseTimezone(raw)
	if err != nil {
		return f.renderSettings(ctx, s, i, userID, "", 0, err.Error())
	}
	if err := f.storeTimezone(ctx, userID, canonical); err != nil {
		f.log.Warn("saving a timezone", "user_id", userID, "err", err)
		return f.renderSettings(ctx, s, i, userID, "", 0,
			"I could not save your timezone. Try again in a moment.")
	}
	f.track("timezone set")
	return f.renderSettings(ctx, s, i, userID, "", 0, timezoneSavedText(canonical, loc, f.now()))
}

// renderSettings edits the private settings message. region and page choose
// which timezone list the select shows; note is a confirmation or an error.
func (f *Feature) renderSettings(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, userID, region string, page int, note string) error {
	now := f.now()
	zone := f.storeTimezoneValue(ctx, userID)
	loc, canonical := resolveTimezone(zone)
	embed := settingsEmbed(zone, canonical, loc, now, note)
	return bot.EditMessage(s, i, "", []*discordgo.MessageEmbed{embed},
		[]discordgo.MessageComponent{settingsTimezoneRow(canonical, region, page, now)})
}

// settingsEmbed renders the current settings and a confirmation line.
func settingsEmbed(stored, canonical string, loc *time.Location, now time.Time, note string) *discordgo.MessageEmbed {
	value := fmt.Sprintf("%s · %s", displayZone(canonical), offsetLabelAt(loc, now))
	if strings.TrimSpace(stored) == "" {
		value = "`UTC` · the default"
	}

	description := "Choose a region below, then a city. **Type a zone** accepts an IANA name or an offset."
	if note != "" {
		description += "\n\n" + note
	}
	return &discordgo.MessageEmbed{
		Title:       "Settings",
		Description: description,
		Color:       embedColor,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name:  "Timezone",
				Value: value + "\nLocal time is " + localClock(now, loc) + ".",
			},
			{
				Name:  "Day boundaries",
				Value: "`/lock progress` breaks its days in this zone.",
			},
		},
	}
}

// settingsTimezoneRow builds the region select or one page of a region's zones.
func settingsTimezoneRow(current, region string, page int, now time.Time) discordgo.MessageComponent {
	selectMenu := &discordgo.SelectMenu{
		CustomID:    settingsNamespace + ":tz:regions",
		Placeholder: "Set your timezone",
		MinValues:   intPtr(1),
		MaxValues:   1,
	}

	if region == "" {
		for _, name := range timezoneRegions {
			selectMenu.Options = append(selectMenu.Options, discordgo.SelectMenuOption{
				Label: name,
				Value: settingsValueRegion + name,
			})
		}
		selectMenu.Options = append(selectMenu.Options, discordgo.SelectMenuOption{
			Label:   "UTC",
			Value:   settingsValueZone + settingsValueUTC,
			Default: current == settingsValueUTC,
		},
			discordgo.SelectMenuOption{
				Label:       "Type a zone...",
				Description: "Enter an IANA name or an offset",
				Value:       settingsValueType,
			})
		return discordgo.ActionsRow{Components: []discordgo.MessageComponent{selectMenu}}
	}

	zones := timezoneZonesByRegion[region]
	start := page * timezonePageSize
	if start >= len(zones) {
		start = 0
		page = 0
	}
	end := min(start+timezonePageSize, len(zones))
	selectMenu.CustomID = fmt.Sprintf("%s:tz:%s:%d", settingsNamespace, region, page)

	if page > 0 {
		selectMenu.Options = append(selectMenu.Options, discordgo.SelectMenuOption{
			Label: "◀ Previous page",
			Value: fmt.Sprintf("%s%s:%d", settingsValuePage, region, page-1),
		})
	}
	for _, name := range zones[start:end] {
		selectMenu.Options = append(selectMenu.Options, discordgo.SelectMenuOption{
			Label:   timezoneOptionLabel(name, now),
			Value:   settingsValueZone + name,
			Default: name == current,
		})
	}
	if end < len(zones) {
		selectMenu.Options = append(selectMenu.Options, discordgo.SelectMenuOption{
			Label: "Next page ▶",
			Value: fmt.Sprintf("%s%s:%d", settingsValuePage, region, page+1),
		})
	}
	selectMenu.Options = append(selectMenu.Options, discordgo.SelectMenuOption{Label: settingsBackToRegions, Value: settingsValueRegions},
		discordgo.SelectMenuOption{Label: "Type a zone...", Value: settingsValueType})

	return discordgo.ActionsRow{Components: []discordgo.MessageComponent{selectMenu}}
}

// settingsMenuState parses a timezone select custom ID into its region and
// page. The region menu uses an empty region.
func settingsMenuState(customID string) (string, int, bool) {
	tail := strings.TrimPrefix(customID, settingsNamespace+":tz:")
	if tail == customID {
		return "", 0, false
	}
	if tail == "regions" {
		return "", 0, true
	}
	parts := strings.Split(tail, ":")
	if len(parts) != 2 {
		return "", 0, false
	}
	if _, ok := timezoneZonesByRegion[parts[0]]; !ok {
		return "", 0, false
	}
	page, err := strconv.Atoi(parts[1])
	if err != nil || page < 0 {
		return "", 0, false
	}
	return parts[0], page, true
}

// parseSettingsPage parses a "page:<region>:<n>" select value.
func parseSettingsPage(value string) (string, int, bool) {
	tail := strings.TrimPrefix(value, settingsValuePage)
	parts := strings.Split(tail, ":")
	if len(parts) != 2 {
		return "", 0, false
	}
	if _, ok := timezoneZonesByRegion[parts[0]]; !ok {
		return "", 0, false
	}
	page, err := strconv.Atoi(parts[1])
	if err != nil || page < 0 {
		return "", 0, false
	}
	return parts[0], page, true
}

// storeTimezoneValue returns the saved zone, treating a read failure as unset.
func (f *Feature) storeTimezoneValue(ctx context.Context, userID string) string {
	if f == nil || f.store == nil {
		return ""
	}
	zone, err := f.store.Timezone(ctx, userID)
	if err != nil {
		f.log.Warn("reading a timezone", "user_id", userID, "err", err)
		return ""
	}
	return zone
}

// storeTimezone saves a canonical zone value.
func (f *Feature) storeTimezone(ctx context.Context, userID, zone string) error {
	if f == nil || f.store == nil {
		return errNotConfigured
	}
	return f.store.SetTimezone(ctx, userID, zone)
}

// userLocation returns the zone a member chose for day boundaries. An unset,
// unreadable, or invalid zone falls back to UTC.
func (f *Feature) userLocation(ctx context.Context, userID string) *time.Location {
	zone := f.storeTimezoneValue(ctx, userID)
	loc, _, err := parseTimezone(zone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// resolveTimezone turns a stored value into a location and the canonical value
// used for display. An empty or invalid value falls back to UTC.
func resolveTimezone(stored string) (*time.Location, string) {
	loc, canonical, err := parseTimezone(stored)
	if err != nil {
		return time.UTC, settingsValueUTC
	}
	return loc, canonical
}

// displayZone formats a canonical value for the settings summary.
func displayZone(canonical string) string {
	return "`" + canonical + "`"
}

// timezoneSavedText confirms a change and shows the local clock.
func timezoneSavedText(canonical string, loc *time.Location, now time.Time) string {
	return fmt.Sprintf("Timezone set to `%s`. Local time is %s, and `/lock progress` now breaks days there.",
		canonical, localClock(now, loc))
}

// localClock renders the wall clock in a chosen zone. Discord timestamps follow
// the viewer's client locale, which is not necessarily the zone being set.
func localClock(now time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	return now.In(loc).Format("Mon 2 Jan, 15:04")
}

// offsetLabelAt renders the zone's current offset, for example UTC+01:00.
func offsetLabelAt(loc *time.Location, now time.Time) string {
	if loc == nil {
		loc = time.UTC
	}
	_, offset := now.In(loc).Zone()
	return offsetLabel(offset)
}

func offsetLabel(offset int) string {
	if offset == 0 {
		return "UTC"
	}
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	hours := offset / 3600
	minutes := offset % 3600 / 60
	if minutes == 0 {
		return fmt.Sprintf("UTC%s%d", sign, hours)
	}
	return fmt.Sprintf("UTC%s%d:%02d", sign, hours, minutes)
}

// timezoneOptionLabel adds the current offset to a zone name. Discord truncates
// labels over 100 characters, so the name is kept first.
func timezoneOptionLabel(name string, now time.Time) string {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return name
	}
	return name + " · " + offsetLabelAt(loc, now)
}

// timezoneOffsetPattern matches typed offsets such as UTC+2, UTC-05:30, and
// +01:00.
var timezoneOffsetPattern = regexp.MustCompile(`(?i)^(?:utc|gmt)?\s*([+-])\s*(\d{1,2})(?::?(\d{2}))?$`)

// parseTimezone resolves a stored or typed zone value. It returns the location
// and the canonical value to store: UTC, an IANA name, or UTC+HH:MM.
func parseTimezone(raw string) (*time.Location, string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || strings.EqualFold(value, "utc") || strings.EqualFold(value, "gmt") {
		return time.UTC, settingsValueUTC, nil
	}
	if strings.EqualFold(value, "local") {
		return nil, "", fmt.Errorf("`Local` is not a fixed zone. Use an IANA name like `Europe/Berlin`.")
	}

	if match := timezoneOffsetPattern.FindStringSubmatch(value); match != nil {
		hours, _ := strconv.Atoi(match[2])
		minutes, _ := strconv.Atoi(match[3])
		if hours > 14 || minutes > 59 {
			return nil, "", fmt.Errorf("`%s` is not a valid offset. Use something like `UTC+2` or `UTC-05:30`.", value)
		}
		offset := hours*3600 + minutes*60
		if match[1] == "-" {
			offset = -offset
		}
		canonical := offsetLabel(offset)
		return time.FixedZone(canonical, offset), canonical, nil
	}

	if loc, err := time.LoadLocation(value); err == nil {
		return loc, value, nil
	}
	if canonical, ok := knownTimezone(strings.ToLower(value)); ok {
		loc, err := time.LoadLocation(canonical)
		if err == nil {
			return loc, canonical, nil
		}
	}
	return nil, "", fmt.Errorf("I do not know the timezone `%s`. Use an IANA name like `Europe/Berlin`, or an offset like `UTC+2`.", value)
}

// knownTimezone matches a typed name to the selectable list without case.
func knownTimezone(lower string) (string, bool) {
	if lower == strings.ToLower(settingsValueUTC) {
		return settingsValueUTC, true
	}
	for _, zones := range timezoneZonesByRegion {
		for _, name := range zones {
			if strings.ToLower(name) == lower {
				return name, true
			}
		}
	}
	return "", false
}

func intPtr(value int) *int {
	return &value
}

func boolPtr(value bool) *bool {
	return &value
}
