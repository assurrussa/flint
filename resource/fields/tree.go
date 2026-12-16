package fields

import "github.com/assurrussa/flint/resource"

// TreeOption customizes a hierarchical relation field declared with Tree.
type TreeOption func(*resource.Tree)

// Tree configures a BelongsTo or BelongsToMany relation as a lazy tree picker backed
// by the related model's nullable self-referencing parentColumn.
func Tree(parentColumn string, opts ...TreeOption) Option {
	cfg := resource.Tree{
		ParentColumn: parentColumn,
		MaxDepth:     16,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return func(f *resource.Field) {
		cloned := cfg
		f.Tree = &cloned
	}
}

// TreeLeafOnly allows selecting only leaf nodes (nodes with no visible children).
// Enforced both in the picker UI and inside the write transaction on the server.
func TreeLeafOnly() TreeOption {
	return func(t *resource.Tree) { t.LeafOnly = true }
}

// TreeOrderBy orders sibling tree nodes by a mapped column on the related model before the primary key.
func TreeOrderBy(column string) TreeOption {
	return func(t *resource.Tree) { t.OrderColumn = column }
}

// TreeMaxDepth caps ancestor traversal and cycle detection depth (default 16, max 32).
func TreeMaxDepth(depth int) TreeOption {
	return func(t *resource.Tree) { t.MaxDepth = depth }
}

// TreeSearchColumn enables server-side tree search over a mapped text column on the related model.
func TreeSearchColumn(column string) TreeOption {
	return func(t *resource.Tree) { t.SearchColumn = column }
}
