package feature

// Shared links, install URLs, and the short command guide used by the login
// reply. The full command reference lives on the /help Commands page.

import (
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
)

const (
	repoURL = "https://github.com/Zastraeaxyz/locksmith"
	// defaultClientID is the production application, used when the session has
	// not reported its own user yet.
	defaultClientID = "1574588415783997481"
	embedColor      = 0x5865F2
)

// sessionClientID reports the application ID when the session has learned it.
// Widgets that build links fall back to defaultClientID when it is empty.
func sessionClientID(s *discordgo.Session) string {
	if s != nil && s.State != nil && s.State.User != nil {
		return s.State.User.ID
	}
	return ""
}

// userInstallURL is Discord's User Install link, the recommended way to add
// Locksmith to an account.
func userInstallURL(clientID string) string {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		clientID = defaultClientID
	}
	return fmt.Sprintf(
		"https://discord.com/oauth2/authorize?client_id=%s&integration_type=1&scope=applications.commands",
		clientID,
	)
}

// guideText is the short command list and walkthrough in the private reply
// after a successful login.
func guideText() string {
	var b strings.Builder
	b.WriteString("**Commands**\n")
	b.WriteString("• `/lock status` shows your active locks, draws left, timers, and next check-in.\n")
	b.WriteString("• `/lock load link:<share link>` starts a shared lock. I generate a device code you cannot remember. Set your device to it, then forget it.\n")
	b.WriteString("• `/lock draw` opens the board. **Draw** picks a card, or `auto:true` takes every draw. When ready, it offers **Open**, **Put green back**, **Reset**, and **Let keyholder decide**.\n")
	b.WriteString("• `/lock open [ref]` opens a ready lock and shows its device code. The reply is private in servers and normal in DMs.\n")
	b.WriteString("• `/lock rate` rates your latest completed lock.\n")
	b.WriteString("• `/lock checkin [ref]` records a check-in when one is due.\n")
	b.WriteString("• `/lock log`, `/lock deck`, and `/lock progress` show draws, decks, and daily net progress.\n")
	b.WriteString("• `/lock share ref:<template>` lets keyholders post a lock with load buttons.\n")
	b.WriteString("• `/lock notify [enabled]` turns DM reminders on or off for locks loaded in the app. `/lock load` locks are watched automatically, and keyholder changes and freezes are included.\n")
	b.WriteString("• `/history` lists your completed locks. A private reply includes their codes.\n")
	b.WriteString("• `/profile`, `/rules`, and `/kinks` view or edit your markdown documents.\n")
	b.WriteString("• `/help` explains every command, card, and button in detail.\n")
	b.WriteString("• `/changelog` shows changes.\n")
	b.WriteString("• `/logout` removes your saved code.\n\n")

	b.WriteString("**Example: load, draw, check in**\n")
	b.WriteString("1. `/lock load link:https://chastisafe.com/#l/1234`, then set your device to the code I reply with and forget it.\n")
	b.WriteString("2. `/lock status` shows the lock and how many draws are ready.\n")
	b.WriteString("3. `/lock draw` opens the board. Press **Draw** until the lock is ready to open.\n")
	b.WriteString("4. Press **Open** or run `/lock open` to see the code again. Private `/history` keeps it too.\n")
	b.WriteString("5. When a check-in is due, press **Check-in** on the reminder DM, or run `/lock checkin`.\n\n")

	b.WriteString("**Keyholders**\n")
	b.WriteString("Create the template on chastisafe.com, then run `/lock share ref:My Lock`. ")
	b.WriteString("The post has **Load with Locksmith** for bot users and **Open in ChastiSafe** for everyone else.")
	return b.String()
}
