package adminauth

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	texttemplate "text/template"
	"text/template/parse"
)

// A legacy host FS can contain a locale layout and separately parsed partials.
// Convert them at registration; no legacy engine or FS is needed to render or
// republish the resulting native Laravel views.
func readLegacyPartials(host fs.FS, dir, ext string) ([]string, error) {
	entries, err := fs.ReadDir(host, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sources []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "."+ext+".tmpl") {
			continue
		}
		b, err := fs.ReadFile(host, path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		sources = append(sources, string(b))
	}
	return sources, nil
}

func legacyViewSource(partials []string, body string, layout []byte, ext string) (string, error) {
	if len(partials) == 0 && layout == nil {
		return body, nil
	}
	root := "base-" + ext
	base := texttemplate.New(root)
	for _, source := range partials {
		if _, err := base.Parse(source); err != nil {
			return "", err
		}
	}
	message, err := legacyUnit(base, body, "message/")
	if err != nil {
		return "", err
	}
	call := strconv.Quote("message/" + root)
	if layout == nil {
		return message + "{{template " + call + " .}}", nil
	}
	wrapper, err := legacyUnit(base, string(layout), "layout/")
	if err != nil {
		return "", err
	}
	// Native render returns template.HTML for HTML and a string for text.
	return message + wrapper + "{{template " + strconv.Quote("layout/"+root) + " (.WithRenderedBody (render " + call + " .))}}", nil
}

// Body and layout used to receive separate clones: redefining a shared block
// in the body must not replace that block in the layout. Produce one native
// view with two disjoint sets of named blocks, retaining Parse's override order.
func legacyUnit(base *texttemplate.Template, source, prefix string) (string, error) {
	unit, err := base.Clone()
	if err != nil {
		return "", err
	}
	if _, err = unit.Parse(source); err != nil {
		return "", err
	}
	defs := unit.Templates()
	slices.SortFunc(defs, func(a, b *texttemplate.Template) int { return strings.Compare(a.Name(), b.Name()) })
	var out strings.Builder
	for _, def := range defs {
		if def.Tree == nil || def.Root == nil {
			continue
		}
		// Clone shares parse trees. Rename only a private copy, never the
		// originals used by the next locale, body or layout.
		root := def.Tree.Copy().Root
		if err := qualifyMailReferences(root, unit, prefix); err != nil {
			return "", err
		}
		_, _ = out.WriteString("{{define " + strconv.Quote(prefix+def.Name()) + "}}" + root.String() + "{{end}}")
	}
	return out.String(), nil
}

func qualifyMailReferences(list *parse.ListNode, unit *texttemplate.Template, prefix string) error {
	if list == nil {
		return nil
	}
	for _, node := range list.Nodes {
		var branch *parse.BranchNode
		switch n := node.(type) {
		case *parse.TemplateNode:
			if target := unit.Lookup(n.Name); target == nil || target.Tree == nil {
				return fmt.Errorf("undefined mail template %q", n.Name)
			}
			n.Name = prefix + n.Name
		case *parse.IfNode:
			branch = &n.BranchNode
		case *parse.RangeNode:
			branch = &n.BranchNode
		case *parse.WithNode:
			branch = &n.BranchNode
		}
		if branch != nil {
			if err := qualifyMailReferences(branch.List, unit, prefix); err != nil {
				return err
			}
			if err := qualifyMailReferences(branch.ElseList, unit, prefix); err != nil {
				return err
			}
		}
	}
	return nil
}
