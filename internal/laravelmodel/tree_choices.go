package laravelmodel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/resource"
)

const (
	treeBrowseLimit  = 100
	treeSearchLimit  = 50
	defaultTreeDepth = 16
	maxTreeDepth     = 32
)

type treeLookup func(ctx context.Context, conn *db.DB, parent, term, excludeID string) (resource.TreePage, error)

type treeBinding[R any] struct {
	target    relatedModel[R]
	parent    binding
	orderCol  string
	searchCol string
	leafOnly  bool
	maxDepth  int
	selfRef   bool
}

func compileTree[R any](target relatedModel[R], field resource.Field, selfRef bool) (*treeBinding[R], error) {
	cfg := field.Tree
	if cfg == nil {
		return nil, errors.New("missing tree configuration")
	}
	if !field.Create && !field.Update {
		return nil, fmt.Errorf("field %q: Tree requires an editable relation", field.Key)
	}
	if strings.TrimSpace(cfg.ParentColumn) == "" {
		return nil, fmt.Errorf("field %q: Tree requires a parent column", field.Key)
	}
	columns, err := mappedColumns(reflect.TypeFor[R]())
	if err != nil {
		return nil, err
	}
	parent, exists := columns[cfg.ParentColumn]
	if !exists || parent.typ.Kind() != reflect.Pointer || parent.scalarType().Kind() != target.key.scalarType().Kind() {
		return nil, fmt.Errorf(
			"field %q: Tree parent column %q must be a nullable pointer matching related PK type",
			field.Key, cfg.ParentColumn,
		)
	}
	orderCol := strings.TrimSpace(cfg.OrderColumn)
	if orderCol != "" {
		if _, ok := columns[orderCol]; !ok {
			return nil, fmt.Errorf("field %q: Tree order column %q is not mapped on related model", field.Key, orderCol)
		}
	}
	searchCol := cmp.Or(strings.TrimSpace(cfg.SearchColumn), strings.TrimSpace(field.ChoiceSearchColumn))
	if searchCol != "" {
		bound, ok := columns[searchCol]
		if !ok || bound.scalarType().Kind() != reflect.String {
			return nil, fmt.Errorf("field %q: Tree search column %q must be a mapped text column", field.Key, searchCol)
		}
	}
	depth := cfg.MaxDepth
	if depth == 0 {
		depth = defaultTreeDepth
	}
	if depth < 1 || depth > maxTreeDepth {
		return nil, fmt.Errorf("field %q: Tree MaxDepth must be between 1 and %d", field.Key, maxTreeDepth)
	}
	return &treeBinding[R]{
		target:    target,
		parent:    parent,
		orderCol:  orderCol,
		searchCol: searchCol,
		leafOnly:  cfg.LeafOnly,
		maxDepth:  depth,
		selfRef:   selfRef,
	}, nil
}

func (tb *treeBinding[R]) ordered(query *model.Builder[R]) *model.Builder[R] {
	if tb.orderCol != "" && tb.orderCol != tb.target.key.field.Column {
		query = query.OrderBy(tb.orderCol)
	}
	return query.OrderBy(tb.target.key.field.Column)
}

func (tb *treeBinding[R]) rowID(row R) string {
	id, _ := relationID(reflect.ValueOf(row).FieldByIndex(tb.target.key.index))
	return fmt.Sprint(id)
}

func (tb *treeBinding[R]) rowParentID(row R) (any, string, bool) {
	val, held := relationID(reflect.ValueOf(row).FieldByIndex(tb.parent.index))
	if !held {
		return nil, "", false
	}
	return val, fmt.Sprint(val), true
}

func (tb *treeBinding[R]) parseID(raw string) (any, bool) {
	if raw == "" || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return nil, false
	}
	if tb.target.key.scalarType().Kind() == reflect.String {
		return raw, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n == 0 || strconv.FormatInt(n, 10) != raw {
		return nil, false
	}
	return n, true
}

func (tb *treeBinding[R]) lookup(
	ctx context.Context, conn *db.DB, parent, term, excludeID string,
) (resource.TreePage, error) {
	ctx = conn.Context(ctx)
	term = strings.TrimSpace(term)
	if term != "" {
		return tb.search(ctx, conn, term, excludeID)
	}
	return tb.browse(ctx, conn, strings.TrimSpace(parent), excludeID)
}

func (tb *treeBinding[R]) browse(
	ctx context.Context, conn *db.DB, parentRaw, excludeID string,
) (resource.TreePage, error) {
	var (
		rows      []R
		truncated bool
		underSelf bool
		err       error
	)
	if parentRaw == "" {
		rows, truncated, err = tb.loadVisibleRoots(ctx, conn)
	} else {
		rows, truncated, underSelf, err = tb.loadChildren(ctx, conn, parentRaw, excludeID)
	}
	if err != nil {
		return resource.TreePage{}, err
	}
	hasKids, err := tb.batchHasChildren(ctx, conn, rows)
	if err != nil {
		return resource.TreePage{}, err
	}
	nodes := make([]resource.TreeNode, 0, len(rows))
	for _, row := range rows {
		id := tb.rowID(row)
		kids := hasKids[id]
		selectable := (!tb.leafOnly || !kids) && (!tb.selfRef || (!underSelf && id != excludeID))
		var parentPtr *string
		if parentRaw != "" {
			p := parentRaw
			parentPtr = &p
		}
		nodes = append(nodes, resource.TreeNode{
			ID:          id,
			ParentID:    parentPtr,
			Label:       tb.target.label(row),
			HasChildren: kids,
			Selectable:  selectable,
		})
	}
	return resource.TreePage{Nodes: nodes, Truncated: truncated}, nil
}

func (tb *treeBinding[R]) loadVisibleRoots(ctx context.Context, conn *db.DB) ([]R, bool, error) {
	q, err := tb.target.choiceQuery(ctx, conn)
	if err != nil {
		return nil, false, err
	}
	rows, err := tb.ordered(q.WhereNull(tb.parent.field.Column)).Limit(treeBrowseLimit + 1).Get(ctx)
	if err != nil {
		return nil, false, err
	}
	if len(rows) > 0 {
		if len(rows) > treeBrowseLimit {
			return rows[:treeBrowseLimit], true, nil
		}
		return rows, false, nil
	}

	// Support scoped subtrees where the visible root has a parent outside the caller's Scope.
	q2, err := tb.target.choiceQuery(ctx, conn)
	if err != nil {
		return nil, false, err
	}
	sample, err := tb.ordered(q2).Limit(treeBrowseLimit + 1).Get(ctx)
	if err != nil || len(sample) == 0 {
		return nil, false, err
	}
	truncated := len(sample) > treeBrowseLimit
	if truncated {
		sample = sample[:treeBrowseLimit]
	}
	parentVals := make([]any, 0, len(sample))
	seenParent := make(map[string]bool, len(sample))
	for _, row := range sample {
		if val, key, ok := tb.rowParentID(row); ok && !seenParent[key] {
			seenParent[key] = true
			parentVals = append(parentVals, val)
		}
	}
	visibleParents := make(map[string]bool, len(parentVals))
	if len(parentVals) > 0 {
		pq, err := tb.target.choiceQuery(ctx, conn)
		if err != nil {
			return nil, false, err
		}
		found, err := pq.WhereIn(tb.target.key.field.Column, parentVals).Get(ctx)
		if err != nil {
			return nil, false, err
		}
		for _, p := range found {
			visibleParents[tb.rowID(p)] = true
		}
	}
	roots := make([]R, 0, len(sample))
	for _, row := range sample {
		_, parentKey, hasParent := tb.rowParentID(row)
		if !hasParent || !visibleParents[parentKey] {
			roots = append(roots, row)
		}
	}
	return roots, truncated, nil
}

func (tb *treeBinding[R]) loadChildren(
	ctx context.Context, conn *db.DB, parentRaw, excludeID string,
) (rows []R, truncated, underSelf bool, err error) {
	parentVal, ok := tb.parseID(parentRaw)
	if !ok {
		return nil, false, false, resource.ErrInvalidQuery
	}
	pq, err := tb.target.choiceQuery(ctx, conn)
	if err != nil {
		return nil, false, false, err
	}
	parentRow, err := pq.Find(ctx, parentVal)
	if db.IsNotFound(err) {
		return nil, false, false, resource.ErrNotFound
	}
	if err != nil {
		return nil, false, false, err
	}
	if tb.rowID(parentRow) != parentRaw {
		return nil, false, false, resource.ErrNotFound
	}
	if tb.selfRef && excludeID != "" {
		underSelf, err = tb.isSelfOrDescendant(ctx, conn, parentRow, excludeID)
		if err != nil {
			return nil, false, false, err
		}
	}
	cq, err := tb.target.choiceQuery(ctx, conn)
	if err != nil {
		return nil, false, false, err
	}
	rows, err = tb.ordered(cq.WhereEq(tb.parent.field.Column, parentVal)).Limit(treeBrowseLimit + 1).Get(ctx)
	if err != nil {
		return nil, false, false, err
	}
	truncated = len(rows) > treeBrowseLimit
	if truncated {
		rows = rows[:treeBrowseLimit]
	}
	return rows, truncated, underSelf, nil
}

func (tb *treeBinding[R]) batchHasChildren(ctx context.Context, conn *db.DB, rows []R) (map[string]bool, error) {
	result := make(map[string]bool, len(rows))
	if len(rows) == 0 {
		return result, nil
	}
	ids := make([]any, 0, len(rows))
	for _, row := range rows {
		id, held := relationID(reflect.ValueOf(row).FieldByIndex(tb.target.key.index))
		if held {
			ids = append(ids, id)
		}
	}
	q, err := tb.target.choiceQuery(ctx, conn)
	if err != nil {
		return nil, err
	}
	children, err := q.Select(tb.parent.field.Column).Distinct().WhereIn(tb.parent.field.Column, ids).Get[R](ctx)
	if err != nil {
		return nil, err
	}
	for _, child := range children {
		if _, parentID, ok := tb.rowParentID(child); ok {
			result[parentID] = true
		}
	}
	return result, nil
}

func (tb *treeBinding[R]) search(
	ctx context.Context, conn *db.DB, term, excludeID string,
) (resource.TreePage, error) {
	if tb.searchCol == "" || !utf8.ValidString(term) ||
		utf8.RuneCountInString(term) > maxChoiceSearchRunes || strings.ContainsRune(term, 0) {
		return resource.TreePage{}, resource.ErrInvalidQuery
	}
	q, err := tb.target.choiceQuery(ctx, conn)
	if err != nil {
		return resource.TreePage{}, err
	}
	pattern := "%" + choiceSearchLiteral.Replace(term) + "%"
	quoted := db.From(ctx).Dialect().Quote(tb.searchCol)
	rows, err := tb.ordered(q.WhereRaw("LOWER("+quoted+") LIKE LOWER(?) ESCAPE '!'", pattern)).
		Limit(treeSearchLimit + 1).Get(ctx)
	if err != nil {
		return resource.TreePage{}, err
	}
	truncated := len(rows) > treeSearchLimit
	if truncated {
		rows = rows[:treeSearchLimit]
	}
	hasKids, err := tb.batchHasChildren(ctx, conn, rows)
	if err != nil {
		return resource.TreePage{}, err
	}
	ancestors, err := tb.loadAncestors(ctx, conn, rows)
	if err != nil {
		return resource.TreePage{}, err
	}
	nodes := make([]resource.TreeNode, 0, len(rows))
	for _, row := range rows {
		id := tb.rowID(row)
		path, blockedSelf := tb.buildAncestorPath(row, ancestors, excludeID)
		kids := hasKids[id]
		selectable := (!tb.leafOnly || !kids) && (!tb.selfRef || (!blockedSelf && id != excludeID))
		var parentPtr *string
		if _, pID, ok := tb.rowParentID(row); ok {
			if _, vis := ancestors[pID]; vis {
				p := pID
				parentPtr = &p
			}
		}
		nodes = append(nodes, resource.TreeNode{
			ID:          id,
			ParentID:    parentPtr,
			Label:       tb.target.label(row),
			HasChildren: kids,
			Selectable:  selectable,
			Path:        path,
		})
	}
	return resource.TreePage{Nodes: nodes, Truncated: truncated}, nil
}

// loadAncestors iteratively fetches visible ancestors up to tb.maxDepth hops in batches,
// with a visited set to guarantee termination even if the database contains a parent cycle.
func (tb *treeBinding[R]) loadAncestors(ctx context.Context, conn *db.DB, seeds []R) (map[string]R, error) {
	known := make(map[string]R, len(seeds))
	frontier := make([]any, 0, len(seeds))
	seen := make(map[string]bool, len(seeds))
	for _, row := range seeds {
		id := tb.rowID(row)
		known[id] = row
		seen[id] = true
	}
	for _, row := range seeds {
		if val, pID, ok := tb.rowParentID(row); ok && !seen[pID] {
			seen[pID] = true
			frontier = append(frontier, val)
		}
	}
	for depth := 0; depth < tb.maxDepth && len(frontier) > 0; depth++ {
		q, err := tb.target.choiceQuery(ctx, conn)
		if err != nil {
			return nil, err
		}
		batch, err := q.WhereIn(tb.target.key.field.Column, frontier).Get(ctx)
		if err != nil {
			return nil, err
		}
		frontier = frontier[:0]
		for _, row := range batch {
			id := tb.rowID(row)
			known[id] = row
			if val, pID, ok := tb.rowParentID(row); ok && !seen[pID] {
				seen[pID] = true
				frontier = append(frontier, val)
			}
		}
	}
	return known, nil
}

func (tb *treeBinding[R]) buildAncestorPath(row R, known map[string]R, excludeID string) ([]string, bool) {
	visited := map[string]bool{tb.rowID(row): true}
	var labels []string
	blockedSelf := false
	cur := row
	for depth := 0; depth < tb.maxDepth; depth++ {
		_, pID, ok := tb.rowParentID(cur)
		if !ok || visited[pID] {
			break
		}
		visited[pID] = true
		if tb.selfRef && excludeID != "" && pID == excludeID {
			blockedSelf = true
		}
		parent, found := known[pID]
		if !found {
			break
		}
		labels = append(labels, tb.target.label(parent))
		cur = parent
	}
	slices.Reverse(labels)
	return labels, blockedSelf
}

func (tb *treeBinding[R]) isSelfOrDescendant(ctx context.Context, conn *db.DB, start R, targetID string) (bool, error) {
	if tb.rowID(start) == targetID {
		return true, nil
	}
	known, err := tb.loadAncestors(ctx, conn, []R{start})
	if err != nil {
		return false, err
	}
	_, blocked := tb.buildAncestorPath(start, known, targetID)
	return blocked, nil
}

func (tb *treeBinding[R]) validateWrite(ctx context.Context, fieldKey, currentID string, raw any) error {
	value, held := relationID(reflect.ValueOf(raw))
	if !held {
		return nil
	}
	predicates, err := tb.target.predicates(ctx)
	if err != nil {
		return err
	}
	chosen, err := predicates(model.Query[R]()).LockForUpdate().Find(ctx, value)
	if db.IsNotFound(err) {
		return codedValidation(map[string]fieldProblem{fieldKey: invalidChoice()})
	}
	if err != nil {
		return err
	}
	if tb.selfRef && currentID != "" {
		if err := tb.checkNoCycleTx(ctx, fieldKey, currentID, chosen); err != nil {
			return err
		}
	}
	if tb.leafOnly {
		if err := tb.checkLeafTx(ctx, fieldKey, value); err != nil {
			return err
		}
	}
	return nil
}

func (tb *treeBinding[R]) checkNoCycleTx(ctx context.Context, fieldKey, currentID string, chosen R) error {
	chosenID := tb.rowID(chosen)
	if chosenID == currentID {
		return codedValidation(map[string]fieldProblem{fieldKey: invalidChoice()})
	}
	visited := map[string]bool{chosenID: true}
	cur := chosen
	for depth := 0; depth < tb.maxDepth; depth++ {
		pVal, pID, ok := tb.rowParentID(cur)
		if !ok {
			return nil
		}
		if pID == currentID {
			return codedValidation(map[string]fieldProblem{fieldKey: invalidChoice()})
		}
		if visited[pID] {
			return codedValidation(map[string]fieldProblem{fieldKey: invalidChoice()})
		}
		visited[pID] = true
		next, err := model.Query[R]().LockForUpdate().Find(ctx, pVal)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		cur = next
	}
	return codedValidation(map[string]fieldProblem{fieldKey: invalidChoice()})
}

func (tb *treeBinding[R]) checkLeafTx(ctx context.Context, fieldKey string, idVal any) error {
	predicates, err := tb.target.predicates(ctx)
	if err != nil {
		return err
	}
	exists, err := predicates(model.Query[R]()).WhereEq(tb.parent.field.Column, idVal).LockForUpdate().Exists(ctx)
	if err != nil {
		return err
	}
	if exists {
		return codedValidation(map[string]fieldProblem{fieldKey: invalidChoice()})
	}
	return nil
}

func (tb *treeBinding[R]) checkManyLeavesTx(ctx context.Context, fieldKey string, rows []R) error {
	if !tb.leafOnly || len(rows) == 0 {
		return nil
	}
	ids := make([]any, 0, len(rows))
	for _, row := range rows {
		if id, held := relationID(reflect.ValueOf(row).FieldByIndex(tb.target.key.index)); held {
			ids = append(ids, id)
		}
	}
	predicates, err := tb.target.predicates(ctx)
	if err != nil {
		return err
	}
	exists, err := predicates(model.Query[R]()).WhereIn(tb.parent.field.Column, ids).LockForUpdate().Exists(ctx)
	if err != nil {
		return err
	}
	if exists {
		return codedValidation(map[string]fieldProblem{fieldKey: invalidChoice()})
	}
	return nil
}

// HasTreeFields reports whether this resource exposes any hierarchical tree relation fields.
func (s *store[T]) HasTreeFields() bool {
	for _, r := range s.relations {
		if r.tree != nil {
			return true
		}
	}
	for _, m := range s.many {
		if m.treeLookup() != nil {
			return true
		}
	}
	return false
}

// TreeChoices loads visible tree roots, children of parent, or search matches inside the relation's Scope.
func (s *store[T]) TreeChoices(
	ctx context.Context, id string, op resource.Operation, key, parent, term string,
) (resource.TreePage, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return resource.TreePage{}, resource.ErrForbidden
	}
	builder, err := s.readScope(ctx)
	if err != nil {
		return resource.TreePage{}, err
	}
	row, err := s.authorizeChoiceForm(ctx, builder, id, op)
	if err != nil {
		return resource.TreePage{}, err
	}
	if !publicKey.MatchString(key) {
		return resource.TreePage{}, resource.ErrInvalidQuery
	}
	fp, err := s.effectiveFieldPolicy(ctx, row)
	if err != nil {
		return resource.TreePage{}, err
	}
	conn, err := s.scopeConnection(ctx, builder)
	if err != nil {
		return resource.TreePage{}, err
	}
	excludeID := ""
	if op == resource.Update {
		excludeID = id
	}
	for _, rel := range s.relations {
		if rel.field.field.Key == key && rel.tree != nil && rel.field.writable(op) {
			if !fp.canWrite(rel.field.field, op) {
				return resource.TreePage{}, resource.ErrForbidden
			}
			return rel.tree(ctx, conn, parent, term, excludeID)
		}
	}
	for _, m := range s.many {
		if m.metadata().Key == key && m.treeLookup() != nil && m.validationBinding().writable(op) {
			if !fp.canWrite(m.metadata(), op) {
				return resource.TreePage{}, resource.ErrForbidden
			}
			return m.treeLookup()(ctx, conn, parent, term, "")
		}
	}
	return resource.TreePage{}, resource.ErrNotFound
}
