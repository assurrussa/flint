package laravelmodel

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/mail"
	"net/url"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/assurrussa/flint/resource"
)

const (
	richTextMaxBytes     = 32 * 1024
	richTextMaxNodes     = 1000
	richTextSummaryRunes = 120
	richTextDoc          = "doc"
	richTextParagraph    = "paragraph"
	richTextHeading      = "heading"
	richTextBlockquote   = "blockquote"
	richTextBulletList   = "bulletList"
	richTextOrderedList  = "orderedList"
	richTextListItem     = "listItem"
	richTextText         = "text"
	richTextHardBreak    = "hardBreak"
	richTextMarks        = "marks"
	richTextLink         = "link"
	richTextLinkMaxBytes = 2048
	richTextImage        = "flintImage"
	richTextVideo        = "flintVideo"
)

var errRichText = errors.New("invalid rich text document")

// richTextNode models a deliberately small Tiptap document. Text is plain data;
// this format never accepts HTML nodes or arbitrary attributes; links are
// restricted to validated https://, mailto:, and local / paths.
type richTextNode struct {
	Attrs   *richTextAttrs `json:"attrs,omitempty"`
	Type    string         `json:"type"`
	Text    string         `json:"text,omitempty"`
	Content []richTextNode `json:"content,omitempty"`
	Marks   []richTextNode `json:"marks,omitempty"`
}

type richTextAttrs struct {
	Level   int    `json:"level,omitempty"`
	ID      string `json:"id,omitempty"`
	Alt     string `json:"alt,omitempty"`
	Variant string `json:"variant,omitempty"`
	Href    string `json:"href,omitempty"`
}

func validRichTextLinkHref(raw string) bool {
	if raw == "" || len(raw) > richTextLinkMaxBytes || !utf8.ValidString(raw) {
		return false
	}
	if strings.TrimSpace(raw) != raw || strings.ContainsFunc(raw, unicode.IsControl) {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		return !strings.HasPrefix(raw, "//") && !strings.ContainsRune(raw, '\\')
	}
	if strings.HasPrefix(strings.ToLower(raw), "mailto:") {
		addr := raw[len("mailto:"):]
		if addr == "" || strings.ContainsAny(addr, "?# \t\r\n") {
			return false
		}
		parsed, err := mail.ParseAddress(addr)
		return err == nil && parsed.Address == addr
	}
	if strings.HasPrefix(strings.ToLower(raw), "https://") {
		if strings.ContainsRune(raw, '\\') || strings.ContainsAny(raw, " \t\r\n") {
			return false
		}
		u, err := url.Parse(raw)
		return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.HasSuffix(u.Host, ":")
	}
	return false
}

func readRichTextLink(raw json.RawMessage) (*richTextAttrs, error) {
	if len(raw) == 0 {
		return nil, errRichText
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil || len(values) != 1 {
		return nil, errRichText
	}
	hrefRaw, ok := values["href"]
	if !ok {
		return nil, errRichText
	}
	var href string
	if err := json.Unmarshal(hrefRaw, &href); err != nil || !validRichTextLinkHref(href) {
		return nil, errRichText
	}
	return &richTextAttrs{Href: href}, nil
}

func readRichTextImage(raw json.RawMessage, video bool) (*richTextAttrs, error) {
	var values map[string]json.RawMessage
	var attrs richTextAttrs
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, errRichText
	}
	for key, value := range values {
		switch key {
		case "id":
			if json.Unmarshal(value, &attrs.ID) != nil || !resource.ValidRichTextImageID(attrs.ID) {
				return nil, errRichText
			}
		case "variant":
			if !video || json.Unmarshal(value, &attrs.Variant) != nil ||
				(attrs.Variant != "original" && attrs.Variant != "primary" && attrs.Variant != "compressed") {
				return nil, errRichText
			}
			if attrs.Variant == "original" {
				attrs.Variant = ""
			}
		case "alt":
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) ||
				json.Unmarshal(value, &attrs.Alt) != nil || utf8.RuneCountInString(attrs.Alt) > 160 ||
				strings.ContainsFunc(attrs.Alt, unicode.IsControl) {
				return nil, errRichText
			}
		default:
			return nil, errRichText
		}
	}
	if attrs.ID == "" {
		return nil, errRichText
	}
	return &attrs, nil
}

func readRichTextHeading(raw json.RawMessage) (int, error) {
	if len(raw) == 0 {
		return 2, nil // Preexisting headings are H2.
	}
	var values map[string]json.RawMessage
	var level int
	if json.Unmarshal(raw, &values) != nil || len(values) != 1 ||
		json.Unmarshal(values["level"], &level) != nil || level < 2 || level > 6 {
		return 0, errRichText
	}
	return level, nil
}

func decodeRichText(raw string) (richTextNode, string, error) {
	if len(raw) > richTextMaxBytes || !utf8.ValidString(raw) {
		return richTextNode{}, "", errRichText
	}
	remaining := richTextMaxNodes
	var words strings.Builder
	doc, err := readRichTextNode(json.RawMessage(raw), "root", &remaining, &words)
	if err != nil {
		return richTextNode{}, "", err
	}
	return doc, strings.Join(strings.Fields(words.String()), " "), nil
}

func readRichTextNode(raw json.RawMessage, parent string, remaining *int, words *strings.Builder) (richTextNode, error) {
	if *remaining <= 0 {
		return richTextNode{}, errRichText
	}
	*remaining--
	var node richTextNode
	var props map[string]json.RawMessage
	if err := json.Unmarshal(raw, &props); err != nil || json.Unmarshal(props["type"], &node.Type) != nil {
		return node, errRichText
	}
	shape, ok := richTextShape(parent, node.Type)
	if !ok {
		return node, errRichText
	}
	for key := range props {
		if key != "type" && !shape.allows(key) {
			return node, errRichText
		}
	}
	if err := shape.readAttrs(&node, props["attrs"]); err != nil {
		return node, err
	}
	if shape.text {
		if json.Unmarshal(props[richTextText], &node.Text) != nil || node.Text == "" {
			return node, errRichText
		}
		_, _ = words.WriteString(node.Text)
	}
	for _, spec := range []struct {
		key   string
		nodes *[]richTextNode
	}{
		{key: "content", nodes: &node.Content},
		{key: richTextMarks, nodes: &node.Marks},
	} {
		if value, exists := props[spec.key]; exists {
			children, err := readRichTextChildren(value, node.Type, remaining, words)
			if err != nil {
				return node, err
			}
			if spec.key == richTextMarks && repeatedRichTextMark(children) {
				return node, errRichText
			}
			*spec.nodes = children
		}
	}
	if !shape.validContent(node) {
		return node, errRichText
	}
	switch node.Type {
	case richTextParagraph, richTextHeading, richTextHardBreak, richTextCodeBlock:
		_ = words.WriteByte(' ')
	}
	return node, nil
}

type richTextNodeShape struct{ text, content, marks, image, heading, link, requireChildren bool }

func (shape richTextNodeShape) validContent(node richTextNode) bool {
	if shape.requireChildren && len(node.Content) == 0 {
		return false
	}
	return node.Type != richTextTable || validRichTextTable(node.Content)
}

func (shape richTextNodeShape) readAttrs(node *richTextNode, raw json.RawMessage) error {
	switch {
	case shape.image:
		attrs, err := readRichTextImage(raw, node.Type == richTextVideo)
		node.Attrs = attrs
		return err
	case shape.heading:
		level, err := readRichTextHeading(raw)
		if err == nil && level != 2 {
			node.Attrs = &richTextAttrs{Level: level}
		}
		return err
	case shape.link:
		attrs, err := readRichTextLink(raw)
		node.Attrs = attrs
		return err
	default:
		return nil
	}
}

func (shape richTextNodeShape) allows(key string) bool {
	return key == richTextText && shape.text || key == "content" && shape.content ||
		key == richTextMarks && shape.marks || key == "attrs" && (shape.image || shape.heading || shape.link)
}

func richTextShape(parent, node string) (richTextNodeShape, bool) {
	switch {
	case parent == "root" && node == richTextDoc,
		parent == richTextDoc && (node == richTextBulletList || node == richTextOrderedList || node == richTextBlockquote),
		(parent == richTextBulletList || parent == richTextOrderedList) && node == richTextListItem:
		return richTextNodeShape{content: true, requireChildren: true}, true
	case parent == richTextDoc && node == richTextHeading:
		return richTextNodeShape{content: true, heading: true}, true
	case (parent == richTextDoc || parent == richTextListItem || parent == richTextBlockquote) && node == richTextParagraph:
		return richTextNodeShape{content: true}, true
	case parent == richTextDoc && (node == richTextImage || node == richTextVideo):
		return richTextNodeShape{image: true}, true
	case (parent == richTextParagraph || parent == richTextHeading) && node == richTextText:
		return richTextNodeShape{text: true, marks: true}, true
	case (parent == richTextParagraph || parent == richTextHeading) && node == richTextHardBreak:
		return richTextNodeShape{marks: true}, true
	case (parent == richTextText || parent == richTextHardBreak) && (node == "bold" || node == "italic"):
		return richTextNodeShape{}, true
	case (parent == richTextText || parent == richTextHardBreak) && node == richTextLink:
		return richTextNodeShape{link: true}, true
	default:
		return richTextArticleShape(parent, node)
	}
}

func readRichTextChildren(
	value json.RawMessage, parent string, remaining *int, words *strings.Builder,
) ([]richTextNode, error) {
	var raw []json.RawMessage
	if bytes.Equal(bytes.TrimSpace(value), []byte("null")) || json.Unmarshal(value, &raw) != nil {
		return nil, errRichText
	}
	children := make([]richTextNode, 0, len(raw))
	for _, data := range raw {
		node, err := readRichTextNode(data, parent, remaining, words)
		if err != nil {
			return nil, err
		}
		children = append(children, node)
	}
	return children, nil
}

// The editor schema treats marks on an inline node as a set.
func repeatedRichTextMark(marks []richTextNode) bool {
	seen := make(map[string]struct{}, len(marks))
	for _, mark := range marks {
		if _, duplicate := seen[mark.Type]; duplicate {
			return true
		}
		seen[mark.Type] = struct{}{}
	}
	return false
}

func validateRichTextField(field resource.Field) error {
	if field.RichTextMedia != nil && field.RichTextImages == nil {
		return errors.New("rich text media lookup requires a picker source")
	}
	if (field.RichTextImages != nil || field.RichTextUpload != nil) &&
		(field.Kind != resource.RichText || !field.Read || !field.Update) {
		return errors.New("rich text images require an editable rich text field")
	}
	if field.RichTextPreset != "" && (field.Kind != resource.RichText ||
		(field.RichTextPreset != resource.RichTextCompact && field.RichTextPreset != resource.RichTextArticle)) {
		return errors.New("unknown rich text toolbar preset or field kind")
	}
	if field.Kind != resource.RichText {
		return nil
	}
	if field.Filter || field.Sortable || field.Searchable || field.Upload != nil || field.Component != "" ||
		field.Display != "" || field.ListText != nil || len(field.Options) > 0 {
		return errors.New("rich text has its own editor and summary; use a separate text field for search, filters or sorting")
	}
	return nil
}

func normalizeRichTextValue(value reflect.Value, required, imagesAllowed bool) fieldProblem {
	target := reflect.Indirect(value)
	if !target.IsValid() {
		return fieldProblem{}
	}
	doc, summary, err := decodeRichText(target.String())
	if err == nil && !imagesAllowed && len(richTextMediaRefs(doc)) != 0 {
		err = errRichText
	}
	canonical, nonblank, err := encodeRichText(doc, summary, err)
	if err != nil {
		return fieldProblem{code: "invalid_richtext", message: "Enter valid formatted text (up to 32 KB)."}
	}
	if required && !nonblank {
		return requiredFieldProblem()
	}
	target.SetString(canonical)
	return fieldProblem{}
}

func canonicalRichText(raw string) (string, bool, error) {
	doc, summary, err := decodeRichText(raw)
	return encodeRichText(doc, summary, err)
}

func encodeRichText(doc richTextNode, summary string, err error) (string, bool, error) {
	if err != nil {
		return "", false, err
	}
	canonical, err := json.Marshal(doc)
	if err != nil || len(canonical) > richTextMaxBytes {
		return "", false, errRichText
	}
	nonblank := strings.ContainsFunc(summary, func(r rune) bool {
		return !unicode.IsSpace(r) && !unicode.IsControl(r) && !unicode.In(r, unicode.Cf)
	})
	return string(canonical), nonblank || len(richTextMediaRefs(doc)) != 0, nil
}

func richTextSummary(raw string) string {
	_, summary, err := decodeRichText(raw)
	if err != nil {
		return ""
	}
	for offset, i := 0, 0; offset < len(summary); i++ {
		if i == richTextSummaryRunes {
			return summary[:offset] + "…"
		}
		_, size := utf8.DecodeRuneInString(summary[offset:])
		offset += size
	}
	return summary
}
