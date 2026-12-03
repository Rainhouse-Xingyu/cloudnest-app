package quota

import (
	"strconv"
	"strings"

	"cloudenest_go/internal/service/contract"
	"cloudenest_go/model"
	"gorm.io/gorm"
)

// CheckMetadata is called after allocation, before commit, while holding this
// user's allocation lock and the shared policy lock. File/version allocation
// uses the user ledger; task insertion uses its post-insert quantity namespace
// in READ COMMITTED so pre-allocation cancellation can bypass a held ledger.
// Only dimensions that actually
// grow are checked. Existing excess data is retained; rename, recycle restore,
// pause/resume, existing cancellation and receipt replay do not allocate rows.
// Cached usage counters are never an authority. Probe at most limit+1 rows.
func CheckMetadata(tx *gorm.DB, uid int64, resources ...contract.MetadataResource) error {
	if uid <= 0 {
		return contract.ErrForbidden
	}
	limits := make([]contract.MetadataQuantityLimit, 0, len(resources))
	keys := make([]string, 0, len(resources))
	seen := map[contract.MetadataResource]bool{}
	for _, resource := range resources {
		if seen[resource] {
			continue
		}
		seen[resource] = true
		found := false
		for _, limit := range contract.MetadataQuantityLimits() {
			if limit.Resource == resource {
				limits = append(limits, limit)
				keys = append(keys, limit.Key)
				found = true
				break
			}
		}
		if !found {
			return contract.ErrQuotaAccounting
		}
	}
	if len(limits) == 0 {
		return nil
	}
	var rows []model.SystemSetting
	if err := tx.Where("setting_key IN ?", keys).Find(&rows).Error; err != nil {
		return contract.ErrQuotaAccounting
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		if _, duplicate := values[row.SettingKey]; duplicate {
			return contract.ErrQuotaAccounting
		}
		values[row.SettingKey] = row.SettingValue
	}
	for _, policy := range limits {
		limit := policy.Default
		if raw, present := values[policy.Key]; present {
			var err error
			limit, err = strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			if err != nil || limit < 1 || limit > policy.Maximum {
				return contract.ErrQuotaAccounting
			}
		}
		var probe *gorm.DB
		// Each subquery is bounded before COUNT. Retained task accounting charges
		// both the initiator and the version target owner (once per user).
		switch policy.Resource {
		case contract.FileEntries:
			probe = tx.Model(&model.File{}).Select("id").Where("user_id=?", uid)
		case contract.FileVersions:
			probe = tx.Table("file_version v").Select("v.id").Joins("JOIN file f ON f.id=v.file_id").Where("f.user_id=?", uid)
		case contract.RetainedUploadTasks, contract.ActiveUploadTasks:
			probe = tx.Model(&model.UploadTask{}).Select("id").Where("(user_id=? OR quota_user_id=?)", uid, uid)
			if policy.Resource == contract.ActiveUploadTasks {
				probe = probe.Where("status IN (0,2) AND expires_at>UTC_TIMESTAMP(6)")
			}
		default:
			return contract.ErrQuotaAccounting
		}
		var count int64
		if err := tx.Table("(?) AS quantity_probe", probe.Limit(int(limit+1))).Count(&count).Error; err != nil {
			return contract.ErrQuotaAccounting
		}
		if count > limit {
			return &contract.MetadataQuotaError{Resource: policy.Resource}
		}
	}
	return nil
}
