package service

import (
	"context"

	"cloudenest_go/internal/filepage"
)

func (s *FileService) SearchFilePage(ctx context.Context, uid int64, query filepage.SearchQuery, after filepage.Checkpoint) (filepage.Result, error) {
	if err := query.Validate(); err != nil {
		return filepage.Result{}, err
	}
	op, cancel := context.WithTimeout(ctx, filepage.Timeout)
	defer cancel()
	return s.fileRepo.SearchFilePage(op, uid, query, after)
}

func (s *FileService) ListFilePage(ctx context.Context, uid int64, query filepage.Query, after filepage.Checkpoint) (filepage.Result, error) {
	if err := query.Validate(); err != nil {
		return filepage.Result{}, err
	}
	op, cancel := context.WithTimeout(ctx, filepage.Timeout)
	defer cancel()
	if query.ParentID > 0 {
		allowed, err := s.canAccessFile(op, uid, query.ParentID, false)
		if err != nil {
			return filepage.Result{}, err
		}
		if !allowed {
			return filepage.Result{}, ErrFilePermissionDenied
		}
	}
	return s.fileRepo.ListFilePage(op, uid, query, after)
}
