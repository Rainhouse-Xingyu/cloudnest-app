package mysql

import (
	"context"
	"errors"
	"strings"
	"time"

	"cloudenest_go/internal/filepage"
	"cloudenest_go/internal/service/contract"
	"cloudenest_go/model"
	"gorm.io/gorm"
)

func scopedSearchPage(tx *gorm.DB, uid int64, query filepage.SearchQuery) *gorm.DB {
	q := fileAccessScope(tx.Table("file f").Where("f.is_deleted=0"), "f", uid, false)
	if query.ParentID > 0 {
		q = q.Where("f.parent_id=?", query.ParentID)
	}
	if query.Name != "" {
		escaped := strings.NewReplacer("=", "==", "%", "=%", "_", "=_").Replace(query.Name)
		q = q.Where("f.filename COLLATE utf8mb4_0900_ai_ci LIKE ? ESCAPE '='", "%"+escaped+"%")
	}
	if query.FileType != "" {
		q = q.Where("LOWER(f.file_type)=?", query.FileType)
	}
	if query.MediaKind != "" {
		types := []string{"jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "tif", "tiff", "bmp", "avif"}
		if query.MediaKind == "live_photo_motion" {
			types = []string{"mov"}
		}
		q = q.Where("f.is_folder=0").Where("LOWER(f.file_type) IN ? OR (COALESCE(f.file_type,'')='' AND LOWER(SUBSTRING_INDEX(f.filename,'.',-1)) IN ?)", types, types)
	}
	if query.StartTime != "" {
		at, _ := time.Parse(time.RFC3339Nano, query.StartTime)
		q = q.Where("f.update_time>=?", at)
	}
	if query.EndTime != "" {
		at, _ := time.Parse(time.RFC3339Nano, query.EndTime)
		q = q.Where("f.update_time<=?", at)
	}
	return q
}

func (r *FileRepo) SearchFilePage(ctx context.Context, uid int64, query filepage.SearchQuery, after filepage.Checkpoint) (filepage.Result, error) {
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
			if err := scopedSearchPage(tx, uid, query).Select("COALESCE(MAX(f.id),0)").Scan(&upper).Error; err != nil {
				return err
			}
		}
		if upper == 0 {
			return nil
		}
		q := scopedSearchPage(tx, uid, query).Select("f.*").Where("f.id<=?", upper)
		if after.LastID > 0 {
			var anchor model.File
			if err := scopedSearchPage(tx, uid, query).Select("f.*").Where("f.id=? AND f.id<=?", after.LastID, upper).Take(&anchor).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return filepage.ErrChanged
				}
				return err
			}
			if filepage.KeyHash(anchor.ID, anchor.IsFolder, anchor.Filename) != after.KeyHash {
				return filepage.ErrChanged
			}
			q = q.Where("f.is_folder<? OR (f.is_folder=? AND (f.filename>? OR (f.filename=? AND f.id>?)))", anchor.IsFolder, anchor.IsFolder, anchor.Filename, anchor.Filename, anchor.ID)
		}
		var rows []model.File
		if err := q.Order("f.is_folder DESC,f.filename ASC,f.id ASC").Limit(query.Limit + 1).Find(&rows).Error; err != nil {
			return err
		}
		result.HasMore = len(rows) > query.Limit
		if result.HasMore {
			rows = rows[:query.Limit]
		}
		result.Items = append(result.Items, rows...)
		if result.HasMore {
			last := rows[len(rows)-1]
			result.Checkpoint = filepage.Checkpoint{UpperID: upper, LastID: last.ID, KeyHash: filepage.KeyHash(last.ID, last.IsFolder, last.Filename)}
		}
		return nil
	})
	return result, err
}
