package store

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxBotCommands = 100

var botCommandPattern = regexp.MustCompile(`^/[a-z0-9_-]{1,32}$`)

func NormalizeSlashCommand(command string) string {
	command = strings.ToLower(strings.TrimSpace(command))
	if command == "" {
		return ""
	}
	if !strings.HasPrefix(command, "/") {
		command = "/" + command
	}
	return command
}

func NormalizeBotCommands(commands []BotCommandInput) ([]BotCommandInput, error) {
	if len(commands) > maxBotCommands {
		return nil, fmt.Errorf("commands must contain at most %d entries", maxBotCommands)
	}
	normalized := make([]BotCommandInput, 0, len(commands))
	seen := make(map[string]struct{}, len(commands))
	for i, input := range commands {
		command := NormalizeSlashCommand(input.Command)
		if !botCommandPattern.MatchString(command) {
			return nil, fmt.Errorf("commands[%d].command must match %s after normalization", i, botCommandPattern)
		}
		description := strings.TrimSpace(input.Description)
		if description == "" {
			return nil, fmt.Errorf("commands[%d].description is required", i)
		}
		if utf8.RuneCountInString(description) > 100 {
			return nil, fmt.Errorf("commands[%d].description must be at most 100 characters", i)
		}
		argsHint := strings.TrimSpace(input.ArgsHint)
		if utf8.RuneCountInString(argsHint) > 100 {
			return nil, fmt.Errorf("commands[%d].args_hint must be at most 100 characters", i)
		}
		if _, exists := seen[command]; exists {
			return nil, fmt.Errorf("commands[%d].command duplicates %s", i, command)
		}
		seen[command] = struct{}{}
		normalized = append(normalized, BotCommandInput{
			Command:     command,
			Description: description,
			ArgsHint:    argsHint,
		})
	}
	return normalized, nil
}

func NormalizeCallbackURL(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("callback_url is required")
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", errors.New("callback_url must be an http or https URL")
	}
	return value, nil
}

func NormalizeEventTypes(values []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if value != "*" && !IsDurableEventType(value) {
			return nil, fmt.Errorf("unknown event type %q", value)
		}
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil, errors.New("event_types is required")
	}
	return out, nil
}

func NormalizeConnectedAccountScopes(values []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		if len(value) > 120 {
			return nil, errors.New("list value is too long")
		}
		seen[value] = true
		out = append(out, value)
	}
	return out, nil
}

func (s EventSubscription) MatchesEvent(eventType string) bool {
	return slices.Contains(s.EventTypes, "*") || slices.Contains(s.EventTypes, eventType)
}
