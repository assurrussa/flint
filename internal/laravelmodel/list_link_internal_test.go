package laravelmodel

import "testing"

func TestListLinkPathRequiresSiteRelativeTarget(t *testing.T) {
	t.Parallel()
	for _, input := range []string{
		"", "https://example.test/records", "//example.test/path", "/%2Fexample.test",
		`/\example.test`, "javascript:alert(1)", "/a\tb",
	} {
		if got := listLinkPath(input); got != "" {
			t.Errorf("link %q unexpectedly accepted as %q", input, got)
		}
	}
	const view = "/office/demo-messages/36/view?source=files"
	if got := listLinkPath(view); got != view {
		t.Errorf("local view lost: %q", got)
	}
}

func TestExternalFieldURLRequiresHTTPSWithoutCredentials(t *testing.T) {
	t.Parallel()
	for _, input := range []string{
		"", "/office/records", "//example.test/path", "http://example.test", "https:/example.test",
		"https:///example.test", "https://:443/path", "https://@example.test", "https://alice@example.test",
		"https://alice:secret@example.test", "https://%61lice@example.test",
		"javascript:alert(1)", "https://example.test/a\r\nb", " https://example.test",
		`https://example.test\elsewhere.test`, "https://example.test:invalid/path",
		"https://example.test:/path", "https://example.test:65536/path",
	} {
		if got := externalLinkURL(input); got != "" {
			t.Errorf("external link %q unexpectedly accepted as %q", input, got)
		}
	}
	const website = "https://example.test:65535/services?source=flint#hours"
	if got := externalLinkURL(website); got != website {
		t.Errorf("HTTPS destination lost: %q", got)
	}
}
