# Rich text and HTML

Choose the editor that matches the stored content. Use
[`fields.RichText`](#formatted-text) for a structured article with
headings, tables or attachments. Use [`fields.HTML`](#html-source-and-visual-editing)
for a string that must remain editable as HTML source. Switching field
types requires an explicit conversion of existing data.

## Formatted text

`fields.RichText("body", "Message", fields.Editable(), fields.Required())`
binds the form editor to a Laravel model's `string` (or nullable `*string`)
column. Use a text column. The field stores a Tiptap JSON document, not HTML.
The compact toolbar is the default: bold, italic, H2, flat bullet/numbered
lists and undo/redo. Use `fields.WithRichTextPreset(resource.RichTextArticle)`
for an H2–H6 heading selector, block quotes, tables and code blocks, as in
the starter's Demo messages. Choose the initial rows and columns when inserting a table, then
open the table controls from a cell to add or remove rows and columns.
Tables are rectangular, with no merged cells, and share the document limits
below. Code blocks preserve plain text, including indentation
and line breaks; scripts are never executed. Use Ctrl+Enter (Cmd+Enter on Mac)
to continue below a code block or table. Both presets
show live word and character counts, using visible text rather than JSON or
image labels. The preset only changes the toolbar; the shared editor preserves
supported saved content if the preset changes. Paste inserts plain text. Links,
arbitrary attributes and media URLs are not accepted. The server validates the structure and limits it to 32 KiB and
1,000 nodes, including marks. An empty document does not satisfy `Required`.

The grid and its quick-view dialog show an escaped plain-text excerpt
(up to 120 characters), never the editor document. For filtering or searching a
message, declare a separate text field such as its subject.

For a saved record, connect an editable RichText field to your existing
attachment resource:

```go
fields.RichText("body", "Message", fields.Editable(),
    fields.WithRichTextAttachmentResource(resource.RichTextAttachmentUpload{
        Resource: "post-attachments", ParentField: "post",
        FileField: "file", IDPrefix: "attachment-",
    }))
```

The attachment resource declares its Laravel belongs-to field and its usual
multipart file field. Define disk, MIME types and size on that field once.
The relation must point to the editor's model. The attachment resource's
normal list and create policies apply. The inline form supplies the parent
and file; give any other required fields a server-side default. Flint reuses
Laravel upload handling. The picker reads recent media through the attachment
resource's relation, scope and per-row read policy. Saved references use
their stable IDs even after they leave the recent list. To also include
host-provided media, add `fields.WithRichTextImages(source)` using IDs outside
the attachment prefix. Existing custom pickers can continue to supply their
own list and lookup through `fields.WithRichTextAttachments(binding, source, lookup)`.

For resumable MP4 uploads, set the attachment file's `InlineVideoProfile` to
the name of an installed TUS video profile. The same attachment binding then
serves both multipart photos and resumable videos. Set `BackgroundCreate`
on the binding when the host's create policy and hook support a verified
operator outside an HTTP request. Otherwise the operator confirms a completed
upload in the picker. Attaching a file and inserting it into the text are
separate actions. Saving the post commits the selected placement.

The same attachment binding powers the record's read-only **View** dialog,
without an extra host setting. It loads the related files only
when opened, using the declared Laravel relation and the current read
policies of both resources. Readers do not need edit access. Photos and
videos can be previewed while the record is open. Clicking a photo opens
the image viewer over the record. Set `OpenDetailImagesInNewTab: true` on the
attachment binding if photos should open via their authorized file link in a
new tab. Other files are downloads. The editor's own media lookup still
requires edit access.

Flint checks document structure and verifies each submitted image/video ID and
its kind against the record. The browser gets private panel URLs, not disk
names or object keys. Removing a placement does not detach the file. A newly
uploaded attachment belongs to the saved record; save the document to persist
its placement.

#The image dialog lets authors drag or resize the frame, select a fixed aspect
ratio or crop freely, and use arrow keys to adjust a focused frame or corner.
**Insert original** leaves the file untouched. Crop output uses the selected
pixels and an allowed browser encoding. If a frame is too large to encode
safely in the browser, choose a smaller frame or insert the full original.
Uploading still uses the attachment resource's disk, policies and validation.

## HTML source and visual editing

See [HTML source in React](starter-html-source-react.png) and
[the visual editor in Vue](starter-html-visual-vue.png). Both clients offer both modes.

Use `fields.HTML("html_annotation", "HTML annotation", fields.Editable())`
for a string or nullable string containing HTML. The React and Vue clients
start in source mode. The visual editor supports paragraphs, line breaks,
bold, italic, underline, flat ordered and unordered lists, and clearing
formatting. It accepts plain text from the clipboard. Switching modes without
editing preserves the original string. Undoing the full edit restores
the original value, including the distinction between a missing field,
`null` and an empty string. Equivalent nesting of bold, italic and underline
is accepted. A visual edit serializes the result as HTML and can normalize
whitespace, tag aliases and list structure.

If the visual editor cannot represent the markup, such as a table or a
paragraph with attributes, a full HTML document or unbalanced tags, it keeps the source open and explains why.
Source mode remains available for the full document. Read-only views show
escaped text. The field provides no HTML sanitization policy. Validate
submissions on the server and enforce the host's HTML policy before
rendering saved content on another page.

Custom pages can import `HtmlEditor` from `@assurrussa/flint-vue` or
`@assurrussa/flint-react`. Pass `id`, `label`, `value` and a `change`
callback (Vue event `@change`). A nullable input can emit `null` on undo.
Rebuild custom bundles with the matching SDK before enabling this field.

The starter's Demo messages form stores HTML and RichText independently.
It limits the HTML annotation to 128 KiB (131,072 UTF-8 bytes) on create
and update. Run the starter migrations to widen existing MySQL and MariaDB
columns to nullable `MEDIUMTEXT`. Other hosts choose a limit and column
type appropriate to their content.
