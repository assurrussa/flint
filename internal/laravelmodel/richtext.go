package laravelmodel

import (
	"bytes"
	"encoding/json"
	"errors"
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
	richTextBulletList   = "bulletList"
	richTextOrderedList  = "orderedList"
	richTextListItem     = "listItem"
	richTextText         = "text"
	richTextHardBreak    = "hardBreak"
	richTextMarks        = "marks"
	richTextImage        = "flintImage"
)

var errRichText = errors.New("invalid rich text document")

// richTextNode models a deliberately small Tiptap document. Text is plain data;
// this format never accepts HTML nodes, arbitrary attributes or link targets.
type richTextNode struct {
	Attrs   *richTextImageAttrs `json:"attrs,omitempty"`
	Type    string              `json:"type"`
	Text    string              `json:"text,omitempty"`
	Content []richTextNode      `json:"content,omitempty"`
	Marks   []richTextNode      `json:"marks,omitempty"`
}

type richTextImageAttrs struct {
	ID  string `json:"id"`
	Alt string `json:"alt,omitempty"`
}

func readRichTextImage(raw json.RawMessage) (*richTextImageAttrs, error) {
	var values map[string]json.RawMessage
	var attrs richTextImageAttrs
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, errRichText
	}
	for key, value := range values {
		switch key {
		case "id":
			if json.Unmarshal(value, &attrs.ID) != nil || !resource.ValidRichTextImageID(attrs.ID) {
				return nil, errRichText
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
	if shape.image {
		attrs, err := readRichTextImage(props["attrs"])
		if err != nil {
			return node, err
		}
		node.Attrs = attrs
	}
	if shape.text {
		if json.Unmarshal(props[richTextText], &node.Text) != nil || node.Text == "" {
			return node, errRichText
		}
		words.WriteString(node.Text)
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
	if shape.requireChildren && len(node.Content) == 0 {
		return node, errRichText
	}
	if node.Type == richTextParagraph || node.Type == richTextHeading || node.Type == richTextHardBreak {
		words.WriteByte(' ')
	}
	return node, nil
}

type richTextNodeShape struct{ text, content, marks, image, requireChildren bool }

func (shape richTextNodeShape) allows(key string) bool {
	return key == richTextText && shape.text || key == "content" && shape.content ||
		key == richTextMarks && shape.marks || key == "attrs" && shape.image
}

func richTextShape(parent, node string) (richTextNodeShape, bool) {
	switch {
	case parent == "root" && node == richTextDoc,
		parent == richTextDoc && (node == richTextBulletList || node == richTextOrderedList),
		(parent == richTextBulletList || parent == richTextOrderedList) && node == richTextListItem:
		return richTextNodeShape{content: true, requireChildren: true}, true
	case parent == richTextDoc && (node == richTextParagraph || node == richTextHeading),
		parent == richTextListItem && node == richTextParagraph:
		return richTextNodeShape{content: true}, true
	case parent == richTextDoc && node == richTextImage:
		return richTextNodeShape{image: true}, true
	case (parent == richTextParagraph || parent == richTextHeading) && node == richTextText:
		return richTextNodeShape{text: true, marks: true}, true
	case (parent == richTextParagraph || parent == richTextHeading) && node == richTextHardBreak:
		return richTextNodeShape{marks: true}, true
	case (parent == richTextText || parent == richTextHardBreak) && (node == "bold" || node == "italic"):
		return richTextNodeShape{}, true
	default:
		return richTextNodeShape{}, false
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
	if field.RichTextImages != nil && (field.Kind != resource.RichText || !field.Read || !field.Update) {
		return errors.New("rich text images require an editable rich text field")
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
	if err == nil && !imagesAllowed && len(richTextImageIDs(doc)) != 0 {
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
	return string(canonical), nonblank || len(richTextImageIDs(doc)) != 0, nil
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
