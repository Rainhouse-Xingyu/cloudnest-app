package handler

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"cloudenest_go/internal/blob"
	"cloudenest_go/internal/service/contract"
	"cloudenest_go/internal/transfer"
	"cloudenest_go/model"
	"github.com/gin-gonic/gin"
)

const privateDownloadCache = "private, no-store, no-transform"

func clearDownloadIdentity(h http.Header) {
	for _, key := range []string{"ETag", "Repr-Digest", "Content-Digest", "Last-Modified"} {
		h.Del(key)
	}
}

// storage is authorized metadata for a pinned immutable source. Generated
// archives/thumbnails pass nil and are hashed through the exact served FD.
func (h *FileHandler) sendFileWithRateLimit(c *gin.Context, path, name string, rate int64, storage *model.Storage, admit func(context.Context) error) error {
	if rate <= 0 {
		return contract.ErrRatePolicy
	}
	// Generated private files need the same bounded verification IO as pinned
	// objects. Release after hashing, before the potentially slow network body.
	var release func()
	if storage == nil {
		var err error
		release, err = blob.AcquireVerificationIO(c.Request.Context())
		if err != nil {
			return err
		}
		defer func() {
			if release != nil {
				release()
			}
		}()
	}
	var file *os.File
	var digest string
	var err error
	if storage != nil {
		var pinned model.Storage
		file, pinned, err = blob.OpenPinnedStorage(c.Request.Context(), *storage)
		digest = strings.ToLower(pinned.FileHash)
	} else {
		var before os.FileInfo
		before, err = os.Lstat(path)
		if err == nil && !before.Mode().IsRegular() {
			err = contract.ErrStorageIntegrity
		}
		if err == nil {
			file, err = os.Open(path)
		}
		if err == nil {
			var after os.FileInfo
			after, err = file.Stat()
			if err == nil && !os.SameFile(before, after) {
				err = contract.ErrStorageIntegrity
			}
			if err != nil {
				_ = file.Close()
			}
		}
	}
	if err != nil {
		return err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return err
	}
	if !stat.Mode().IsRegular() {
		return contract.ErrStorageIntegrity
	}
	if storage == nil {
		hash := sha256.New()
		n, err := io.CopyBuffer(hash, &uploadContextReader{ctx: c.Request.Context(), in: file}, make([]byte, 64<<10))
		if err != nil {
			return err
		}
		if n != stat.Size() {
			return contract.ErrStorageIntegrity
		}
		digest = hex.EncodeToString(hash.Sum(nil))
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return err
		}
		release()
		release = nil
	}
	return h.serveFileIdentity(c, file, digest, name, rate, admit)
}

func (h *FileHandler) sendArchiveWithRateLimit(c *gin.Context, a *transfer.Handle, name string, rate int64, admit func(context.Context) error) error {
	file, digest, err := a.ArchiveReader()
	if err != nil {
		return err
	}
	original := c.Request
	c.Request = c.Request.Clone(a.Context())
	defer func() { c.Request = original }()
	err = h.serveFileIdentity(c, file, digest, name, rate, admit)
	if err != nil {
		if cause := context.Cause(a.Context()); cause != nil {
			return cause
		}
	}
	return err
}

func (h *FileHandler) serveFileIdentity(c *gin.Context, file *os.File, digest, name string, rate int64, admit func(context.Context) error) error {
	if rate <= 0 {
		return contract.ErrRatePolicy
	}
	stat, err := file.Stat()
	if err != nil {
		return err
	}
	sum, err := hex.DecodeString(digest)
	if err != nil || len(sum) != sha256.Size {
		return contract.ErrStorageIntegrity
	}
	tag := `"sha256-` + digest + `"`
	c.Header("ETag", tag)
	c.Header("Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(sum)+":")
	c.Header("Cache-Control", privateDownloadCache)
	if c.Writer.Header().Get("Content-Disposition") == "" {
		c.Header("Content-Disposition", `attachment; filename="`+sanitizeFileName(name)+`"`)
	}
	req := c.Request
	if values := req.Header.Values("If-Range"); len(values) > 0 && (len(values) != 1 || strings.TrimSpace(values[0]) != tag) {
		// A filesystem timestamp is not a strong validator for a mutable file URL:
		// different versions can be created within the same second. Restart safely.
		req = req.Clone(req.Context())
		req.Header.Del("Range")
	}
	original := c.Writer
	writer := &pacedResponseWriter{ResponseWriter: original, admitDownload: admit, pacer: transferPacer{ctx: c.Request.Context(), rate: rate, start: time.Now()}}
	c.Writer = writer
	defer func() { c.Writer = original }()
	http.ServeContent(writer, req, sanitizeFileName(name), stat.ModTime(), file)
	return writer.finish()
}

func (h *FileHandler) sendPreviewJSON(c *gin.Context, rate int64, value any) error {
	c.Header("Cache-Control", privateDownloadCache)
	original := c.Writer
	writer := &pacedResponseWriter{ResponseWriter: original, pacer: transferPacer{ctx: c.Request.Context(), rate: rate, start: time.Now()}}
	c.Writer = writer
	defer func() { c.Writer = original }()
	c.JSON(http.StatusOK, value)
	return writer.finish()
}
