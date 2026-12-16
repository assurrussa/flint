package resource

// Tree configures a BelongsTo or BelongsToMany relation as a lazy hierarchical picker.
// Column names stay server-only so database schema never crosses the browser boundary.
type Tree struct {
	ParentColumn string `json:"-"`
	OrderColumn  string `json:"-"`
	SearchColumn string `json:"-"`
	LeafOnly     bool   `json:"leafOnly,omitempty"`
	MaxDepth     int    `json:"-"`
}

// CloneTree returns a shallow copy of a tree configuration or nil.
func CloneTree(src *Tree) *Tree {
	if src == nil {
		return nil
	}
	copy := *src
	return &copy
}

// TreeNode describes one authorized node returned by a resource tree endpoint.
type TreeNode struct {
	ID          string   `json:"id"`
	ParentID    *string  `json:"parentId,omitempty"`
	Label       string   `json:"label"`
	HasChildren bool     `json:"hasChildren"`
	Selectable  bool     `json:"selectable"`
	Path        []string `json:"path,omitempty"`
}

// TreePage holds one bounded list of tree nodes returned for browsing or searching.
type TreePage struct {
	Nodes     []TreeNode `json:"nodes"`
	Truncated bool       `json:"truncated,omitempty"`
}
