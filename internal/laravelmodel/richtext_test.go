package laravelmodel //nolint:testpackage // Internal transport contract.

import (
	"strings"
	"testing"

	"github.com/assurrussa/flint/resource"
)

func TestRichTextDocumentAndSummary(t *testing.T) {
	t.Parallel()
	const document = `{
	  "type":"doc","content":[
	    {"type":"paragraph","content":[{"type":"text","text":"Hello","marks":[{"type":"bold"}]},
	      {"type":"text","text":" world <video>"}]},
	    {"type":"paragraph","content":[{"type":"text","text":"Another"}, {"type":"hardBreak"},
	      {"type":"text","text":"line","marks":[{"type":"italic"}]}]}
	  ]}`
	canonical, nonblank, err := canonicalRichText(document)
	if err != nil || !nonblank || strings.Contains(canonical, "<video>") {
		t.Fatalf("canonical = %q, nonblank = %v, error = %v", canonical, nonblank, err)
	}
	if got := richTextSummary(canonical); got != "Hello world <video> Another line" {
		t.Fatalf("summary = %q", got)
	}
	if got := richTextSummary(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` +
		strings.Repeat("世", 140) + `"}]}]}`); got != strings.Repeat("世", 120)+"…" {
		t.Fatalf("summary was not rune-limited: %q", got)
	}
}

func TestRichTextHeadingAndFlatLists(t *testing.T) {
	t.Parallel()
	const document = `{"type":"doc","content":[
	  {"type":"heading","content":[{"type":"text","text":"Preparation"}]},
	  {"type":"bulletList","content":[{"type":"listItem","content":[
	    {"type":"paragraph","content":[{"type":"text","text":"Bring water"}]}]}]},
	  {"type":"orderedList","content":[{"type":"listItem","content":[
	    {"type":"paragraph","content":[{"type":"text","text":"Start walking","marks":[{"type":"bold"}]}]}]}]}
	]}`
	canonical, nonblank, err := canonicalRichText(document)
	if err != nil || !nonblank || richTextSummary(canonical) != "Preparation Bring water Start walking" {
		t.Fatalf("structured text was not preserved: %q (%v)", canonical, err)
	}
}

func TestRichTextRejectsUnknownOrOversizedDocuments(t *testing.T) {
	for name, invalid := range map[string]string{
		"HTML string":          `"<img src=x onerror=alert(1)>"`,
		"broken":               `{"type":"doc"`,
		"wrong casing":         `{"TYPE":"doc","content":[{"type":"paragraph"}]}`,
		"missing paragraphs":   `{"type":"doc","content":[]}`,
		"unexpected attribute": `{"type":"doc","content":[{"type":"paragraph","attrs":{"onclick":"x"}}]}`,
		"nested paragraph":     `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"paragraph"}]}]}`,
		"remote node":          `{"type":"doc","content":[{"type":"image","attrs":{"src":"https://example.test/"}}]}`,
		"remote mark": `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"hello",
		  "marks":[{"type":"link","attrs":{"href":"javascript:alert(1)"}}]}]}]}`,
		"empty quote": `{"type":"doc","content":[{"type":"blockquote"}]}`,
		"quote attrs": `{"type":"doc","content":[{"type":"blockquote",
		  "attrs":{"class":"custom"},"content":[{"type":"paragraph"}]}]}`,
		"nested quote": `{"type":"doc","content":[{"type":"blockquote",
		  "content":[{"type":"blockquote","content":[{"type":"paragraph"}]}]}]}`,
		"image in quote": `{"type":"doc","content":[{"type":"blockquote",
		  "content":[{"type":"flintImage","attrs":{"id":"private"}}]}]}`,
		"heading extra attrs":   `{"type":"doc","content":[{"type":"heading","attrs":{"level":4,"class":"custom"}}]}`,
		"heading below range":   `{"type":"doc","content":[{"type":"heading","attrs":{"level":1}}]}`,
		"heading above range":   `{"type":"doc","content":[{"type":"heading","attrs":{"level":7}}]}`,
		"heading decimal":       `{"type":"doc","content":[{"type":"heading","attrs":{"level":3.5}}]}`,
		"heading string":        `{"type":"doc","content":[{"type":"heading","attrs":{"level":"3"}}]}`,
		"list missing items":    `{"type":"doc","content":[{"type":"orderedList","content":[]}]}`,
		"list direct paragraph": `{"type":"doc","content":[{"type":"bulletList","content":[{"type":"paragraph"}]}]}`,
		"nested list": `{"type":"doc","content":[{"type":"bulletList","content":[{"type":"listItem","content":[
		  {"type":"paragraph"},{"type":"orderedList","content":[{"type":"listItem","content":[{"type":"paragraph"}]}]}]}]}]}`,
		"null content":   `{"type":"doc","content":[{"type":"paragraph","content":null}]}`,
		"too many nodes": `{"type":"doc","content":[` + strings.Repeat(`{"type":"paragraph"},`, 1000) + `{"type":"paragraph"}]}`,
		"too large":      strings.Repeat("x", richTextMaxBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := canonicalRichText(invalid); err == nil || richTextSummary(invalid) != "" {
				t.Fatal("invalid formatted value accepted or rendered")
			}
		})
	}
}

func TestRichTextRequiredTreatsInvisibleContentAsEmpty(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		`{"type":"doc","content":[{"type":"paragraph"}]}`,
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"hardBreak"},
		  {"type":"text","text":" \u200b\u2060\t "}]}]}`,
	} {
		if _, nonblank, err := canonicalRichText(body); err != nil || nonblank {
			t.Fatalf("empty document considered filled: %v, %v", nonblank, err)
		}
	}
}

func TestRichTextMarksMatchEditorSchema(t *testing.T) {
	for _, node := range []string{`"type":"text","text":"word"`, `"type":"hardBreak"`} {
		for _, tc := range []struct {
			name  string
			marks string
			valid bool
		}{
			{"bold", `{"type":"bold"}`, true},
			{"italic", `{"type":"italic"}`, true},
			{"combined", `{"type":"bold"},{"type":"italic"}`, true},
			{"reverse order", `{"type":"italic"},{"type":"bold"}`, true},
			{"repeated bold", `{"type":"bold"},{"type":"bold"}`, false},
			{"repeated italic", `{"type":"italic"},{"type":"italic"}`, false},
			{"nonadjacent repeat", `{"type":"bold"},{"type":"italic"},{"type":"bold"}`, false},
		} {
			t.Run(node+"/"+tc.name, func(t *testing.T) {
				doc := `{"type":"doc","content":[{"type":"paragraph","content":[{` +
					node + `,"marks":[` + tc.marks + `]}]}]}`
				canonical, _, err := canonicalRichText(doc)
				if tc.valid {
					if err != nil || !strings.Contains(canonical, `"marks":[`+tc.marks+`]`) {
						t.Fatalf("valid marks not preserved: %q, %v", canonical, err)
					}
				} else if err == nil {
					t.Fatalf("invalid marks accepted: %s", canonical)
				}
			})
		}
	}
}

func TestRichTextImageIsOnlyAnIDWithPlainAlt(t *testing.T) {
	const document = `{"type":"doc","content":[{"type":"flintImage","attrs":{"id":"image-1","alt":"<b>coast</b>"}}]}`
	canonical, present, err := canonicalRichText(document)
	if err != nil || !present || strings.Contains(canonical, "<b>") || richTextSummary(canonical) != "" {
		t.Fatalf("image-only document should be valid and absent from the summary: %s (%v)", canonical, err)
	}
	for name, payload := range map[string]string{
		"url":      `{"id":"image-1","src":"/private/path"}`,
		"disk key": `{"id":"folder/image.png"}`,
		"null alt": `{"id":"image-1","alt":null}`,
		"no ID":    `{"alt":"view"}`,
		"control":  `{"id":"image-1","alt":"line\nline"}`,
	} {
		t.Run(name, func(t *testing.T) {
			node := `{"type":"doc","content":[{"type":"flintImage","attrs":` + payload + `}]}`
			if _, _, err := canonicalRichText(node); err == nil {
				t.Fatal("invalid image accepted")
			}
		})
	}
}

func TestRichTextVideoRequiresStableTypedAttachment(t *testing.T) {
	t.Parallel()
	const document = `{"type":"doc","content":[{"type":"flintVideo","attrs":{"id":"attachment-13","alt":"A clip"}}]}`
	canonical, present, err := canonicalRichText(document)
	if err != nil || !present || richTextSummary(canonical) != "" {
		t.Fatalf("video-only document should be valid and absent from the summary: %q (%v)", canonical, err)
	}
	doc, _, err := decodeRichText(canonical)
	if err != nil {
		t.Fatal(err)
	}
	refs := richTextMediaRefs(doc)
	image := resource.RichTextImage{ID: "attachment-13", Label: "A photo", Disk: "local", Key: "image.png"}
	if !validRichTextImage(image) || allowedRichTextMedia(refs, []resource.RichTextImage{image}) {
		t.Fatal("a video node accepted an image reference")
	}
	video := resource.RichTextImage{
		ID: image.ID, Label: "A clip", Disk: "local", Key: "videos/clip.mp4", Kind: resource.RichTextVideo,
	}
	if !validRichTextImage(video) || !allowedRichTextMedia(refs, []resource.RichTextImage{video}) {
		t.Fatal("a valid video reference was denied")
	}
	video.ID = "other-record-video"
	if allowedRichTextMedia(refs, []resource.RichTextImage{video}) {
		t.Fatal("a video outside the permitted choices was accepted")
	}
	injected := strings.Replace(document, `"alt":"A clip"`, `"src":"https://elsewhere.example/video.mp4"`, 1)
	if _, _, err := canonicalRichText(injected); err == nil {
		t.Fatal("video accepted an arbitrary source URL")
	}
}

func TestRichTextArticleDocumentCanonicalizesHeadingsAndQuotes(t *testing.T) {
	t.Parallel()
	const document = `{"type":"doc","content":[
	  {"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Section"}]},
	  {"type":"heading","attrs":{"level":3},"content":[{"type":"text","text":"Subsection"}]},
	  {"type":"heading","attrs":{"level":4},"content":[{"type":"text","text":"Detail"}]},
	  {"type":"heading","attrs":{"level":5},"content":[{"type":"text","text":"Item"}]},
	  {"type":"heading","attrs":{"level":6},"content":[{"type":"text","text":"Note"}]},
	  {"type":"blockquote","content":[{"type":"paragraph","content":[{"type":"text","text":"Quoted"}]}]}
	]}`
	canonical, present, err := canonicalRichText(document)
	if err != nil || !present || strings.Contains(canonical, `"level":2`) || !strings.Contains(canonical, `"level":4`) ||
		richTextSummary(canonical) != "Section Subsection Detail Item Note Quoted" {
		t.Fatalf("article document was not preserved: %q (%v)", canonical, err)
	}
	doc, _, err := decodeRichText(canonical)
	if err != nil || len(richTextMediaRefs(doc)) != 0 {
		t.Fatalf("a heading must not be treated as media: %v", err)
	}
	for i, level := range []int{2, 3, 4, 5, 6} {
		node := doc.Content[i]
		got := 2 // Legacy and canonical H2 both omit attrs.
		if node.Attrs != nil {
			got = node.Attrs.Level
		}
		if node.Type != richTextHeading || got != level {
			t.Fatalf("heading %d was not preserved: %+v", level, node)
		}
	}
}

func TestRichTextVideoVariantIsFixedPerPlacement(t *testing.T) {
	t.Parallel()
	video := `{"type":"doc","content":[{"type":"flintVideo","attrs":{"id":"attachment-1","variant":"compressed"}}]}`
	normalized, _, err := canonicalRichText(video)
	if err != nil || !strings.Contains(normalized, `"variant":"compressed"`) {
		t.Fatalf("compressed variant lost: %s (%v)", normalized, err)
	}
	original := strings.Replace(video, "compressed", "original", 1)
	normalized, _, err = canonicalRichText(original)
	if err != nil || strings.Contains(normalized, "variant") {
		t.Fatalf("original did not use legacy representation: %s (%v)", normalized, err)
	}
	for _, invalid := range []string{
		strings.Replace(video, "flintVideo", "flintImage", 1), strings.Replace(video, "compressed", "pending", 1),
	} {
		if _, _, err := canonicalRichText(invalid); err == nil {
			t.Fatal("invalid variant accepted")
		}
	}
}
