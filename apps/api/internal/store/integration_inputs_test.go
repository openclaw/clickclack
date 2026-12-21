package store

import (
	"slices"
	"strings"
	"testing"
)

func TestBotScopeBundles(t *testing.T) {
	read := []string{"channels:read", "dms:read", "messages:read", "profile:read", "realtime:read", "threads:read", "workspaces:read"}
	write := slices.Concat(read, []string{"commands:write", "dms:write", "messages:write", "threads:write", "uploads:write"})
	slices.Sort(write)
	for _, tc := range []struct {
		input []string
		want  []string
	}{
		{nil, write},
		{[]string{" , "}, write},
		{[]string{"bot:read"}, read},
		{[]string{" messages:read,bot:write ", "bot:read"}, write},
		{[]string{"bot:admin"}, slices.Insert(slices.Clone(write), 1, "channels:write")},
		{[]string{"agent_activity:write, bot:read"}, slices.Concat([]string{"agent_activity:write"}, read)},
	} {
		got, err := NormalizeBotScopes(tc.input)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("NormalizeBotScopes(%q) = %q, %v, want %q", tc.input, got, err, tc.want)
		}
	}
	if _, err := NormalizeBotScopes([]string{"bot:write,unknown"}); err == nil {
		t.Fatal("accepted an unknown scope")
	}
}

func TestLegacySetupGrantOnlyMatchesImplicitCommandScope(t *testing.T) {
	write, err := NormalizeBotScopes(nil)
	if err != nil {
		t.Fatal(err)
	}
	legacy := slices.DeleteFunc(slices.Clone(write), func(s string) bool { return s == "commands:write" })
	if !BotSetupScopesMatch(nil, legacy, write) || !BotSetupScopesMatch([]string{" bot:write "}, legacy, write) {
		t.Fatal("a replay of a pre-command bundle should accept the stored scopes")
	}
	if BotSetupScopesMatch(write, legacy, write) {
		t.Fatal("a request for explicit commands:write matched a legacy grant")
	}
}

func TestIntegrationInputs(t *testing.T) {
	commands, err := NormalizeBotCommands([]BotCommandInput{{Command: " HELLO ", Description: " Hello ", ArgsHint: " User "}})
	if err != nil || len(commands) != 1 || commands[0] != (BotCommandInput{Command: "/hello", Description: "Hello", ArgsHint: "User"}) {
		t.Fatalf("commands = %+v, %v", commands, err)
	}
	if _, err = NormalizeBotCommands(append(commands, BotCommandInput{Command: "HELLO", Description: "Hi"})); err == nil {
		t.Fatal("accepted duplicate normalized command")
	}
	if _, err = NormalizeCallbackURL("ftp://example.test"); err == nil {
		t.Fatal("accepted a non-HTTP callback")
	}
	events, err := NormalizeEventTypes([]string{" message.updated ", "message.created", "message.updated", ""})
	if err != nil || !slices.Equal(events, []string{"message.updated", "message.created"}) {
		t.Fatalf("events = %q, %v", events, err)
	}
	sub := EventSubscription{EventTypes: events}
	if !sub.MatchesEvent("message.created") || sub.MatchesEvent("message.deleted") {
		t.Fatal("event filter ignored")
	}
	sub.EventTypes = []string{"*"}
	if !sub.MatchesEvent("message.deleted") {
		t.Fatal("wildcard ignored")
	}
	scopes, err := NormalizeConnectedAccountScopes([]string{" write ", "", "read", "write"})
	if err != nil || !slices.Equal(scopes, []string{"write", "read"}) {
		t.Fatalf("scopes = %q, %v", scopes, err)
	}
	if _, err = NormalizeConnectedAccountScopes([]string{strings.Repeat("é", 61)}); err == nil {
		t.Fatal("accepted scope over 120 bytes")
	}
}
