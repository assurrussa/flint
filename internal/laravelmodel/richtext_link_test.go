//nolint:testpackage // Tests internal canonicalRichText link validation rules directly.
package laravelmodel

import "testing"

func richTextLinkDoc(markJSON string) string {
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"X","marks":[` + markJSON + `]}]}]}`
}

func TestRichTextLinkMarkValidation(t *testing.T) {
	t.Parallel()

	allowed := []string{
		richTextLinkDoc(`{"type":"link","attrs":{"href":"https://example.com/docs"}}`),
		richTextLinkDoc(`{"type":"link","attrs":{"href":"mailto:team@example.com"}}`),
		richTextLinkDoc(`{"type":"link","attrs":{"href":"/admin/posts/1#comments"}}`),
		richTextLinkDoc(`{"type":"bold"},{"type":"link","attrs":{"href":"https://example.com"}}`),
	}
	for _, raw := range allowed {
		if _, _, err := canonicalRichText(raw); err != nil {
			t.Errorf("expected valid rich text link %s, got %v", raw, err)
		}
	}

	rejected := []string{
		richTextLinkDoc(`{"type":"link","attrs":{"href":"javascript:alert(1)"}}`),
		richTextLinkDoc(`{"type":"link","attrs":{"href":"data:text/html,<script>"}}`),
		richTextLinkDoc(`{"type":"link","attrs":{"href":"http://example.com"}}`),
		richTextLinkDoc(`{"type":"link","attrs":{"href":"//evil.example"}}`),
		richTextLinkDoc(`{"type":"link","attrs":{"href":"/a\\b"}}`),
		richTextLinkDoc(`{"type":"link","attrs":{"href":"https://user:pass@example.com"}}`),
		richTextLinkDoc(`{"type":"link","attrs":{"href":"mailto:a@b.com?subject=hi"}}`),
		richTextLinkDoc(`{"type":"link","attrs":{"href":"https://example.com","target":"_blank"}}`),
		richTextLinkDoc(`{"type":"link"}`),
		`{"type":"doc","content":[{"type":"codeBlock","content":[` +
			`{"type":"text","text":"code","marks":[{"type":"link","attrs":{"href":"https://example.com"}}]}]}]}`,
	}
	for _, raw := range rejected {
		if _, _, err := canonicalRichText(raw); err == nil {
			t.Errorf("expected rejected rich text link %s", raw)
		}
	}
}
