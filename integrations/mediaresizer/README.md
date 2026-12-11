# Optional video processing

Install `github.com/assurrussa/flint/integrations/mediaresizer` only in an application that uses Media Resizer. Construct one processor during bootstrap and pass it to the GoUploads module.

```go
processor, err := mediaresizer.New(mediaresizer.Config{
    Endpoint:      processorURL,
    Token:         processorToken,
    Namespace:     "catalog",
    WebhookSecret: webhookSecret,
})
// Return err before installing the module.
uploads := gouploads.NewModule(gouploads.Options{
    Processing: processor, SavedProcessing: mediaresizer.SavedProcessing,
})
modules := append(flint.StandardModules(), uploads.Module(), catalog.Module())
panel := flint.NewWithModules(config, modules...)
```

Use the processor's `WEBHOOK_SECRET` for callbacks. Set `PublicURL` if the processor needs a different route to the application than its Laravel `APP_URL`. The module registers its migration and the external routes below `/_flint/media-processing`. Run the application's normal migrations before serving or starting its upload worker. Keep Media Resizer's durable admission store and token identity stable through retries.

The processor may read the saved original several times, including byte ranges. Source access and callbacks are bound to the operation. On completion a callback wakes the existing worker, which queries the processor for the canonical job and downloads the verified private result. A scheduled reconciliation covers a missed callback. Queue and idle timeouts default to one hour each. An observed running job renews its idle period. Originals remain available after failure. Keep previous Laravel signing keys available during a key rotation for in-flight operations.

For deployments using the previous protocol, an empty webhook secret selects legacy signed URLs and polling. Both published legacy job names remain readable. Upgrade the optional Laravel uploads media module and finalization workers before enabling callbacks in the HTTP processes.
