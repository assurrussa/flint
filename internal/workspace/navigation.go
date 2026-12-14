package workspace

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Navigation contains stable identifiers only. Resource links and their labels
// are resolved again under the current viewer's scoped read permissions.
type Navigation struct {
	FavoriteIDs []string    `json:"favoriteIDs"`
	Recent      []RecordRef `json:"recent"`
}

type RecordRef struct {
	Resource string `json:"resource"`
	ID       string `json:"id"`
}

func validNavigation(n Navigation) bool {
	if !validKeys(n.FavoriteIDs) || len(n.Recent) > 15 {
		return false
	}
	seen := map[RecordRef]bool{}
	for _, record := range n.Recent {
		if seen[record] || !ValidKey(record.Resource) || !ValidKey(record.ID) {
			return false
		}
		seen[record] = true
	}
	return true
}

type dashboard struct {
	Order  []string `json:"order"`
	Hidden []string `json:"hidden"`
}

func validDashboard(d dashboard) bool {
	return validKeys(d.Order) && validKeys(d.Hidden)
}

// ValidKey reports whether a workspace identifier survives a JSON round trip.
func ValidKey(name string) bool {
	return len(name) <= 256 && utf8.ValidString(name) && strings.TrimSpace(name) != "" &&
		strings.IndexFunc(name, unicode.IsControl) == -1
}

func validKeys(keys []string) bool {
	if len(keys) > 100 {
		return false
	}
	seen := map[string]bool{}
	for _, k := range keys {
		if !ValidKey(k) || seen[k] {
			return false
		}
		seen[k] = true
	}
	return true
}
