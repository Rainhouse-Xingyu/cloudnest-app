package store

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"gorm.io/gorm"
)

const modelJournalTable = "cloudnest_model_migration"
const modelJournalDDL = "CREATE TABLE cloudnest_model_migration (version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,program_checksum CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,plan_sha CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,plan_json LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,state VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,step BIGINT UNSIGNED NOT NULL DEFAULT 0,tables_sha CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',objects_sha CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

type modelMigrationJournal struct {
	Version, ProgramChecksum, PlanSHA, PlanJSON, State, TablesSHA, ObjectsSHA string
	Step                                                                      uint64
}

func validateModelJournalShape(db *gorm.DB) (bool, error) {
	shape, err := readModelTable(db, modelJournalTable)
	if err != nil || shape == nil {
		return false, err
	}
	var columns []struct {
		ColumnName, ColumnType, IsNullable, CollationName, Extra string
		ColumnDefault                                            sql.NullString
	}
	if err := db.Raw("SELECT column_name,column_type,is_nullable,COALESCE(collation_name,'') AS collation_name,column_default,extra FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name=? ORDER BY ordinal_position", modelJournalTable).Scan(&columns).Error; err != nil {
		return false, err
	}
	wanted := map[string][2]string{"version": {"varchar(64)", "ascii_bin"}, "program_checksum": {"char(64)", "ascii_bin"}, "plan_sha": {"char(64)", "ascii_bin"}, "plan_json": {"longtext", "utf8mb4_bin"}, "state": {"varchar(16)", "ascii_bin"}, "step": {"bigint unsigned", ""}, "tables_sha": {"char(64)", "ascii_bin"}, "objects_sha": {"char(64)", "ascii_bin"}, "created_at": {"datetime(6)", ""}, "updated_at": {"datetime(6)", ""}}
	if len(columns) != len(wanted) || len(shape.Keys) != 1 || shape.Keys["PRIMARY"] != "PRIMARY KEY (`version`)" || len(shape.Constraints) != 0 {
		return false, ErrModelMigrationDrift
	}
	for _, column := range columns {
		target, ok := wanted[column.ColumnName]
		if !ok || column.ColumnType != target[0] || column.IsNullable != "NO" || column.CollationName != target[1] {
			return false, ErrModelMigrationDrift
		}
		wantedDefault, wantedExtra := sql.NullString{}, ""
		switch column.ColumnName {
		case "step":
			wantedDefault = sql.NullString{String: "0", Valid: true}
		case "tables_sha", "objects_sha":
			wantedDefault = sql.NullString{String: "", Valid: true}
		case "created_at", "updated_at":
			wantedDefault = sql.NullString{String: "current_timestamp(6)", Valid: true}
			wantedExtra = "default_generated"
			if column.ColumnName == "updated_at" {
				wantedExtra += " on update current_timestamp(6)"
			}
		}
		if column.ColumnDefault.Valid != wantedDefault.Valid || strings.ToLower(column.ColumnDefault.String) != wantedDefault.String || strings.ToLower(column.Extra) != wantedExtra {
			return false, ErrModelMigrationDrift
		}
	}
	return true, nil
}

func readModelMigrationJournal(db *gorm.DB) (*modelMigrationJournal, error) {
	exists, err := validateModelJournalShape(db)
	if err != nil || !exists {
		return nil, err
	}
	rows, err := db.Raw("SELECT version,program_checksum,plan_sha,LEFT(CAST(plan_json AS BINARY),1048577),OCTET_LENGTH(plan_json),state,step,tables_sha,objects_sha FROM cloudnest_model_migration ORDER BY version LIMIT 2").Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var row modelMigrationJournal
	var size int64
	if err := rows.Scan(&row.Version, &row.ProgramChecksum, &row.PlanSHA, &row.PlanJSON, &size, &row.State, &row.Step, &row.TablesSHA, &row.ObjectsSHA); err != nil {
		return nil, err
	}
	if size > 1<<20 || rows.Next() {
		return nil, ErrModelMigration
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if row.Version != ModelMigrationVersion || row.ProgramChecksum != modelMigrationProgramSHA || len(row.PlanSHA) != 64 || (row.State != "applying" && row.State != "complete") {
		return nil, ErrModelMigrationDrift
	}
	plan, err := decodeStoredModelPlan(row.PlanJSON)
	if err != nil || plan.Mode != "migrate" || plan.JournalStep != 0 || plan.JournalPlanSHA != "" || plan.SHA256 != row.PlanSHA || row.Step > uint64(len(plan.Actions)) {
		return nil, ErrModelMigration
	}
	if row.State == "complete" && (row.Step != uint64(len(plan.Actions)) || len(row.TablesSHA) != 64 || len(row.ObjectsSHA) != 64) {
		return nil, ErrModelMigration
	}
	return &row, nil
}

func DecodeModelMigrationPlan(input io.Reader) (ModelMigrationPlan, error) {
	raw, err := io.ReadAll(io.LimitReader(input, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return ModelMigrationPlan{}, ErrModelMigration
	}
	return decodeStoredModelPlan(string(raw))
}

func decodeStoredModelPlan(raw string) (ModelMigrationPlan, error) {
	if len(raw) == 0 || len(raw) > 1<<20 {
		return ModelMigrationPlan{}, ErrModelMigration
	}
	decoder := json.NewDecoder(bytes.NewBufferString(raw))
	decoder.DisallowUnknownFields()
	var plan ModelMigrationPlan
	if decoder.Decode(&plan) != nil || decoder.Decode(new(any)) != io.EOF || plan.FormatVersion != 2 || plan.Version != ModelMigrationVersion || plan.ProgramChecksum != modelMigrationProgramSHA || plan.CatalogChecksum != modelSchemaV1Checksum || len(plan.Actions) > 256 || len(plan.SHA256) != 64 {
		return ModelMigrationPlan{}, ErrModelMigration
	}
	if plan.Mode != "migrate" && plan.Mode != "resume" && plan.Mode != "current" {
		return ModelMigrationPlan{}, ErrModelMigration
	}
	digest, err := modelPlanDigest(plan)
	if err != nil || digest != plan.SHA256 {
		return ModelMigrationPlan{}, ErrModelMigration
	}
	return plan, nil
}

func checkModelMigrationCompleted(db *gorm.DB, spec modelMigrationSpec, journal modelMigrationJournal, objects bool) error {
	if journal.State != "complete" {
		return fmt.Errorf("%w: model migration is incomplete; review a resume plan", ErrModelMigration)
	}
	tablesSHA, objectsSHA, err := modelManagedFingerprints(db, spec, objects)
	if err != nil {
		return err
	}
	if tablesSHA != journal.TablesSHA || objects && objectsSHA != journal.ObjectsSHA {
		return ErrModelMigrationDrift
	}
	return nil
}

// Read-only startup gate. Table metadata is visible with runtime SELECT rights;
// the Agent verifier separately checks named trigger bodies without granting
// TRIGGER/DDL privilege to the runtime account.
func CheckModelMigrationReady(db *gorm.DB) error {
	journal, err := readModelMigrationJournal(db)
	if err != nil {
		return err
	}
	if journal == nil {
		return fmt.Errorf("%w: model version ledger missing; review and apply an explicit model migration plan", ErrModelMigration)
	}
	spec, err := loadModelMigrationSpec()
	if err != nil {
		return err
	}
	return checkModelMigrationCompleted(db, spec, *journal, false)
}
