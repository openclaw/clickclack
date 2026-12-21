package store

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

var botScopeBundles = map[string][]string{
	"bot:read": {
		"workspaces:read",
		"channels:read",
		"messages:read",
		"threads:read",
		"dms:read",
		"realtime:read",
		"profile:read",
	},
	"bot:write": {
		"workspaces:read",
		"channels:read",
		"messages:read",
		"messages:write",
		"threads:read",
		"threads:write",
		"dms:read",
		"dms:write",
		"realtime:read",
		"uploads:write",
		"profile:read",
		BotCommandsWriteScope,
	},
	"bot:admin": {
		"workspaces:read",
		"channels:read",
		"channels:write",
		"messages:read",
		"messages:write",
		"threads:read",
		"threads:write",
		"dms:read",
		"dms:write",
		"realtime:read",
		"uploads:write",
		"profile:read",
		BotCommandsWriteScope,
	},
}

var botAllowedScopes = []string{
	"workspaces:read",
	"channels:read",
	"channels:write",
	"messages:read",
	"messages:write",
	"threads:read",
	"threads:write",
	"dms:read",
	"dms:write",
	"realtime:read",
	"uploads:write",
	"profile:read",
	BotCommandsWriteScope,
	AgentActivityWriteScope,
}

func NormalizeBotScopes(values []string) ([]string, error) {
	scopes := map[string]bool{}
	for _, value := range values {
		for part := range strings.SplitSeq(value, ",") {
			scope := strings.TrimSpace(part)
			if scope == "" {
				continue
			}
			if bundle, ok := botScopeBundles[scope]; ok {
				for _, bundled := range bundle {
					scopes[bundled] = true
				}
			} else if slices.Contains(botAllowedScopes, scope) {
				scopes[scope] = true
			} else {
				return nil, errors.New("unknown bot scope: " + scope)
			}
		}
	}
	if len(scopes) == 0 {
		return slices.Sorted(slices.Values(botScopeBundles["bot:write"])), nil
	}
	return slices.Sorted(maps.Keys(scopes)), nil
}

func NormalizeSetupNonce(value string) (string, error) {
	nonce, err := NormalizeClientNonce(value)
	if err != nil {
		return "", err
	}
	if nonce != "" && len(nonce) < 16 {
		return "", errors.New("setup_nonce must be at least 16 characters")
	}
	return nonce, nil
}

func BotSetupScopesMatch(values, stored, normalized []string) bool {
	if slices.Equal(stored, normalized) {
		return true
	}
	usesWriteBundle := false
	hasScope := false
	for _, value := range values {
		for part := range strings.SplitSeq(value, ",") {
			scope := strings.TrimSpace(part)
			if scope == "" {
				continue
			}
			hasScope = true
			if scope == "bot:write" || scope == "bot:admin" {
				usesWriteBundle = true
			}
		}
	}
	if hasScope && !usesWriteBundle {
		return false
	}
	legacy := slices.DeleteFunc(slices.Clone(normalized), func(scope string) bool {
		return scope == BotCommandsWriteScope
	})
	return slices.Equal(stored, legacy)
}
