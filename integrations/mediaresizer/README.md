# Optional image and video processing

Install `github.com/assurrussa/flint/integrations/mediaresizer` in an application that uses Media Resizer. Connect it to the GoUploads module once. A resource opts in with a named profile on its upload field.

```go
processor, err := mediaresizer.New(mediaresizer.Config{
    Endpoint: processorURL,
    Token:     processorToken,
    Profiles: []mediaresizer.Profile{{
        Name: "article-photo", MediaType: "image", Primary: "display", Automatic: true,
        Presets: []media.Preset{
            {Name: "preview", Format: "png", Width: 320, Height: 320, Fit: "inside"},
            {Name: "display", Format: "png", Width: 1280, Height: 1280, Fit: "inside"},
        },
    }},
})
if err != nil {
    return err
}
uploads := gouploads.NewModule(gouploads.Options{Processing: processor})
photoProfile.Processing = processor.Field("article-photo")
photoProfile.SavedRenditions = mediaresizer.SavedRenditions
// Use photoProfile in a field declaration or in the panel's UploadProfiles.
modules := append(flint.StandardModules(), uploads.Module(), catalog.Module())
panel := flint.New(config, modules...)
```

`media.Preset` is from `github.com/assurrussa/laravel-go-uploads/integrations/mediaresizer`. For resumable MP4, start with `uploads.Video()`, then assign a video profile to `Processing`. An automatic profile applies to new eligible uploads. A manual video profile lets the author choose compression in the upload form. If the model can disappear from normal use when its parent is trashed, define the same query predicate in `ModelOptions.MediaScope` so in-flight source reads and promotion respect that lifecycle without requiring a request.

The resource and the managed processor must share a writer pool.
Flint admits the file and queues the job inside the resource transaction.
Without that transaction, or with an unrelated writer, admission returns
`laraveloutbox.ErrTransactionRequired` before recording the file or job.
For an independent business database, keep managed processing disabled
unless the worker uses that same writer.

Use a Media Resizer API token and a private Laravel disk. The module registers its migrations and the external routes under `/_flint/media-processing`. Run the application's normal migrations before serving or starting its upload worker. Set `PublicURL` if Media Resizer needs another address to reach the application than its Laravel `APP_URL`. The job request includes its own callback URL. A callback wakes the worker, which reads the canonical job with the API token. Scheduled reconciliation covers a missed callback. The original allows repeated `GET`, `HEAD`, and byte-range reads during the active operation.

`KeepOriginal` defaults to false. Flint promotes the configured primary after all variants are committed and then reclaims the replaced source. A failed operation leaves the source available. Keep `SavedRenditions` on the file field to serve published renditions when processing or TUS is disabled. Retrieve results within the Resizer's artifact retention window, 24 hours by default.

When changing the Media Resizer URL, update all HTTP and worker processes together. Retained profiles use the new URL and keep the identifiers of their existing operations. To finish jobs already submitted with the same token, keep their job records and artifacts accessible at the new URL. If moving to an empty job store with the same token, let active jobs finish before switching. Failed operations can be retried at the new URL.

When rotating the API token, update all HTTP and worker processes together so they use the same active credential. Keep previous Laravel application signing keys available during an application key rotation while jobs are active. If migrating from the old signed protocol, keep the original namespace and webhook configuration until existing legacy jobs have drained. New profiles use the API token and per-job callback.
