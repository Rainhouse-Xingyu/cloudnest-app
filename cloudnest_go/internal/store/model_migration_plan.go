package store

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

type ModelMigrationAction struct {
	Kind  string   `json:"kind"`
	Table string   `json:"table,omitempty"`
	Name  string   `json:"name,omitempty"`
	Add   []string `json:"add,omitempty"`
	Drop  []string `json:"drop,omitempty"`
}

// Unlike the version-one inspection artifact, this plan is a write intent.
// Apply revalidates the target and derives SQL from the compiled catalog; the
// caller's review SQL is never an executable authority.
type ModelMigrationPlan struct {
	FormatVersion   int                    `json:"format_version"`
	GeneratedAt     time.Time              `json:"generated_at"`
	Version         string                 `json:"version"`
	ProgramChecksum string                 `json:"program_checksum"`
	CatalogChecksum string                 `json:"catalog_checksum"`
	ServerUUID      string                 `json:"server_uuid"`
	ServerVersion   string                 `json:"server_version"`
	Database        string                 `json:"database"`
	DatabaseUser    string                 `json:"database_user"`
	BeforeSchemaSHA string                 `json:"before_schema_sha256"`
	Mode            string                 `json:"mode"`
	JournalPlanSHA  string                 `json:"journal_plan_sha,omitempty"`
	JournalStep     uint64                 `json:"journal_step"`
	Actions         []ModelMigrationAction `json:"actions"`
	ReviewSQL       []string               `json:"review_sql"`
	SHA256          string                 `json:"sha256,omitempty"`
	Note            string                 `json:"note"`
}

func modelPlanDigest(plan ModelMigrationPlan) (string, error) {
	plan.SHA256 = ""
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

func modelExtraAllowed(table, kind, name string) bool {
	switch table + "/" + kind + "/" + name {
	case "file/column/cn_active_scope_v1", "file/column/cn_active_name_v1", "file/key/uq_file_active_name_v1", "file/key/idx_cn_file_storage_v1", "file/constraint/cn_file_scalar_v1", "file/constraint/cn_file_storage_v1", "file_version/key/idx_cn_version_storage_v1", "file_version/constraint/cn_version_storage_v1":
		return true
	}
	return false
}

func buildModelActions(db *gorm.DB, spec modelMigrationSpec) ([]ModelMigrationAction, error) {
	actions := []ModelMigrationAction{}
	var frpSwaps []ModelMigrationAction
	if err := checkModelExtensions(db); err != nil {
		return nil, err
	}
	for _, statement := range spec.Catalog.Statements {
		if statement.Kind != "table" {
			continue
		}
		wanted := spec.Tables[statement.Name]
		actual, err := readModelTable(db, statement.Name)
		if err != nil {
			return nil, err
		}
		if actual == nil {
			actions = append(actions, ModelMigrationAction{Kind: "create_table", Table: statement.Name})
			continue
		}
		if actual.Tail != wanted.Tail {
			return nil, fmt.Errorf("%w: table options %s", ErrModelMigrationDrift, statement.Name)
		}
		for name, definition := range actual.Columns {
			if target, ok := wanted.Columns[name]; ok {
				if !modelColumnMatches(statement.Name, name, definition, target) && !(statement.Name == "upload_task" && name == "status" && spec.LegacyColumns[statement.Name][name][definition]) {
					return nil, fmt.Errorf("%w: column %s.%s", ErrModelMigrationDrift, statement.Name, name)
				}
			} else if !modelExtraAllowed(statement.Name, "column", name) {
				return nil, fmt.Errorf("%w: unknown column %s.%s", ErrModelMigrationDrift, statement.Name, name)
			}
		}
		for _, name := range wanted.Order {
			definition, exists := actual.Columns[name]
			if !exists {
				actions = append(actions, ModelMigrationAction{Kind: "add_column", Table: statement.Name, Name: name})
			} else if !modelColumnMatches(statement.Name, name, definition, wanted.Columns[name]) {
				actions = append(actions, ModelMigrationAction{Kind: "column_comment", Table: statement.Name, Name: name})
			}
		}
		for name, definition := range actual.Keys {
			if target, ok := wanted.Keys[name]; ok {
				if target != definition {
					return nil, fmt.Errorf("%w: index %s.%s", ErrModelMigrationDrift, statement.Name, name)
				}
				continue
			}
			legacy := false
			if statement.Name == "frp_mapping" {
				for _, old := range spec.Program.LegacyFRPIndexes {
					if old.Name == name && old.Definition == definition {
						legacy = true
					}
				}
			}
			if !legacy && !modelExtraAllowed(statement.Name, "key", name) {
				return nil, fmt.Errorf("%w: unknown index %s.%s", ErrModelMigrationDrift, statement.Name, name)
			}
		}
		for name, definition := range actual.Constraints {
			if target, ok := wanted.Constraints[name]; ok {
				if target != definition {
					return nil, ErrModelMigrationDrift
				}
			} else if !modelExtraAllowed(statement.Name, "constraint", name) {
				return nil, fmt.Errorf("%w: unknown constraint %s.%s", ErrModelMigrationDrift, statement.Name, name)
			}
		}
		if statement.Name == "frp_mapping" {
			swap := ModelMigrationAction{Kind: "frp_indexes", Table: statement.Name}
			for _, name := range []string{"uq_frp_port_v2", "uq_frp_domain_v2"} {
				if _, ok := actual.Keys[name]; !ok {
					swap.Add = append(swap.Add, name)
				}
			}
			for _, old := range spec.Program.LegacyFRPIndexes {
				if _, ok := actual.Keys[old.Name]; ok {
					swap.Drop = append(swap.Drop, old.Name)
				}
			}
			if len(swap.Add)+len(swap.Drop) > 0 {
				if _, hasServer := actual.Columns["server_id"]; hasServer {
					var count int64
					if err := db.Raw("SELECT COUNT(*) FROM frp_mapping WHERE server_id<>0").Scan(&count).Error; err != nil {
						return nil, err
					}
					if count != 0 {
						return nil, fmt.Errorf("%w: unrecognized legacy mapping server associations", ErrModelMigrationDrift)
					}
				}
				frpSwaps = append(frpSwaps, swap)
			}
		}
		for _, name := range sortedModelKeys(wanted.Keys) {
			if _, ok := actual.Keys[name]; ok {
				continue
			}
			if statement.Name == "frp_mapping" && (name == "uq_frp_port_v2" || name == "uq_frp_domain_v2") {
				continue
			}
			actions = append(actions, ModelMigrationAction{Kind: "add_index", Table: statement.Name, Name: name})
		}
		for _, name := range sortedModelKeys(wanted.Constraints) {
			if _, ok := actual.Constraints[name]; !ok {
				actions = append(actions, ModelMigrationAction{Kind: "add_constraint", Table: statement.Name, Name: name})
			}
		}
	}
	if err := checkModelExtraTriggers(db, spec); err != nil {
		return nil, err
	}
	// Existing identity objects are checked before any write; no drifted trigger
	// or routine is dropped/replaced in order to make a migration succeed.
	for _, statement := range spec.Catalog.Statements {
		switch statement.Kind {
		case "trigger", "procedure":
			present, _, err := modelObjectDefinition(db, statement)
			if err != nil {
				return nil, err
			}
			if !present {
				actions = append(actions, ModelMigrationAction{Kind: "create_" + statement.Kind, Name: statement.Name})
			}
		case "seed":
			present, err := modelSeedPresent(db, statement.Name)
			if err != nil {
				return nil, err
			}
			if !present {
				actions = append(actions, ModelMigrationAction{Kind: "seed", Table: statement.Name})
			}
		}
	}
	// Retain opaque historical runtime claims before relaxing old global
	// mapping constraints, even though all application writers must be stopped.
	return append(actions, frpSwaps...), nil
}

func renderModelAction(spec modelMigrationSpec, action ModelMigrationAction, database string) ([]string, error) {
	table, hasTable := spec.Tables[action.Table]
	alter := "ALTER TABLE " + modelIdentifier(action.Table) + " "
	switch action.Kind {
	case "create_table":
		for _, s := range spec.Catalog.Statements {
			if s.Kind == "table" && s.Name == action.Table {
				return []string{s.SQL}, nil
			}
		}
	case "add_column", "column_comment":
		definition, ok := table.Columns[action.Name]
		if !hasTable || !ok {
			return nil, ErrModelMigration
		}
		verb := "ADD COLUMN "
		if action.Kind == "column_comment" {
			if action.Table != "upload_task" || action.Name != "status" {
				return nil, ErrModelMigration
			}
			verb = "MODIFY COLUMN "
		}
		return []string{alter + verb + modelIdentifier(action.Name) + " " + definition}, nil
	case "add_index":
		if definition, ok := table.Keys[action.Name]; hasTable && ok {
			return []string{alter + "ADD " + definition}, nil
		}
	case "add_constraint":
		if definition, ok := table.Constraints[action.Name]; hasTable && ok {
			return []string{alter + "ADD " + definition}, nil
		}
	case "frp_indexes":
		if action.Table != "frp_mapping" || len(action.Add)+len(action.Drop) == 0 {
			return nil, ErrModelMigration
		}
		parts := []string{}
		for _, name := range action.Add {
			if name != "uq_frp_port_v2" && name != "uq_frp_domain_v2" {
				return nil, ErrModelMigration
			}
			parts = append(parts, "ADD "+table.Keys[name])
		}
		for _, name := range action.Drop {
			found := false
			for _, legacy := range spec.Program.LegacyFRPIndexes {
				found = found || name == legacy.Name
			}
			if !found {
				return nil, ErrModelMigration
			}
			parts = append(parts, "DROP INDEX "+modelIdentifier(name))
		}
		return []string{alter + strings.Join(parts, ",")}, nil
	case "create_trigger", "create_procedure":
		for _, s := range spec.Catalog.Statements {
			if "create_"+s.Kind == action.Kind && s.Name == action.Name {
				return []string{strings.ReplaceAll(s.SQL, "{{DATABASE_HEX}}", fmt.Sprintf("%X", []byte(database)))}, nil
			}
		}
	case "seed":
		if action.Table == "frp_reservation_schema" {
			return spec.Program.FRPHistorySQL, nil
		}
		for _, s := range spec.Catalog.Statements {
			if s.Kind == "seed" && s.Name == action.Table {
				return []string{s.SQL}, nil
			}
		}
	}
	return nil, ErrModelMigration
}

func PlanModelMigration(ctx context.Context, db *gorm.DB) (ModelMigrationPlan, error) {
	spec, err := loadModelMigrationSpec()
	if err != nil {
		return ModelMigrationPlan{}, err
	}
	db = db.WithContext(ctx)
	before, err := AuditSchema(ctx, db)
	if err != nil {
		return ModelMigrationPlan{}, err
	}
	var major, minor, patch int
	if n, _ := fmt.Sscanf(before.ServerVersion, "%d.%d.%d", &major, &minor, &patch); n != 3 || major != 8 || (minor == 0 && patch < 16) || strings.Contains(strings.ToLower(before.ServerVersion), "mariadb") {
		return ModelMigrationPlan{}, fmt.Errorf("%w: model migration requires MySQL 8.0.16 or newer in the MySQL 8 family", ErrModelMigration)
	}
	var sessionChecks, globalChecks int
	if err := db.Raw("SELECT @@session.foreign_key_checks,@@global.foreign_key_checks").Row().Scan(&sessionChecks, &globalChecks); err != nil {
		return ModelMigrationPlan{}, err
	}
	if sessionChecks != 1 || globalChecks != 1 {
		return ModelMigrationPlan{}, fmt.Errorf("%w: foreign key checks must remain enabled", ErrModelMigration)
	}
	plan := ModelMigrationPlan{FormatVersion: 2, GeneratedAt: time.Now().UTC(), Version: ModelMigrationVersion, ProgramChecksum: modelMigrationProgramSHA, CatalogChecksum: spec.Catalog.Checksum,
		ServerUUID: before.ServerUUID, ServerVersion: before.ServerVersion, Database: before.Database, DatabaseUser: before.DatabaseUser, BeforeSchemaSHA: before.SHA256, Mode: "migrate", Actions: []ModelMigrationAction{}, ReviewSQL: []string{},
		Note: "Offline model migration only. Stop all old/new application writers and back up SQL/files/keys first. MySQL DDL commits independently; a failed sequence remains journaled for a new reviewed resume plan. Unknown definitions are never overwritten. Input SQL is not trusted for execution."}
	journal, err := readModelMigrationJournal(db)
	if err != nil {
		return ModelMigrationPlan{}, err
	}
	if journal != nil {
		plan.JournalPlanSHA = journal.PlanSHA
		plan.JournalStep = journal.Step
		if journal.State == "complete" {
			if err := checkModelMigrationCompleted(db, spec, *journal, true); err != nil {
				return ModelMigrationPlan{}, err
			}
			plan.Mode = "current"
		} else {
			initial, err := decodeStoredModelPlan(journal.PlanJSON)
			if err != nil {
				return ModelMigrationPlan{}, err
			}
			if initial.Mode != "migrate" || initial.JournalPlanSHA != "" || initial.JournalStep != 0 || initial.ServerUUID != plan.ServerUUID || initial.ServerVersion != plan.ServerVersion || initial.Database != plan.Database || initial.DatabaseUser != plan.DatabaseUser {
				return ModelMigrationPlan{}, ErrModelMigration
			}
			plan.Mode = "resume"
			plan.Actions = initial.Actions
			if err := checkModelMigrationPrefix(db, spec, initial, journal.Step); err != nil {
				return ModelMigrationPlan{}, err
			}
			if err := checkModelRemainingActions(db, spec, initial, journal.Step); err != nil {
				return ModelMigrationPlan{}, err
			}
		}
	} else {
		plan.Actions, err = buildModelActions(db, spec)
		if err != nil {
			return ModelMigrationPlan{}, err
		}
		if err := modelMigrationDataPreflight(db, plan.Actions, spec); err != nil {
			return ModelMigrationPlan{}, err
		}
	}
	for _, action := range plan.Actions {
		sql, err := renderModelAction(spec, action, plan.Database)
		if err != nil {
			return ModelMigrationPlan{}, err
		}
		plan.ReviewSQL = append(plan.ReviewSQL, sql...)
	}
	after, err := AuditSchema(ctx, db)
	if err != nil {
		return ModelMigrationPlan{}, err
	}
	if after.SHA256 != before.SHA256 || after.ServerUUID != before.ServerUUID || after.ServerVersion != before.ServerVersion || after.Database != before.Database || after.DatabaseUser != before.DatabaseUser {
		return ModelMigrationPlan{}, ErrSchemaAuditChanged
	}
	plan.SHA256, err = modelPlanDigest(plan)
	return plan, err
}
