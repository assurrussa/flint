# Resumable upload settings and authorization

Flint exposes two server-side operations via `flint/ext`. `ext.Media(panel).ResumableFields` lists
configured fields without reading a record. For every transfer operation the
host must call `ext.Media(panel).AuthorizeUpload` with the verified principal
and the actual resource, record and field. A declaration grants no access.

## What moved

| At [1a962c4e](https://github.com/assurrussa/flint/commit/1a962c4ebd8321597efd1eb6f7bc7b5ffddc6caa) | After C3 |
| --- | --- |
| [ext.Media.ResumableFields](../ext/ext.go) iterated resources and selected the transport settings. | The public bridge keeps the registration check. [crud.ResumableUploadFields](../internal/modules/crud/resumable.go) enumerates declarations. |
| [ext.Media.AuthorizeUpload](../ext/ext.go) resolved a store, selected settings again and authorized the row. | The panel verifies the request and binds the Laravel context. [crud.AuthorizeResumableUpload](../internal/modules/crud/resumable.go) resolves the target and applies its policy using the same resource registry. |
| Each method tested Gallery, RichText and ordinary TUS separately. | Both call [resumableSettings](../internal/modules/crud/resumable.go) in that order. The result is local to the call. |

1. A [gallery](../internal/laravelmodel/gallery_write.go) owns its field even
   when TUS is disabled. The attachment binding supplies the settings and
   clones `MediaTypes`. Admission checks the saved parent, the complete
   visible collection and permission to create the attachment.
2. [Inline RichText video](../internal/modules/crud/richtext_video.go) uses
   the attachment's create field and a fresh `video/mp4` list. Only this mode
   sets `Inline`. The parent must be editable and the attachment creatable.
3. An ordinary field must be updatable and declare TUS. The selector copies
   the upload and clones `MediaTypes`. The model authorizes the scoped edit
   on the writer.

The transport still owns receipt validation. `CompleteRichTextUpload` keeps
the actor and access-generation checks in the panel. The CRUD operation
rechecks authorization before resolving the receipt and again inside the
attachment transaction. No schema, public signature or SDK changed for C3.

## Measurements

The Go sources in the merge baseline above match the plan's `c846a05`.
Count non-test Go files directly in each directory, including comments and
blank lines. Statements are the sum of `NumStmt` in each package's Go
coverage profile, counting each block once.

| Package | Files before → after | Physical lines before → after | Statements before → after |
| --- | ---: | ---: | ---: |
| `flint` | 44 → 44 | 4,755 → 4,696 (−59) | 1,542 → 1,501 (−41) |
| `internal/modules/crud` | 26 → 27 | 4,632 → 4,720 (+88) | 2,225 → 2,262 (+37) |
| Both | 70 → 71 | 9,387 → 9,416 (+29) | 3,767 → 3,763 (−4) |

Each of the three selection conditions occurred twice and now occurs once.
The remaining authorization switch operates on the selected mode. It
performs no settings lookup. The direct package imports are unchanged,
including the boundary with the standalone DataGrid.

## Regression checks

Run from the repository root with a temporary directory for the profile.

```sh
go test -count=1 -run 'Resumable|RichTextCompletion|CompleteRichTextUpload' ./e2etest
go test -count=1 -coverprofile="$TMPDIR/crud.cover" ./internal/modules/crud
go tool cover -func "$TMPDIR/crud.cover" | grep resumable.go
go test -count=1 ./internal/laravelmodel
```

The separate CRUD run covered all 37 statements in `resumable.go`.
[Public tests](../e2etest/public_upload_test.go) and the [gallery fixture](../internal/modules/crud/gallery_test.go)
compare declarations with admission, mutate both results and repeat the
calls. [Internal tests](../internal/modules/crud/resumable_internal_test.go)
exercise overlapping capabilities and missing row authorization.
An invisible record, wrong field or receipt bound to another record returns
`ErrNotFound`. Revoked edit or create access returns `ErrForbidden`. A changed
access generation fails with `ErrAccessUnavailable`. Rejected completions
leave the parent and attachment count unchanged.
