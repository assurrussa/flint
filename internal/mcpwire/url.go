package mcpwire

import (
	"net/url"
	"strconv"
	"strings"
)

// ValidAuthority checks configured MCP endpoints and the panel review origin.
// URL parsing alone permits an empty port and numbers outside the TCP range.
func ValidAuthority(u *url.URL) bool {
	if u.Hostname() == "" || u.User != nil || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		return err == nil && n != 0
	}
	return true
}
