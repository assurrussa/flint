package laravelmodel //nolint:testpackage // Internal transport contract.

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestRichTextTableCodeAndLegacyRoundTrip(t *testing.T) {
	t.Parallel()
	const document = `{"type":"doc","content":[
	  {"type":"heading","content":[{"type":"text","text":"Notes"}]},
	  {"type":"table","content":[
	    {"type":"tableRow","content":[
	      {"type":"tableHeader","content":[{"type":"paragraph","content":[{"type":"text","text":"Item"}]}]},
	      {"type":"tableHeader","content":[{"type":"paragraph","content":[{"type":"text","text":"Size"}]}]}]},
	    {"type":"tableRow","content":[
	      {"type":"tableCell","content":[{"type":"paragraph","content":[
	        {"type":"text","text":"Lamp","marks":[{"type":"bold"}]}]}]},
	      {"type":"tableCell","content":[{"type":"paragraph","content":[{"type":"text","text":"Small"}]}]}]}]},
	  {"type":"codeBlock","content":[{"type":"text","text":"  <example>\n\titem = 2\n\n"}]},
	  {"type":"paragraph","content":[{"type":"text","text":"End","marks":[{"type":"italic"}]}]},
	  {"type":"flintImage","attrs":{"id":"old-image"}}
	]}`
	doc, _, err := decodeRichText(document)
	if err != nil {
		t.Fatal(err)
	}
	const wantCode = "  <example>\n\titem = 2\n\n"
	if got := doc.Content[2].Content[0].Text; got != wantCode {
		t.Fatalf("code whitespace changed: %q", got)
	}
	canonical, present, err := canonicalRichText(document)
	if err != nil || !present || strings.Contains(canonical, "<example>") {
		t.Fatalf("document not saved as inert JSON: %q (%v)", canonical, err)
	}
	if got := richTextSummary(canonical); got != "Notes Item Size Lamp Small <example> item = 2 End" {
		t.Fatalf("summary text: %q", got)
	}
	if restored, _, err := decodeRichText(canonical); err != nil || !reflect.DeepEqual(restored, doc) {
		t.Fatalf("structured round trip changed content: %s (%v)", canonical, err)
	}
}

func TestRichTextTableCodeRejections(t *testing.T) {
	const emptyParagraph = `{"type":"paragraph"}`
	cell := articleTestNode("tableCell", emptyParagraph)
	header := articleTestNode("tableHeader", emptyParagraph)
	cellRow := articleTestNode("tableRow", cell)
	headerRow := articleTestNode("tableRow", header)
	for name, node := range map[string]string{
		"empty table":      articleTestNode("table"),
		"row without cell": articleTestNode("table", articleTestNode("tableRow")),
		"cell without p":   articleTestNode("table", articleTestNode("tableRow", articleTestNode("tableCell"))),
		"ragged rows":      articleTestNode("table", cellRow, articleTestNode("tableRow", cell, cell)),
		"later header":     articleTestNode("table", cellRow, headerRow),
		"mixed row":        articleTestNode("table", articleTestNode("tableRow", header, cell)),
		"over document budget": articleTestNode("table", articleTestNode("tableRow",
			strings.Repeat(cell+",", richTextMaxNodes/2)+cell)),
		"spanning cell": articleTestNode("table", articleTestNode("tableRow",
			`{"type":"tableCell","attrs":{"colspan":2},"content":[`+emptyParagraph+`]}`)),
		"nested table": articleTestNode("table", articleTestNode("tableRow",
			articleTestNode("tableCell", articleTestNode("table", cellRow)))),
		"code attrs":  `{"type":"codeBlock","attrs":{"language":"go"}}`,
		"code markup": articleTestNode("codeBlock", emptyParagraph),
		"code marked": articleTestNode("codeBlock", `{"type":"text","text":"x","marks":[{"type":"bold"}]}`),
		"code nested": articleTestNode("paragraph", articleTestNode("codeBlock")),
		"orphan row":  cellRow,
		"orphan cell": cell,
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := canonicalRichText(articleTestNode("doc", node)); err == nil {
				t.Fatal("invalid rich text accepted")
			}
		})
	}
}

func TestRichTextArticleTableColumnCounts(t *testing.T) {
	header := articleTestNode("tableHeader", articleTestNode("paragraph", `{"type":"text","text":"Cell"}`))
	for _, count := range []int{1, 2, 7, 50, 51} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			node := articleTestNode("table", articleTestNode("tableRow", strings.Repeat(header+",", count-1)+header))
			value, present, err := canonicalRichText(articleTestNode("doc", node))
			if err != nil || !present {
				t.Fatalf("valid table rejected: present=%t, %v", present, err)
			}
			doc, _, err := decodeRichText(value)
			if err != nil || len(doc.Content[0].Content[0].Content) != count {
				t.Fatalf("table width changed: %v", err)
			}
		})
	}
}

func TestRichTextArticleEmptyTableAndCodeRemainBlank(t *testing.T) {
	t.Parallel()
	cell := articleTestNode("tableCell", `{"type":"paragraph"}`)
	node := articleTestNode("table", articleTestNode("tableRow", strings.Repeat(cell+",", 49)+cell))
	for _, value := range []string{
		node,
		articleTestNode("codeBlock"),
		articleTestNode("codeBlock", `{"type":"text","text":" \n\t\u200b"}`),
	} {
		doc := articleTestNode("doc", value)
		if _, present, err := canonicalRichText(doc); err != nil || present {
			t.Fatalf("valid blank article content should not satisfy required: %v (%v)", present, err)
		}
	}
}

func articleTestNode(kind string, children ...string) string {
	return `{"type":"` + kind + `","content":[` + strings.Join(children, ",") + `]}`
}
