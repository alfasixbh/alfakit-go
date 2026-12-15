package alfakit

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"sync"
)

// optionListsJSON are the full currency, language and time zone lists Select offers without
// codes, from ICU as PHP reads them (`php lang/options/generate.php` writes the file).
//
//go:embed lang/options/lists.json
var optionListsJSON []byte

// lists are the decoded lists: currencies' English names by ISO code, languages' English and
// own names by code, IANA time zones.
type lists struct {
	Currencies map[string]string    `json:"currencies"`
	Languages  map[string][2]string `json:"languages"`
	Timezones  []string             `json:"timezones"`
}

// optionLists parses the embedded lists once.
var optionLists = sync.OnceValue(func() lists {
	var out lists
	_ = json.Unmarshal(optionListsJSON, &out)
	return out
})

// sortOptionsByLabel orders options by label, ignoring case (PHP's `asort` with
// SORT_NATURAL | SORT_FLAG_CASE, for labels without numbers).
func sortOptionsByLabel(options []Option) {
	slices.SortStableFunc(options, func(a, b Option) int {
		return strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
	})
}
