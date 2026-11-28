package feature

import (
	"strings"
	"testing"
)

func TestUserInstallURL(t *testing.T) {
	got := userInstallURL("123")
	want := "https://discord.com/oauth2/authorize?client_id=123&integration_type=1&scope=applications.commands"
	if got != want {
		t.Fatalf("url = %q, want %q", got, want)
	}
	if !strings.Contains(userInstallURL(""), defaultClientID) {
		t.Fatalf("empty client ID should fall back to %q", defaultClientID)
	}
}
