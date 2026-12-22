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
var linkedUploadID = regexp.MustCompile(`/api/(?:\./|[^/?#[:space:]]+/\.\./)*uploads/(?:\./|[^/?#[:space:]]+/\.\./)*(upl_[a-z0-9]{26})\.*(?:$|[^a-zA-Z0-9_.-])`)

func init() {
	modernsqlite.MustRegisterDeterministicScalarFunction(
		"clickclack_upload_ids", 1,
		func(_ *modernsqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			text, _ := args[0].(string)
			if !strings.Contains(text, "upl") && !strings.ContainsAny(text, "&%") {
				return "[]", nil
			}
			text = strings.ReplaceAll(html.UnescapeString(text), `\_`, "_")
			text = escapedByte.ReplaceAllStringFunc(text, func(value string) string {
				decoded, _ := url.PathUnescape(value)
				return decoded
			})
			matches := linkedUploadID.FindAllStringSubmatch(strings.ReplaceAll(text, `\`, "/"), -1)
			if len(matches) == 0 {
				return "[]", nil
			}
			ids := make([]string, len(matches))
			for i, match := range matches {
				ids[i] = match[1]
			}
			encoded, err := json.Marshal(ids)
			return string(encoded), err
		},
	)
}
