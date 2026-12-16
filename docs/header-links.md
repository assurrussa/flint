# Quick links in the shared header and dashboard

Define a [resource selection](resource-links.md) once. Add a shortcut to the header of either embedded client, the dashboard, or both. The header also accepts a registered navigation ID through `Destination`. Give every header link a unique ID.

```go
const images crud.Key[bool] = "images"
pictures := flint.ResourceLink("demo-message-attachments").Filters(images.Set(true))

shortcuts := flint.Module{
    ID: "example.shortcuts",
    HeaderLinks: []flint.HeaderLink{{
        ID: "example.images", Label: "Images", Icon: "folder",
        Labels: map[string]string{"ru": "Изображения"},
        Link: pictures,
    }},
    Widgets: []flint.DashboardWidget{
        dashboard.Actions("media", "Media").Span(4).Items(
            dashboard.Filtered(pictures, "Images"),
        ),
    },
}
```

Use the resource key and filter registered by your own app. Include `flint.Dashboard()` if using widgets. The [starter](../examples/starter/bootstrap/message_attachments.go) contributes its shortcut from the same module that owns the two demo resources. Disabling that module removes the shortcut.

- Set either `Destination` or `Link`. Static filtered actions and header links are checked at startup. For a dynamic widget, a malformed selection fails only that widget.
- Optional `Authorize func(*web.Request) error` narrows access. Optional `Count func(*web.Request) (int, error)` runs after visibility checks. Count only rows the viewer can see. A positive result shows a badge. A denial hides the shortcut. Unexpected provider errors propagate. Role previews skip these host callbacks.
- The first link is visible in a wide header. Narrow headers group the links in a keyboard-accessible menu. Custom Inertia clients should use the current SDK and handle `headerLinks` on partial reloads, including an empty array after a permission change.
- On the access page, follow the count beside a role to see its assignments. The URL keeps the selected role across a reload. The assignment filter affects presentation only. Editing or deleting a role still requires the ordinary authorized request and the expected generation.

[Roles and assignments in React](starter-roles-react.png) · [Quick links in Vue on mobile](starter-links-vue.png)
