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

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ApplyModelMigration executes only a newly revalidated version-two plan. The
// database must be offline to application writers: the advisory lock coordinates
// this executor, not arbitrary SQL sessions. DDL auto-commits; each exact
// postcondition is recorded separately and recoverable by a new resume plan.
func ApplyModelMigration(ctx context.Context, db *gorm.DB, plan ModelMigrationPlan) error {
	raw, err := json.Marshal(plan)
	if err != nil {
		return ErrModelMigration
	}
	if _, err := decodeStoredModelPlan(string(raw)); err != nil {
		return err
	}
	spec, err := loadModelMigrationSpec()
	if err != nil {
		return err
	}
	return db.WithContext(ctx).Connection(func(conn *gorm.DB) (result error) {
		conn = conn.Session(&gorm.Session{NewDB: true})
		var database, mode, charset, collation string
		var checks int
		if err := conn.Raw("SELECT DATABASE(),@@session.sql_mode,@@session.character_set_client,@@session.collation_connection,@@session.foreign_key_checks").Row().Scan(&database, &mode, &charset, &collation, &checks); err != nil {
			return err
		}
		if checks != 1 || database == "" {
			return ErrModelMigration
		}
		digest := sha256.Sum256([]byte(strings.ToLower(database)))
		lock := fmt.Sprintf("cn:model:%x", digest[:20])
		var acquired sql.NullInt64
		if err := conn.Raw("SELECT GET_LOCK(?,0)", lock).Row().Scan(&acquired); err != nil {
			return err
		}
		if !acquired.Valid || acquired.Int64 != 1 {
			return ErrModelMigrationBusy
		}
		defer func() {
			releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			clean := conn.WithContext(releaseCtx)
			err := clean.Exec("SET SESSION sql_mode=?,character_set_client=?,collation_connection=?", mode, charset, collation).Error
			var released sql.NullInt64
			lockErr := clean.Raw("SELECT RELEASE_LOCK(?)", lock).Row().Scan(&released)
			if err != nil || lockErr != nil || !released.Valid || released.Int64 != 1 {
				if sqlConn, ok := conn.Statement.ConnPool.(*sql.Conn); ok {
					_ = sqlConn.Raw(func(any) error { return driver.ErrBadConn })
				}
				result = errors.Join(result, errors.New("model migration connection cleanup failed; session discarded"))
			}
		}()
		// Rebuild under the lock, including data conflict checks. An edited plan
		// with a recomputed public digest still cannot supply arbitrary SQL/actions.
		fresh, err := PlanModelMigration(ctx, conn)
		if err != nil {
			return err
		}
		fresh.GeneratedAt, fresh.SHA256 = plan.GeneratedAt, plan.SHA256
		if !reflect.DeepEqual(fresh, plan) {
			return fmt.Errorf("%w: target, schema, journal or actions changed; review a new plan", ErrModelMigration)
		}
		if plan.Mode == "current" {
			return nil
		}
		journal, err := readModelMigrationJournal(conn)
		if err != nil {
			return err
		}
		if journal == nil {
			exists, err := validateModelJournalShape(conn)
			if err != nil {
				return err
			}
			if !exists {
				if err := conn.Exec(modelJournalDDL).Error; err != nil {
					return err
				}
			}
			if err := conn.Exec("INSERT INTO cloudnest_model_migration(version,program_checksum,plan_sha,plan_json,state,step) VALUES(?,?,?,?, 'applying',0)", ModelMigrationVersion, modelMigrationProgramSHA, plan.SHA256, string(raw)).Error; err != nil {
				return err
			}
			journal = &modelMigrationJournal{Version: ModelMigrationVersion, ProgramChecksum: modelMigrationProgramSHA, PlanSHA: plan.SHA256, PlanJSON: string(raw), State: "applying"}
		}
		for step := journal.Step; step < uint64(len(plan.Actions)); step++ {
			action := plan.Actions[step]
			if action.Kind == "seed" {
				// The history conversion and its version marker/checkpoint are one
				// transaction. No statement in this branch is DDL.
				err = conn.Transaction(func(tx *gorm.DB) error {
					if err := applyModelAction(tx, spec, action, database); err != nil {
						return err
					}
					return advanceModelJournal(tx, journal.PlanSHA, step)
				})
			} else {
				err = applyModelAction(conn, spec, action, database)
				if err == nil {
					err = advanceModelJournal(conn, journal.PlanSHA, step)
				}
			}
			if err != nil {
				return fmt.Errorf("model migration stopped at step %d (%s/%s); inspect and review a resume plan: %w", step, action.Kind, action.Table, err)
			}
		}
		tablesSHA, objectsSHA, err := modelManagedFingerprints(conn, spec, true)
		if err != nil {
			return err
		}
		updated := conn.Exec("UPDATE cloudnest_model_migration SET state='complete',tables_sha=?,objects_sha=? WHERE version=? AND program_checksum=? AND plan_sha=? AND state='applying' AND step=?", tablesSHA, objectsSHA, ModelMigrationVersion, modelMigrationProgramSHA, journal.PlanSHA, len(plan.Actions))
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return ErrModelMigration
		}
		return nil
	})
}

func advanceModelJournal(db *gorm.DB, planSHA string, step uint64) error {
	updated := db.Exec("UPDATE cloudnest_model_migration SET step=step+1 WHERE version=? AND program_checksum=? AND plan_sha=? AND state='applying' AND step=?", ModelMigrationVersion, modelMigrationProgramSHA, planSHA, step)
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected != 1 {
		return ErrModelMigration
	}
	return nil
}

func applyModelAction(db *gorm.DB, spec modelMigrationSpec, action ModelMigrationAction, database string) error {
	present, err := modelActionSatisfied(db, spec, action)
	if err != nil || present {
		return err
	}
	statements, err := renderModelAction(spec, action, database)
	if err != nil {
		return err
	}
	for _, s := range spec.Catalog.Statements {
		if "create_"+s.Kind == action.Kind && s.Name == action.Name && (s.Kind == "trigger" || s.Kind == "procedure") {
			if err := db.Exec("SET SESSION sql_mode=?,character_set_client=?,collation_connection=?", s.SQLMode, s.Charset, s.Collation).Error; err != nil {
				return err
			}
		}
	}
	// Duplicate-key errors may contain filenames/domains. Keep SQL/driver text
	// out of operator logs; the action number and subsequent read-only plan
	// identify the failed boundary without exposing business values.
	quiet := db.Session(&gorm.Session{Logger: db.Logger.LogMode(logger.Silent)})
	for _, statement := range statements {
		if err := quiet.Exec(statement).Error; err != nil {
			return errors.New("compiled model migration statement failed; original data was not repaired")
		}
	}
	present, err = modelActionSatisfied(db, spec, action)
	if err != nil {
		return err
	}
	if !present {
		return ErrModelMigrationDrift
	}
	return nil
}
