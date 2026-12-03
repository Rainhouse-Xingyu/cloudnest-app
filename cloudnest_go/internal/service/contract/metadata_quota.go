package contract

import "errors"

var ErrMetadataQuotaExceeded = errors.New("metadata quantity quota exceeded")

type MetadataResource string

const (
	FileEntries         MetadataResource = "file_entries"
	FileVersions        MetadataResource = "file_versions"
	RetainedUploadTasks MetadataResource = "retained_upload_tasks"
	ActiveUploadTasks   MetadataResource = "active_upload_tasks"
)

type MetadataQuantityLimit struct {
	Resource         MetadataResource
	Key              string
	Default, Maximum int64
}

// Limits apply separately to each user, not to the whole installation. Return
// a fresh slice so callers cannot mutate the process-wide policy definitions.
func MetadataQuantityLimits() []MetadataQuantityLimit {
	return []MetadataQuantityLimit{
		{FileEntries, "storage_max_file_entries", 100000, 1000000},
		{FileVersions, "storage_max_file_versions", 500000, 10000000},
		{RetainedUploadTasks, "upload_max_retained_tasks", 100000, 1000000},
		{ActiveUploadTasks, "upload_max_active_tasks", 128, 10000},
	}
}

func MetadataQuantitySetting(key string) (MetadataQuantityLimit, bool) {
	for _, limit := range MetadataQuantityLimits() {
		if limit.Key == key {
			return limit, true
		}
	}
	return MetadataQuantityLimit{}, false
}

type MetadataQuotaError struct{ Resource MetadataResource }

func (e *MetadataQuotaError) Error() string { return ErrMetadataQuotaExceeded.Error() }
func (e *MetadataQuotaError) Unwrap() error { return ErrMetadataQuotaExceeded }
