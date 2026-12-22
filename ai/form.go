package ai

import "github.com/assurrussa/flint"

// FormDraft links a saved source to an editable standalone form field. A
// suggest-tags target must use create-on-save tags. Accepting a draft only
// edits the local form. The application's regular save authorizes all writes.
type FormDraft struct {
	Tool   Tool   `json:"tool"`
	Record string `json:"record"`
	Target string `json:"target"`
}

// ShareFormDrafts adds draft-only controls after the AI module's Share
// callback on the host's edit page. Hidden tools do not reach the client.
func ShareFormDrafts(state *flint.PanelState, links ...FormDraft) {
	assistant, _ := state.Props["assistant"].(map[string]any)
	tools, _ := assistant["tools"].([]Tool)
	var drafts []FormDraft
	for _, link := range links {
		for _, tool := range tools {
			if link.Target != "" && link.Record != "" && tool.ref() == link.Tool.ref() && !tool.CanApply && len(tool.Locales) == 0 {
				link.Tool = tool
				drafts = append(drafts, link)
				break
			}
		}
	}
	if len(drafts) != 0 {
		state.Props["assistantDrafts"] = drafts
	}
}
