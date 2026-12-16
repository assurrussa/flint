package fields

import "github.com/assurrussa/flint/resource"

// Gallery declares an ordered media gallery field backed by an existing host attachment resource.
// Saved attachments are managed on edit forms using the attachment resource's private disk and policies.
func Gallery(key, label string, cfg resource.GalleryUpload, options ...Option) resource.Field {
	if cfg.SortColumn == "" {
		cfg.SortColumn = "sort_order"
	}
	if cfg.MaxItems == 0 {
		cfg.MaxItems = 20
	}
	cfg.AllowCover = cfg.CoverColumn != ""
	cloned := cfg
	field := resource.Field{
		Key:         key,
		Label:       label,
		Kind:        resource.Gallery,
		Read:        true,
		HideOnIndex: true,
		Gallery:     &cloned,
	}
	for _, option := range options {
		if option != nil {
			option(&field)
		}
	}
	// Galleries attach to saved records only; Create is never enabled on unsaved parent forms.
	field.Create = false
	field.HideOnIndex = true
	return field
}
