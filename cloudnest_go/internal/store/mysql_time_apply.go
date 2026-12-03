package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"cloudenest_go/internal/indexqueue"
	"cloudenest_go/model"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// Evidence references assert an operator-reviewed backup and stopped-writer
// boundary. They do not prove either condition; this is an offline tool, and its
// advisory lock coordinates only other invocations of this tool.
type MySQLTimeApplyRequest struct {
	Version                int           `json:"version"`
	Plan                   MySQLTimePlan `json:"plan"`
	BackupEvidence         string        `json:"backup_evidence"`
	StoppedWritersEvidence string        `json:"stopped_writers_evidence"`
}

// A receipt's complete canonical content is bound to an audit row in the same
// transaction as the cells and index generations. SHA256 is integrity, not a
// signature against an administrator who can rewrite both the database and file.
type MySQLTimeReceipt struct {
	Version      int                   `json:"version"`
	Kind         string                `json:"kind"`
	Request      MySQLTimeApplyRequest `json:"request"`
	ParentSHA256 string                `json:"parent_sha256"`
	AuditID      int64                 `json:"audit_id"`
	ExecutedAt   string                `json:"executed_at"`
	DatabaseUser string                `json:"database_user"`
	SHA256       string                `json:"sha256"`
}

var ErrMySQLTimeApply = errors.New("timestamp execution refused; verify the database journal before retrying")

func timeJSONHash(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func timeEvidence(value string) bool {
	return utf8.ValidString(value) && len(value) > 0 && len(value) <= 200 && strings.TrimSpace(value) == value && !strings.ContainsFunc(value, unicode.IsControl)
}

func validateTimeExecution(request MySQLTimeApplyRequest, dsn string) error {
	p := request.Plan
	digest := p.SHA256
	p.SHA256 = ""
	if request.Version != 1 || !timeEvidence(request.BackupEvidence) || !timeEvidence(request.StoppedWritersEvidence) || p.Version != 1 || p.GeneratedAt.IsZero() || digest == "" || digest != timeJSONHash(p) || len(p.Cells) == 0 || len(p.Cells) > MySQLTimePlanCellLimit {
		return ErrMySQLTimeApply
	}
	normalized, err := mysqlTimeDSN(dsn, time.Now())
	if err != nil {
		return ErrMySQLTimeApply
	}
	profile, err := mysqldriver.ParseDSN(normalized)
	if err != nil || profile.Loc.String() == "Local" || profile.DBName != p.Database || profile.Loc.String() != p.TargetZone || "'"+p.SessionZone+"'" != profile.Params["time_zone"] || p.ServerUUID == "" {
		return ErrMySQLTimeApply
	}
	previous := ""
	for _, c := range p.Cells {
		allowed := false
		for _, column := range mysqlTimePlanColumns[c.Table] {
			allowed = allowed || column == c.Column
		}
		// Numeric zero padding preserves the planner's table/id/column ordering.
		key := fmt.Sprintf("%s/%020d/%s", c.Table, c.RowID, c.Column)
		if !allowed || c.RowID <= 0 || !timeEvidence(c.Evidence) || (previous != "" && key <= previous) {
			return ErrMySQLTimeApply
		}
		previous = key
		if _, err := sourceTimeLocation(c.SourceZone); err != nil {
			return ErrMySQLTimeApply
		}
		if c.SourceOffset != nil {
			if _, err := parseTimeOffset(*c.SourceOffset); err != nil {
				return ErrMySQLTimeApply
			}
		}
		if c.Before == nil {
			if c.After != nil || c.Instant != nil || c.ResolvedSourceOffset != nil {
				return ErrMySQLTimeApply
			}
		} else {
			after, instant, offset, err := convertMySQLWallTime(*c.Before, c.MySQLTimeSelection, profile.Loc)
			if err != nil || c.After == nil || *c.After != after || c.Instant == nil || *c.Instant != instant || c.ResolvedSourceOffset == nil || *c.ResolvedSourceOffset != offset {
				return ErrMySQLTimeApply
			}
		}
	}
	return nil
}

// ApplyMySQLTime requires a separately reviewed request around a read-only plan.
// Repeating the identical request recovers the original receipt without updating
// cells or advancing index generations again, even after later business edits.
func ApplyMySQLTime(ctx context.Context, db *gorm.DB, dsn string, request MySQLTimeApplyRequest) (MySQLTimeReceipt, error) {
	if err := validateTimeExecution(request, dsn); err != nil {
		return MySQLTimeReceipt{}, err
	}
	return executeMySQLTime(ctx, db, request, nil)
}

// RollbackMySQLTime verifies the original database-bound receipt and compares
// every selected current value against its own after value before any writes.
func RollbackMySQLTime(ctx context.Context, db *gorm.DB, dsn string, receipt MySQLTimeReceipt) (MySQLTimeReceipt, error) {
	if err := validateTimeExecution(receipt.Request, dsn); err != nil {
		return MySQLTimeReceipt{}, err
	}
	digest := receipt.SHA256
	receipt.SHA256 = ""
	if receipt.Version != 1 || receipt.Kind != "apply" || receipt.ParentSHA256 != "" || receipt.AuditID <= 0 || digest == "" || digest != timeJSONHash(receipt) {
		return MySQLTimeReceipt{}, ErrMySQLTimeApply
	}
	receipt.SHA256 = digest
	return executeMySQLTime(ctx, db, receipt.Request, &receipt)
}

func executeMySQLTime(ctx context.Context, db *gorm.DB, request MySQLTimeApplyRequest, parent *MySQLTimeReceipt) (receipt MySQLTimeReceipt, err error) {
	err = db.WithContext(ctx).Connection(func(conn *gorm.DB) (result error) {
		conn = conn.Session(&gorm.Session{NewDB: true})
		var uuid, database, zone, actor string
		if err := conn.Raw("SELECT @@server_uuid,DATABASE(),@@session.time_zone,CURRENT_USER()").Row().Scan(&uuid, &database, &zone, &actor); err != nil {
			return err
		}
		p := request.Plan
		if uuid != p.ServerUUID || database != p.Database || zone != p.SessionZone {
			return ErrMySQLTimeApply
		}
		lock := fmt.Sprintf("cn:time:%x", sha256.Sum256([]byte(database)))[:63]
		var acquired sql.NullInt64
		if err := conn.Raw("SELECT GET_LOCK(?,0)", lock).Row().Scan(&acquired); err != nil {
			return err
		}
		if !acquired.Valid || acquired.Int64 != 1 {
			return ErrMySQLTimeApply
		}
		defer func() {
			clean, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var released sql.NullInt64
			if e := conn.WithContext(clean).Raw("SELECT RELEASE_LOCK(?)", lock).Row().Scan(&released); e != nil || !released.Valid || released.Int64 != 1 {
				if sc, ok := conn.Statement.ConnPool.(*sql.Conn); ok {
					_ = sc.Raw(func(any) error { return driver.ErrBadConn })
				}
				result = errors.Join(result, errors.New("timestamp lock cleanup failed; connection discarded; verify journal"))
			}
		}()
		return conn.Transaction(func(tx *gorm.DB) error {
			// Retain metadata locks and reject nontransactional outbox/audit
			// targets. No schema is created or altered by this executor.
			for _, table := range []string{"operation_log", "ai_index_job"} {
				if err := tx.Exec("SELECT 1 FROM `" + table + "` LIMIT 0").Error; err != nil {
					return err
				}
				var engine string
				if err := tx.Raw("SELECT engine FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=? AND table_type='BASE TABLE'", table).Scan(&engine).Error; err != nil {
					return err
				}
				if !strings.EqualFold(engine, "InnoDB") {
					return ErrMySQLTimeApply
				}
			}
			kind, key, parentSHA := "apply", timeJSONHash(request), ""
			if parent != nil {
				kind, key, parentSHA = "rollback", parent.SHA256, parent.SHA256
				var log model.OperationLog
				if err := tx.Raw("SELECT * FROM operation_log WHERE id=? FOR UPDATE", parent.AuditID).Scan(&log).Error; err != nil {
					return err
				}
				if log.ID != parent.AuditID || log.Action != "cn-time-apply" || log.Status != "success" || log.Detail != timeReceiptJournal(*parent, timeJSONHash(request)) {
					return ErrMySQLTimeApply
				}
			}
			var logs []model.OperationLog
			if err := tx.Raw("SELECT * FROM operation_log WHERE action=? AND detail LIKE ? ORDER BY id LIMIT 2 FOR UPDATE", "cn-time-"+kind, key+"|%").Scan(&logs).Error; err != nil {
				return err
			}
			if len(logs) > 1 {
				return ErrMySQLTimeApply
			}
			receipt = MySQLTimeReceipt{Version: 1, Kind: kind, Request: request, ParentSHA256: parentSHA, DatabaseUser: actor}
			if len(logs) == 1 {
				parts := strings.Split(logs[0].Detail, "|")
				if len(parts) != 4 || logs[0].Status != "success" || logs[0].Action != "cn-time-"+kind {
					return ErrMySQLTimeApply
				}
				receipt.AuditID, receipt.ExecutedAt = logs[0].ID, parts[2]
				receipt.SHA256 = timeJSONHash(receipt)
				if logs[0].Detail != timeReceiptJournal(receipt, key) {
					return ErrMySQLTimeApply
				}
				return nil
			}
			// Lock all selected rows before checking or changing any value. These
			// SELECTs also retain table metadata locks until transaction completion.
			for _, c := range p.Cells {
				var raw sql.NullString
				var isNull bool
				query := "SELECT `" + c.Column + "` IS NULL,DATE_FORMAT(`" + c.Column + "`,'%Y-%m-%d %H:%i:%s.%f') FROM `" + c.Table + "` WHERE id=? FOR UPDATE"
				if err := tx.Raw(query, c.RowID).Row().Scan(&isNull, &raw); err != nil {
					return err
				}
				expected := c.Before
				if parent != nil {
					expected = c.After
				}
				if isNull == raw.Valid || (expected == nil) != isNull || (expected != nil && raw.String != *expected) {
					return ErrMySQLTimeApply
				}
				if err := validateTimeColumn(tx, c); err != nil {
					return err
				}
				if c.Table == "operation_log" {
					var action string
					if err := tx.Raw("SELECT action FROM operation_log WHERE id=?", c.RowID).Scan(&action).Error; err != nil {
						return err
					}
					if strings.HasPrefix(action, "cn-time-") {
						return ErrMySQLTimeApply
					}
				}
			}
			for start := 0; start < len(p.Cells); {
				end := start + 1
				for end < len(p.Cells) && p.Cells[end].Table == p.Cells[start].Table && p.Cells[end].RowID == p.Cells[start].RowID {
					end++
				}
				if err := writeTimeRow(tx, p.Cells[start:end], parent != nil); err != nil {
					return err
				}
				start = end
			}
			var at string
			if err := tx.Raw("SELECT DATE_FORMAT(UTC_TIMESTAMP(6),'%Y-%m-%dT%H:%i:%s.%fZ')").Row().Scan(&at); err != nil {
				return err
			}
			receipt.ExecutedAt = at
			audit := model.OperationLog{Action: "cn-time-" + kind, Status: "success", Detail: "pending"}
			if err := tx.Create(&audit).Error; err != nil {
				return err
			}
			if audit.ID <= 0 {
				return ErrMySQLTimeApply
			}
			receipt.AuditID = audit.ID
			receipt.SHA256 = timeJSONHash(receipt)
			detail := timeReceiptJournal(receipt, key)
			if err := tx.Exec("UPDATE operation_log SET detail=? WHERE id=?", detail, audit.ID).Error; err != nil {
				return err
			}
			var saved model.OperationLog
			if err := tx.Raw("SELECT * FROM operation_log WHERE id=?", audit.ID).Scan(&saved).Error; err != nil {
				return err
			}
			if saved.ID != audit.ID || saved.Action != audit.Action || saved.Status != "success" || saved.Detail != detail {
				return ErrMySQLTimeApply
			}
			return nil
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	})
	if err != nil {
		return MySQLTimeReceipt{}, err
	}
	return receipt, nil
}

func timeReceiptJournal(r MySQLTimeReceipt, key string) string {
	return key + "|" + r.SHA256 + "|" + r.ExecutedAt + "|" + timeJSONHash(r.DatabaseUser)
}

func validateTimeColumn(tx *gorm.DB, c MySQLTimePlannedCell) error {
	var definitions []MySQLTimeColumn
	if err := tx.Raw(`SELECT table_name,column_name,data_type,column_type,datetime_precision,is_nullable,column_default,extra FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name=? AND column_name=?`, c.Table, c.Column).Scan(&definitions).Error; err != nil {
		return err
	}
	if len(definitions) != 1 || !reflect.DeepEqual(definitions[0], c.Definition) || c.Definition.DataType != "datetime" || c.Definition.Precision == nil || *c.Definition.Precision < 0 || *c.Definition.Precision > 6 || strings.Contains(strings.ToUpper(c.Definition.Extra), "VIRTUAL") || strings.Contains(strings.ToUpper(c.Definition.Extra), "STORED GENERATED") {
		return ErrMySQLTimeApply
	}
	var engine, idType string
	var primary []string
	if err := tx.Raw("SELECT engine FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=? AND table_type='BASE TABLE'", c.Table).Scan(&engine).Error; err != nil {
		return err
	}
	if err := tx.Raw("SELECT column_name FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name=? AND index_name='PRIMARY' ORDER BY seq_in_index", c.Table).Scan(&primary).Error; err != nil {
		return err
	}
	if err := tx.Raw("SELECT data_type FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name=? AND column_name='id'", c.Table).Scan(&idType).Error; err != nil {
		return err
	}
	if !strings.EqualFold(engine, "InnoDB") || len(primary) != 1 || primary[0] != "id" {
		return ErrMySQLTimeApply
	}
	switch idType {
	case "tinyint", "smallint", "mediumint", "int", "bigint":
	default:
		return ErrMySQLTimeApply
	}
	return nil
}

func writeTimeRow(tx *gorm.DB, cells []MySQLTimePlannedCell, rollback bool) error {
	first := cells[0]
	var sets []string
	var args []any
	selected := map[string]bool{}
	changed := false
	for _, c := range cells {
		selected[c.Column] = true
		sets = append(sets, "`"+c.Column+"`=?")
		value := c.After
		if rollback {
			value = c.Before
		}
		args = append(args, value)
		changed = changed || !reflect.DeepEqual(c.Before, c.After)
	}
	// Suppress ALL unselected ON UPDATE fields, including fields outside the
	// legacy whitelist. Names read from metadata must be safely quoted.
	var automatic []string
	if err := tx.Raw("SELECT column_name FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name=? AND LOWER(extra) LIKE '%on update%' ORDER BY ordinal_position", first.Table).Scan(&automatic).Error; err != nil {
		return err
	}
	for _, column := range automatic {
		if !selected[column] {
			quoted := "`" + strings.ReplaceAll(column, "`", "``") + "`"
			sets = append(sets, quoted+"="+quoted)
		}
	}
	args = append(args, first.RowID)
	if err := tx.Exec("UPDATE `"+first.Table+"` SET "+strings.Join(sets, ",")+" WHERE id=?", args...).Error; err != nil {
		return err
	}
	for _, c := range cells {
		var raw sql.NullString
		var isNull bool
		if err := tx.Raw("SELECT `"+c.Column+"` IS NULL,DATE_FORMAT(`"+c.Column+"`,'%Y-%m-%d %H:%i:%s.%f') FROM `"+c.Table+"` WHERE id=?", c.RowID).Row().Scan(&isNull, &raw); err != nil {
			return err
		}
		wanted := c.After
		if rollback {
			wanted = c.Before
		}
		if isNull == raw.Valid || (wanted == nil) != isNull || (wanted != nil && raw.String != *wanted) {
			return ErrMySQLTimeApply
		}
	}
	if changed && first.Table == "file" {
		var f model.File
		if err := tx.First(&f, first.RowID).Error; err != nil {
			return err
		}
		if f.IsFolder == 0 && f.IsDeleted == 0 && f.StorageID != nil {
			return indexqueue.Enqueue(tx, f.ID, true)
		}
	}
	return nil
}
