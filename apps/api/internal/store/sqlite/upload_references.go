package sqlite

import (
	"database/sql/driver"
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"strings"

	modernsqlite "modernc.org/sqlite"
)

var escapedByte = regexp.MustCompile(`%[0-9a-fA-F]{2}`)

const uploadPathEnd = `/(upl_[a-z0-9]{26})\.*(?:$|[^a-zA-Z0-9_./-])`

var uploadPath = regexp.MustCompile(`(?:^|[^[:alnum:]_./-])(?://[^/?#[:space:]<>]+)?/api/uploads` + uploadPathEnd)
var uploadPathWithTraversal = regexp.MustCompile(uploadPathEnd)
var markdownEscape = regexp.MustCompile(`\\([[:punct:]])`)

func init() {
	modernsqlite.MustRegisterDeterministicScalarFunction(
		"clickclack_upload_ids", 1,
		func(_ *modernsqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			text, _ := args[0].(string)
			if !strings.Contains(text, "upl") && !strings.ContainsAny(text, "&%") {
				return "[]", nil
			}
			text = markdownEscape.ReplaceAllString(text, "$1")
			text = strings.ReplaceAll(html.UnescapeString(text), `\`, "/")
			text = escapedByte.ReplaceAllStringFunc(text, func(value string) string {
				decoded, _ := url.PathUnescape(value)
				if !strings.Contains("abcdefghijklmnopqrstuvwxyz0123456789_.", decoded) {
					return value
				}
				return decoded
			})
			pattern := uploadPath
			if strings.Contains(text, "./") {
				pattern = uploadPathWithTraversal
			}
			ids := []string{}
			for {
				match := pattern.FindStringSubmatchIndex(text)
				if match == nil {
					break
				}
				ids = append(ids, text[match[2]:match[3]])
				text = text[match[3]:]
			}
			if len(ids) == 0 {
				return "[]", nil
			}
			encoded, err := json.Marshal(ids)
			return string(encoded), err
		},
	)
}
