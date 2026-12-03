package contract

import (
	"context"

	"cloudenest_go/internal/filepage"
	"cloudenest_go/model"
)

// FileShareListRow adds a name only while the sharer still has read access.
type FileShareListRow struct {
	model.Share `gorm:"embedded"`
	FileName    *string `json:"file_name"`
}

// FileSearchQuery 定义文件检索参数。
type FileSearchQuery struct {
	ParentID  int64
	Name      string
	FileType  string
	MediaKind string
	StartTime string
	EndTime   string
	Page      int
	Limit     int
}

// BatchDownloadEntry 定义批量下载可用条目。
type BatchDownloadEntry struct {
	File          model.File
	IsFolderZip   bool
	StoragePath   string
	FolderEntries []FolderZipEntry
}

type FolderZipEntry struct {
	StorageID   int64
	RelPath     string
	StoragePath string
	IsDir       bool
}

// FileOperationLogQuery 定义操作日志查询参数。
type FileOperationLogQuery struct {
	Action     string
	Status     string
	StartTime  string
	EndTime    string
	Page       int
	Limit      int
	All        int
	SnapshotID int64
}

type OperationLogCursorQuery struct {
	FileOperationLogQuery
	BeforeID int64
	AfterID  int64
}

type OperationLogCursorPage struct {
	Items        []model.OperationLog
	Total        int64
	SnapshotID   int64
	NextBeforeID int64
	NextAfterID  int64
}

// UploadCommit reports whether this request's unique candidate can be discarded.
// An uncertain commit leaves it retained for reconciliation.
type UploadCommit struct {
	File                model.File
	CandidateDisposable bool
	Replayed            bool
}

// FileRepository 定义 File 模块核心查询访问接口。
type FileRepository interface {
	SearchFiles(ctx context.Context, uid int64, q FileSearchQuery) ([]model.File, int64, error)
	SearchFilePage(context.Context, int64, filepage.SearchQuery, filepage.Checkpoint) (filepage.Result, error)
	ResolveValidShare(ctx context.Context, code string) (model.Share, model.File, error)
	AdmitShareDownload(ctx context.Context, share model.Share, file model.File) error
	CollectBatchDownloadEntries(ctx context.Context, uid int64, fileIDs []int64) ([]BatchDownloadEntry, error)
	ListFiles(ctx context.Context, uid int64, parentID int64) ([]model.File, error)
	ListFilePage(context.Context, int64, filepage.Query, filepage.Checkpoint) (filepage.Result, error)
	ListRecycleBin(ctx context.Context, uid int64) ([]model.File, error)
	CanAccessFile(ctx context.Context, userID int64, fileID int64, requireWrite bool) (bool, error)
	GetActiveFileByID(ctx context.Context, fileID int64) (model.File, error)
	// ResolveFileVersion returns authorized metadata only; physical readers must pin it.
	ResolveFileVersion(ctx context.Context, uid, fileID int64, version int) (model.File, model.Storage, error)
	ResolveVersionUploadTarget(ctx context.Context, uid, fileID int64, baseVersion int) (model.File, error)
	GetStorageByID(ctx context.Context, storageID int64) (model.Storage, error)
	CollectFolderZipEntries(ctx context.Context, uid, rootID int64) ([]FolderZipEntry, error)
	GetSystemSettingByKey(ctx context.Context, key string) (model.SystemSetting, error)
	GetTransferRateSettings(ctx context.Context, uid int64) ([]model.SystemSetting, error)
	CreateFolderRecord(ctx context.Context, uid int64, name string, parentID int64, clientIP string) (model.File, error)
	RenameFile(ctx context.Context, uid, fileID int64, name string, clientIP string) (model.File, error)
	CountActiveChildren(ctx context.Context, parentID int64) (int64, error)
	SoftDeleteFileWithLivePhotoCleanup(ctx context.Context, uid, fileID int64, clientIP string) error
	MoveFiles(ctx context.Context, uid int64, fileIDs []int64, targetParentID int64, clientIP string) ([]int64, error)
	CopyFiles(ctx context.Context, uid int64, fileIDs []int64, targetParentID int64, clientIP string) ([]int64, error)
	RestoreFromRecycleBin(ctx context.Context, uid int64, fileID int64, clientIP string) (model.File, error)
	PermanentDeleteFromRecycleBin(ctx context.Context, uid int64, fileID int64, clientIP string) error
	GetUploadTaskByUploadID(ctx context.Context, uid int64, uploadID string) (model.UploadTask, error)
	GetUploadTaskAndUploadedChunkIndexes(ctx context.Context, userID int64, uploadID string) (model.UploadTask, []int, error)
	// replay is non-nil only for an owner-scoped idempotent initialization.
	CreateUploadTask(ctx context.Context, task model.UploadTask, replay *UploadInitialization) error
	CancelUploadInitialization(ctx context.Context, uid int64, key, clientIP string) (UploadInitializationCancellation, error)
	CancelUploadTask(ctx context.Context, uid int64, uploadID, clientIP string) error
	ControlUploadTask(ctx context.Context, uid int64, uploadID string, expectedEpoch int64, paused bool, clientIP string) (model.UploadTask, error)
	UpsertUploadChunkAndRefreshProgress(ctx context.Context, taskID int64, uploadID string, chunkIndex int, chunkSize int64, chunkPath, chunkRoot, sha256, md5, artifactToken string) (ChunkCommit, error)
	ListDoneUploadChunks(ctx context.Context, uploadID string) ([]model.UploadChunk, error)
	CompleteUploadPersist(ctx context.Context, uid int64, parentID int64, uploadID string, task model.UploadTask, totalChunks int, storagePath, storageRoot string, mergedSize int64, fileHash, artifactToken string, clientIP string) (UploadCommit, error)
	CreateShare(ctx context.Context, share model.Share, clientIP string) (model.Share, error)
	CreateOperationLog(ctx context.Context, userID int64, fileID *int64, action string, status string, detail string, clientIP string) error
	ListShares(ctx context.Context, uid int64) ([]FileShareListRow, error)
	RevokeShare(ctx context.Context, uid int64, code string, clientIP string) error
	ListOperationLogs(ctx context.Context, uid int64, isAdmin bool, q FileOperationLogQuery) ([]model.OperationLog, int64, error)
	ListOperationLogCursor(ctx context.Context, uid int64, isAdmin bool, q OperationLogCursorQuery) (OperationLogCursorPage, error)
	ExportOperationLogs(ctx context.Context, uid int64, isAdmin bool, q FileOperationLogQuery) ([]model.OperationLog, error)
	FindLivePhotoAutoBindCandidate(ctx context.Context, parentID, ownerID, excludeID int64, baseName string, needVideo bool) (*model.File, error)
	CreateLivePhotoAutoBindIfAbsent(ctx context.Context, userID int64, imageID int64, videoID int64, clientIP string) error
}
