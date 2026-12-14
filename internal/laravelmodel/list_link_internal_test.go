package laravelmodel

import "testing"

func TestListLinkPathRequiresSiteRelativeTarget(t *testing.T) {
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
