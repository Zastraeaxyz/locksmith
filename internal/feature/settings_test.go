package feature

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	// Tests must not depend on the host having system zoneinfo.
	_ "time/tzdata"

	"github.com/bwmarrin/discordgo"

	"locksmith/internal/store"
)

func TestParseTimezone(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantName  string
		wantZone  string
		wantError bool
	}{
		{name: "empty is UTC", input: "", wantName: "UTC", wantZone: "UTC"},
		{name: "utc", input: " utc ", wantName: "UTC", wantZone: "UTC"},
		{name: "IANA", input: "Europe/Berlin", wantName: "Europe/Berlin", wantZone: "Europe/Berlin"},
		{name: "IANA without case", input: "europe/berlin", wantName: "Europe/Berlin", wantZone: "Europe/Berlin"},
		{name: "offset hours", input: "UTC+2", wantName: "UTC+2", wantZone: "UTC+2"},
		{name: "offset half hour", input: "GMT-5:30", wantName: "UTC-5:30", wantZone: "UTC-5:30"},
		{name: "offset compact", input: "+0130", wantName: "UTC+1:30", wantZone: "UTC+1:30"},
		{name: "offset zero", input: "UTC-0", wantName: "UTC", wantZone: "UTC"},
		{name: "local is rejected", input: "Local", wantError: true},
		{name: "unknown zone", input: "Mars/Olympus", wantError: true},
		{name: "offset out of range", input: "UTC+15", wantError: true},
		{name: "minutes out of range", input: "UTC+2:70", wantError: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			loc, canonical, err := parseTimezone(tc.input)
			if tc.wantError {
				if err == nil {
					t.Fatalf("parseTimezone(%q) = %v, %q, want error", tc.input, loc, canonical)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseTimezone(%q): %v", tc.input, err)
			}
			if canonical != tc.wantZone {
				t.Errorf("canonical = %q, want %q", canonical, tc.wantZone)
			}
			if loc == nil || loc.String() != tc.wantName {
				t.Errorf("location = %v, want %q", loc, tc.wantName)
			}
		})
	}
}

func TestParseTimezoneOffsets(t *testing.T) {
	tests := []struct {
		input  string
		offset int
	}{
		{"UTC+2", 2 * 3600},
		{"UTC-5:30", -(5*3600 + 30*60)},
		{"+0130", 90 * 60},
		{"UTC-0", 0},
	}
	for _, tc := range tests {
		loc, _, err := parseTimezone(tc.input)
		if err != nil {
			t.Fatalf("parseTimezone(%q): %v", tc.input, err)
		}
		_, offset := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).In(loc).Zone()
		if offset != tc.offset {
			t.Errorf("parseTimezone(%q) offset = %d, want %d", tc.input, offset, tc.offset)
		}
	}
}

func TestTimezoneListResolves(t *testing.T) {
	total := 0
	for _, region := range timezoneRegions {
		zones, ok := timezoneZonesByRegion[region]
		if !ok || len(zones) == 0 {
			t.Fatalf("region %q has no zones", region)
		}
		for _, name := range zones {
			if !strings.HasPrefix(name, region+"/") {
				t.Errorf("%q is not in its region %q", name, region)
			}
			if _, err := time.LoadLocation(name); err != nil {
				t.Errorf("LoadLocation(%q): %v", name, err)
			}
		}
		total += len(zones)
	}
	if total < 250 {
		t.Fatalf("zone list has %d entries, want the full IANA set", total)
	}
}

func TestSettingsRegionRow(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	row, ok := settingsTimezoneRow("Europe/Berlin", "", 0, now).(discordgo.ActionsRow)
	if !ok || len(row.Components) != 1 {
		t.Fatalf("row = %+v", row)
	}
	menu, ok := row.Components[0].(*discordgo.SelectMenu)
	if !ok {
		t.Fatalf("component = %T", row.Components[0])
	}
	if menu.CustomID != "settings:tz:regions" {
		t.Errorf("custom ID = %q", menu.CustomID)
	}
	if len(menu.Options) != len(timezoneRegions)+2 {
		t.Fatalf("options = %d, want %d regions plus UTC and typed entry",
			len(menu.Options), len(timezoneRegions))
	}
	var regions, utc, typed int
	for _, option := range menu.Options {
		switch {
		case strings.HasPrefix(option.Value, settingsValueRegion):
			regions++
		case option.Value == settingsValueZone+settingsValueUTC:
			utc++
		case option.Value == settingsValueType:
			typed++
		}
	}
	if regions != len(timezoneRegions) || utc != 1 || typed != 1 {
		t.Fatalf("region options = %d, UTC = %d, typed = %d", regions, utc, typed)
	}
}

func TestSettingsZoneRowPages(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	zones := timezoneZonesByRegion["America"]

	first := tzMenu(t, settingsTimezoneRow("Europe/Berlin", "America", 0, now))
	if first.CustomID != "settings:tz:America:0" {
		t.Errorf("custom ID = %q", first.CustomID)
	}
	// 21 zones plus next page, regions, and typed entry.
	if len(first.Options) != timezonePageSize+3 {
		t.Fatalf("first page options = %d, want %d", len(first.Options), timezonePageSize+3)
	}
	next := false
	for _, option := range first.Options {
		if option.Value == settingsValuePage+"America:1" {
			next = true
		}
	}
	if !next {
		t.Error("first page does not offer the next page")
	}
	if !strings.Contains(first.Options[0].Label, " · UTC") {
		t.Errorf("zone label = %q, want an offset", first.Options[0].Label)
	}

	lastPage := pagesFor(len(zones)) - 1
	last := tzMenu(t, settingsTimezoneRow("Europe/Berlin", "America", lastPage, now))
	if last.Options[0].Value != settingsValuePage+"America:"+strconv.Itoa(lastPage-1) {
		t.Errorf("last page first option = %q, want a previous page entry", last.Options[0].Value)
	}
	for _, option := range last.Options {
		if strings.HasPrefix(option.Value, settingsValuePage+"America:") && strings.HasSuffix(option.Value, ":"+strconv.Itoa(lastPage+1)) {
			t.Fatalf("last page offers a next page: %q", option.Value)
		}
	}

	// A current zone on the shown page is preselected.
	europe := tzMenu(t, settingsTimezoneRow("Europe/Berlin", "Europe", 0, now))
	found := false
	for _, option := range europe.Options {
		if option.Value == settingsValueZone+"Europe/Berlin" {
			found = true
			if !option.Default {
				t.Error("current zone is not the default option")
			}
		}
	}
	if !found {
		t.Error("Europe/Berlin is missing from the Europe page")
	}
}

func TestSettingsMenuState(t *testing.T) {
	tests := []struct {
		customID string
		region   string
		page     int
		ok       bool
	}{
		{"settings:tz:regions", "", 0, true},
		{"settings:tz:Europe:2", "Europe", 2, true},
		{"settings:tz:Europe:x", "", 0, false},
		{"settings:tz:Nowhere:0", "", 0, false},
		{"settings:other", "", 0, false},
		{"settings:tz:Europe", "", 0, false},
	}
	for _, tc := range tests {
		region, page, ok := settingsMenuState(tc.customID)
		if ok != tc.ok || region != tc.region || page != tc.page {
			t.Errorf("settingsMenuState(%q) = %q, %d, %v", tc.customID, region, page, ok)
		}
	}
}

func TestUserLocationFallsBackToUTC(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	f := New(Options{Store: st})
	if loc := f.userLocation(ctx, "user-1"); loc != time.UTC {
		t.Fatalf("unset location = %v, want UTC", loc)
	}

	if err := st.SetTimezone(ctx, "user-1", "Asia/Tokyo"); err != nil {
		t.Fatalf("SetTimezone: %v", err)
	}
	if loc := f.userLocation(ctx, "user-1"); loc.String() != "Asia/Tokyo" {
		t.Fatalf("location = %v, want Asia/Tokyo", loc)
	}

	// A stored value that no longer resolves must not break reports.
	if err := st.SetTimezone(ctx, "user-1", "Nowhere/Lost"); err != nil {
		t.Fatalf("SetTimezone: %v", err)
	}
	if loc := f.userLocation(ctx, "user-1"); loc != time.UTC {
		t.Fatalf("invalid location = %v, want UTC", loc)
	}
}

func TestSettingsEmbed(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	unset := settingsEmbed("", "UTC", time.UTC, now, "")
	if unset.Title != "Settings" {
		t.Errorf("title = %q", unset.Title)
	}
	if !strings.Contains(unset.Fields[0].Value, "the default") {
		t.Errorf("default timezone field = %q", unset.Fields[0].Value)
	}

	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	set := settingsEmbed("Europe/Berlin", "Europe/Berlin", berlin, now, "Timezone set to `Europe/Berlin`.")
	if !strings.Contains(set.Fields[0].Value, "`Europe/Berlin` · UTC+1") {
		t.Errorf("timezone field = %q", set.Fields[0].Value)
	}
	if !strings.Contains(set.Fields[0].Value, "Local time is Sun 29 Nov, 13:00") {
		t.Errorf("local clock = %q", set.Fields[0].Value)
	}
	if !strings.Contains(set.Description, "Timezone set to") {
		t.Errorf("confirmation = %q", set.Description)
	}
}

func TestOffsetLabel(t *testing.T) {
	tests := map[int]string{
		0:                 "UTC",
		3600:              "UTC+1",
		-5*3600 - 30*60:   "UTC-5:30",
		5*3600 + 45*60:    "UTC+5:45",
		-(9*3600 + 30*60): "UTC-9:30",
	}
	for offset, want := range tests {
		if got := offsetLabel(offset); got != want {
			t.Errorf("offsetLabel(%d) = %q, want %q", offset, got, want)
		}
	}
}

func tzMenu(t *testing.T, component discordgo.MessageComponent) *discordgo.SelectMenu {
	t.Helper()
	row, ok := component.(discordgo.ActionsRow)
	if !ok || len(row.Components) != 1 {
		t.Fatalf("row = %+v", component)
	}
	menu, ok := row.Components[0].(*discordgo.SelectMenu)
	if !ok {
		t.Fatalf("component = %T", row.Components[0])
	}
	return menu
}

// pagesFor mirrors the page count the settings row builds for a zone list.
func pagesFor(zones int) int {
	return (zones + timezonePageSize - 1) / timezonePageSize
}
