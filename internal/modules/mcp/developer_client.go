package mcp

import (
	"context"
	"slices"

	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// DeveloperClientContract lists supported IDs in the active bundle.
// Pages are build capabilities, not routes or staff permissions.
type DeveloperClientContract struct {
	Client          panelweb.Client `json:"client"`
	Contract        int             `json:"contract"`
	HTMLEditor      bool            `json:"htmlEditor"`
	Pages           []string        `json:"pages"`
	FieldComponents []string        `json:"fieldComponents"`
	SlotComponents  []string        `json:"slotComponents"`
}

type BundleManifest struct {
	Client                                           panelweb.Client
	Contract                                         int
	HTMLEditor                                       bool
	Pages, Slots, Components, StockPages, StockSlots []string
}

type developerBundle struct {
	standard   DeveloperClientContract
	components []string
	slots      []string
}

// Intersect with the stock manifest. Unknown pages and arbitrary slot names
// may identify an unrelated module, even in an otherwise valid custom bundle.
func compileDeveloperBundle(b BundleManifest) *developerBundle {
	standard := DeveloperClientContract{
		Client: b.Client, Contract: b.Contract, HTMLEditor: b.HTMLEditor,
		Pages: intersectFields(b.StockPages, b.Pages), SlotComponents: intersectFields(b.StockSlots, b.Slots),
	}
	slices.Sort(standard.Pages)
	return &developerBundle{standard: standard, components: slices.Clone(b.Components), slots: slices.Clone(b.Slots)}
}

// ClientContract grants only stock capabilities and extensions attached to
// currently visible fields and record previews. No asset files are opened here.
func (s *DeveloperSession) ClientContract(ctx context.Context) (DeveloperClientContract, error) {
	return developerResult(ctx, s, func(v *developerView) (DeveloperClientContract, error) {
		if !v.client {
			return DeveloperClientContract{}, resource.ErrNotFound
		}
		service := s.service
		b := service.client
		out := b.standard
		out.Pages = append([]string{}, out.Pages...)
		out.SlotComponents = append([]string{}, out.SlotComponents...)
		out.FieldComponents = []string{}
		for key := range v.resources {
			id := "flint.resource." + key + ".detail"
			if slices.Contains(b.slots, id) && v.allows(key) {
				out.SlotComponents = append(out.SlotComponents, id)
			}
			if len(b.components) != 0 {
				fields := service.plans[key].Describe(v.allows, true).FieldComponents()
				out.FieldComponents = append(out.FieldComponents, intersectFields(fields, b.components)...)
			}
		}
		slices.Sort(out.SlotComponents)
		slices.Sort(out.FieldComponents)
		out.FieldComponents = slices.Compact(out.FieldComponents)
		return out, nil
	})
}
