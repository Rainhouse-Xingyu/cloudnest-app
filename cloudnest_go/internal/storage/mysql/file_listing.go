package mysql

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"cloudenest_go/internal/filepage"
	"cloudenest_go/internal/service/contract"
	"cloudenest_go/model"
	"gorm.io/gorm"
)

type filePageRow struct {
	model.File `gorm:"embedded"`
	TimeKey    string `gorm:"column:file_page_time_key"`
}

func scopedFilePage(tx *gorm.DB, uid int64, query filepage.Query) *gorm.DB {
	q := tx.Table("file f")
	if query.RecycleBin {
		q = q.Where("f.is_deleted=1").Where("f.user_id=? OR EXISTS (SELECT 1 FROM workspace w WHERE w.id=f.workspace_id AND w.root_file_id IS NOT NULL)", uid)
	} else {
		q = q.Where("f.parent_id=? AND f.is_deleted=0", query.ParentID)
		if query.ParentID == 0 {
			q = q.Where("NOT EXISTS (SELECT 1 FROM workspace w WHERE w.root_file_id=f.id)")
		}
	}
	q = fileAccessScope(q, "f", uid, query.RecycleBin)
	if query.DirectoriesOnly {
		q = q.Where("f.is_folder=1")
	}
	if query.Name != "" {
		escaped := strings.NewReplacer("=", "==", "%", "=%", "_", "=_").Replace(query.Name)
		q = q.Where("f.filename COLLATE utf8mb4_0900_ai_ci LIKE ? ESCAPE '='", "%"+escaped+"%")
	}
	return q
}

func filePageExpression(sort string) string {
	switch sort {
	case "size":
		return "COALESCE(f.size,0)"
	case "modified":
		// Compare the stored wall-clock representation, without rewriting legacy
		// cells or letting a DSN loc conversion change a continuation boundary.
		return "COALESCE(CAST(f.update_time AS CHAR),'')"
	default:
		return "f.filename"
	}
}

func filePageValue(row filePageRow, sort string) (any, string) {
	switch sort {
	case "size":
		return row.Size, strconv.FormatInt(row.Size, 10)
	case "modified":
		return row.TimeKey, row.TimeKey
	default:
		return row.Filename, row.Filename
	}
}

const filePageColumns = "f.*, COALESCE(CAST(f.update_time AS CHAR),'') AS file_page_time_key"

func (r *FileRepo) ListFilePage(ctx context.Context, uid int64, query filepage.Query, after filepage.Checkpoint) (filepage.Result, error) {
	result := filepage.Result{Items: make([]model.File, 0)}
	if uid <= 0 {
		return result, contract.ErrForbidden
	}
	if err := query.Validate(); err != nil {
		return result, err
	}
	if after.LastID != 0 && !after.Valid() || after.LastID == 0 && (after.UpperID != 0 || after.KeyHash != "") {
		return result, filepage.ErrCursor
	}
	err := fileReadSnapshot(ctx, r.db, func(tx *gorm.DB) error {
		upper := after.UpperID
		if after.LastID == 0 {
			if err := scopedFilePage(tx, uid, query).Select("COALESCE(MAX(f.id),0)").Scan(&upper).Error; err != nil {
				return err
			}
		}
		if upper == 0 {
			return nil
		}
		q := scopedFilePage(tx, uid, query).Select(filePageColumns).Where("f.id<=?", upper)
		expression := filePageExpression(query.Sort)
		if after.LastID > 0 {
			var anchor filePageRow
			if err := scopedFilePage(tx, uid, query).Select(filePageColumns).Where("f.id=? AND f.id<=?", after.LastID, upper).Take(&anchor).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return filepage.ErrChanged
				}
				return err
			}
			value, canonical := filePageValue(anchor, query.Sort)
			if filepage.KeyHash(anchor.ID, anchor.IsFolder, canonical) != after.KeyHash {
				return filepage.ErrChanged
			}
			comparison := ">"
			if query.Descending {
				comparison = "<"
			}
			// All SQL fragments come from the fixed sort enum, never request text.
			q = q.Where("f.is_folder < ? OR (f.is_folder=? AND ("+expression+comparison+"? OR ("+expression+"=? AND f.id>?)))", anchor.IsFolder, anchor.IsFolder, value, value, anchor.ID)
		}
		direction := " ASC"
		if query.Descending {
			direction = " DESC"
		}
		var rows []filePageRow
		if err := q.Order("f.is_folder DESC, " + expression + direction + ", f.id ASC").Limit(query.Limit + 1).Find(&rows).Error; err != nil {
			return err
		}
		result.HasMore = len(rows) > query.Limit
		if result.HasMore {
			rows = rows[:query.Limit]
		}
		for _, row := range rows {
			result.Items = append(result.Items, row.File)
		}
		if result.HasMore {
			last := rows[len(rows)-1]
			_, canonical := filePageValue(last, query.Sort)
			result.Checkpoint = filepage.Checkpoint{UpperID: upper, LastID: last.ID, KeyHash: filepage.KeyHash(last.ID, last.IsFolder, canonical)}
		}
		return nil
	})
	return result, err
}
