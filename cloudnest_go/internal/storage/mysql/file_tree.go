package mysql

import (
	"context"
	"database/sql"
	"sort"

	"cloudenest_go/internal/service/contract"
	"cloudenest_go/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxFileTreeNodes = 10000
const maxFileTreeDepth = 256

type fileTreeNode struct {
	File  model.File
	Depth int
}

// Collect in parent-before-child order. Repeated nodes (cycles or overlapping
// roots) and oversized trees fail before any mutation or archive is published.
func collectFileTree(tx *gorm.DB, rootIDs []int64, rootDeleted int8, includeDeleted, lockRows bool) ([]fileTreeNode, error) {
	ids := uniqueInt64ForFileRepo(rootIDs)
	if len(ids) == 0 || len(ids) > maxFileTreeNodes {
		return nil, contract.ErrInvalidInput
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	nodes := make([]fileTreeNode, 0, len(ids))
	seen := make(map[int64]bool)
	query := tx
	if lockRows {
		query = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Session(&gorm.Session{})
	}
	for _, id := range ids {
		if id <= 0 {
			return nil, contract.ErrInvalidInput
		}
	}
	var roots []model.File
	if err := query.Where("id IN ? AND is_deleted = ?", ids, rootDeleted).Order("id").Find(&roots).Error; err != nil {
		return nil, err
	}
	if len(roots) != len(ids) {
		return nil, gorm.ErrRecordNotFound
	}
	for _, root := range roots {
		seen[root.ID] = true
		nodes = append(nodes, fileTreeNode{File: root})
	}
	// Read one breadth-first frontier per query, including non-folder parents:
	// their unexpected children must still be detected as corrupt metadata.
	for start, end := 0, len(nodes); start < end; {
		parents := make([]int64, 0, end-start)
		rank := make(map[int64]int, end-start)
		for index := start; index < end; index++ {
			id := nodes[index].File.ID
			parents = append(parents, id)
			rank[id] = index
		}
		q := query.Where("parent_id IN ?", parents)
		if !includeDeleted {
			q = q.Where("is_deleted = 0")
		}
		var children []model.File
		if err := q.Order("parent_id, id").Limit(maxFileTreeNodes - len(nodes) + 1).Find(&children).Error; err != nil {
			return nil, err
		}
		if len(children) > maxFileTreeNodes-len(nodes) {
			return nil, contract.ErrConflict
		}
		// Numeric SQL ordering makes locks deterministic; restore the original
		// parent-first traversal order even when historical IDs interleave.
		sort.Slice(children, func(i, j int) bool {
			a, b := rank[children[i].ParentID], rank[children[j].ParentID]
			if a != b {
				return a < b
			}
			return children[i].ID < children[j].ID
		})
		for _, child := range children {
			index, ok := rank[child.ParentID]
			if !ok {
				return nil, contract.ErrConflict
			}
			node := nodes[index]
			if node.File.IsFolder != 1 || node.Depth+1 >= maxFileTreeDepth {
				return nil, contract.ErrConflict
			}
			if seen[child.ID] || len(nodes) >= maxFileTreeNodes {
				return nil, contract.ErrConflict
			}
			seen[child.ID] = true
			nodes = append(nodes, fileTreeNode{File: child, Depth: node.Depth + 1})
		}
		start, end = end, len(nodes)
	}
	return nodes, nil
}

func treeNamespaceKeys(nodes []fileTreeNode) []string {
	keys := make([]string, 0, len(nodes)*2)
	for _, node := range nodes {
		keys = append(keys, fileNamespaceKey(node.File.UserID, node.File.ParentID))
		if node.File.IsFolder == 1 {
			keys = append(keys, fileNamespaceKey(node.File.UserID, node.File.ID))
		}
	}
	return keys
}

// All metadata writers use namespace guards. After locking the observed closure,
// re-read with row locks and reject any new namespace rather than operating on an
// unprotected branch. READ COMMITTED sees writers that finished while we waited.
func lockFileTree(tx *gorm.DB, rootIDs []int64, deleted int8, includeDeleted bool, extraKeys ...string) ([]fileTreeNode, error) {
	snapshot, err := collectFileTree(tx, rootIDs, deleted, includeDeleted, false)
	if err != nil {
		return nil, err
	}
	keys := append(treeNamespaceKeys(snapshot), extraKeys...)
	protected := make(map[string]bool, len(keys))
	for _, key := range keys {
		protected[key] = true
	}
	if err := lockFileNamespaces(tx, keys...); err != nil {
		return nil, err
	}
	current, err := collectFileTree(tx, rootIDs, deleted, includeDeleted, true)
	if err != nil {
		return nil, err
	}
	for _, key := range treeNamespaceKeys(current) {
		if !protected[key] {
			return nil, contract.ErrConflict
		}
	}
	return current, nil
}

// Archives use one consistent metadata/ACL snapshot, without locking a tree for
// the duration of disk compression. Permission changes affect subsequent requests.
func fileReadSnapshot(ctx context.Context, db *gorm.DB, fn func(*gorm.DB) error) error {
	return db.WithContext(ctx).Transaction(fn, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
}

func requireTreeRead(tx *gorm.DB, uid int64, nodes []fileTreeNode) error {
	ids := make([]int64, 0, len(nodes))
	for _, node := range nodes {
		ids = append(ids, node.File.ID)
	}
	var count int64
	if err := fileAccessScope(tx.Table("file f"), "f", uid, false).Where("f.id IN ?", ids).Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(ids)) {
		return contract.ErrForbidden
	}
	return nil
}
