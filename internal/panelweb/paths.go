package panelweb

import (
	"net/url"
	"strings"
)

func LocalURL(value string) bool {
	parsed, err := url.Parse(value)

	return err == nil && parsed.Host == "" && strings.HasPrefix(value, "/") &&
		!strings.HasPrefix(value, "//") && !strings.Contains(value, "\\")
}
