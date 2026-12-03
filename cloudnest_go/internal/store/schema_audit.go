package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

const SchemaAuditObjectLimit = 4096
const schemaAuditByteLimit = 4 << 20
const schemaAuditCellLimit = 4096

var ErrSchemaAuditLimit = errors.New("schema inventory exceeds its budget; no complete fingerprint or migration approval was produced")
var ErrSchemaAuditChanged = errors.New("schema inventory changed between observations; quiesce DDL and retry; no migration approval was produced")
var ErrSchemaAuditVisibility = errors.New("visible schema object has a hidden definition; review metadata privileges; no complete fingerprint was produced")

// Body/default expressions are represented by database-computed SHA256, never
// copied into the report. NULL is distinct from an empty string. Row counters,
// AUTO_INCREMENT counters and data timestamps are deliberately excluded.
type SchemaAuditGroup struct {
	Kind    string      `json:"kind"`
	Columns []string    `json:"columns"`
	Rows    [][]*string `json:"rows"`
}

type SchemaAudit struct {
	Version        int                `json:"version"`
	GeneratedAt    time.Time          `json:"generated_at"`
	ServerUUID     string             `json:"server_uuid"`
	ServerVersion  string             `json:"server_version"`
	Database       string             `json:"database"`
	DatabaseUser   string             `json:"database_user"`
	ObjectLimit    int                `json:"object_limit"`
	ByteLimit      int                `json:"catalog_json_byte_limit"`
	ObservedRows   int                `json:"observed_rows"`
	Stable         bool               `json:"stable"`
	SHA256         string             `json:"sha256,omitempty"`
	Groups         []SchemaAuditGroup `json:"groups"`
	ProvenanceNote string             `json:"provenance_note"`
}

type schemaAuditQuery struct{ kind, query string }

var schemaAuditQueries = []schemaAuditQuery{
	{"database_defaults", `SELECT default_character_set_name,default_collation_name,default_encryption FROM information_schema.schemata WHERE schema_name=DATABASE()`},
	{"tables", `SELECT table_name,table_type,engine,row_format,table_collation,create_options,SHA2(table_comment,256) AS comment_sha256 FROM information_schema.tables WHERE table_schema=DATABASE() ORDER BY BINARY table_name`},
	{"columns", `SELECT table_name,column_name,ordinal_position,LEFT(column_type,4097) AS column_type,is_nullable,SHA2(column_default,256) AS default_sha256,extra,character_set_name,collation_name,SHA2(generation_expression,256) AS expression_sha256,SHA2(column_comment,256) AS comment_sha256 FROM information_schema.columns WHERE table_schema=DATABASE() ORDER BY BINARY table_name,ordinal_position`},
	{"indexes", `SELECT table_name,index_name,non_unique,seq_in_index,column_name,sub_part,collation,index_type,is_visible,SHA2(expression,256) AS expression_sha256 FROM information_schema.statistics WHERE table_schema=DATABASE() ORDER BY BINARY table_name,BINARY index_name,seq_in_index`},
	{"partitions", `SELECT table_name,partition_name,subpartition_name,partition_ordinal_position,subpartition_ordinal_position,partition_method,subpartition_method,SHA2(partition_expression,256) AS expression_sha256,SHA2(subpartition_expression,256) AS subexpression_sha256,SHA2(partition_description,256) AS description_sha256,tablespace_name,nodegroup,SHA2(partition_comment,256) AS comment_sha256 FROM information_schema.partitions WHERE table_schema=DATABASE() ORDER BY BINARY table_name,partition_ordinal_position,subpartition_ordinal_position`},
	{"constraints", `SELECT table_name,constraint_name,constraint_type,enforced FROM information_schema.table_constraints WHERE table_schema=DATABASE() ORDER BY BINARY table_name,BINARY constraint_name`},
	{"key_columns", `SELECT table_name,constraint_name,column_name,ordinal_position,position_in_unique_constraint,referenced_table_schema,referenced_table_name,referenced_column_name FROM information_schema.key_column_usage WHERE table_schema=DATABASE() ORDER BY BINARY table_name,BINARY constraint_name,ordinal_position`},
	{"foreign_keys", `SELECT table_name,constraint_name,unique_constraint_schema,unique_constraint_name,referenced_table_name,match_option,update_rule,delete_rule FROM information_schema.referential_constraints WHERE constraint_schema=DATABASE() ORDER BY BINARY table_name,BINARY constraint_name`},
	{"checks", `SELECT constraint_name,SHA2(check_clause,256) AS clause_sha256 FROM information_schema.check_constraints WHERE constraint_schema=DATABASE() ORDER BY BINARY constraint_name`},
	{"triggers", `SELECT trigger_name,event_manipulation,event_object_table,action_order,action_orientation,action_timing,SHA2(action_statement,256) AS statement_sha256,sql_mode,definer,character_set_client,collation_connection,database_collation FROM information_schema.triggers WHERE trigger_schema=DATABASE() ORDER BY BINARY trigger_name`},
	{"views", `SELECT table_name,SHA2(view_definition,256) AS definition_sha256,check_option,is_updatable,definer,security_type,character_set_client,collation_connection FROM information_schema.views WHERE table_schema=DATABASE() ORDER BY BINARY table_name`},
	{"routines", `SELECT routine_name,routine_type,SHA2(dtd_identifier,256) AS return_type_sha256,routine_body,SHA2(routine_definition,256) AS definition_sha256,is_deterministic,sql_data_access,security_type,sql_mode,definer,character_set_client,collation_connection,database_collation FROM information_schema.routines WHERE routine_schema=DATABASE() ORDER BY BINARY routine_name,BINARY routine_type`},
	{"parameters", `SELECT specific_name,routine_type,ordinal_position,parameter_mode,parameter_name,data_type,SHA2(dtd_identifier,256) AS type_sha256,character_set_name,collation_name FROM information_schema.parameters WHERE specific_schema=DATABASE() ORDER BY BINARY specific_name,BINARY routine_type,ordinal_position`},
	{"events", `SELECT event_name,SHA2(event_definition,256) AS definition_sha256,event_type,execute_at,interval_value,interval_field,starts,ends,status,on_completion,sql_mode,definer,time_zone,character_set_client,collation_connection,database_collation FROM information_schema.events WHERE event_schema=DATABASE() ORDER BY BINARY event_name`},
}

// AuditSchema is read-only, independent of Redis/JWT and the application schema
// gates. Two matching observations detect ordinary concurrent DDL; MySQL's
// information_schema is not a transactional DDL snapshot and cannot exclude ABA.
// Visibility depends on privileges. A matching digest is evidence to compare,
// never an implicit authorization to execute a migration or adopt a baseline.
func AuditSchema(ctx context.Context, db *gorm.DB) (SchemaAudit, error) {
	first, err := observeSchema(ctx, db)
	if err != nil {
		return SchemaAudit{}, err
	}
	second, err := observeSchema(ctx, db)
	if err != nil {
		return SchemaAudit{}, err
	}
	if first.ServerUUID != second.ServerUUID || first.ServerVersion != second.ServerVersion || first.Database != second.Database || first.DatabaseUser != second.DatabaseUser || first.SHA256 != second.SHA256 {
		return SchemaAudit{}, ErrSchemaAuditChanged
	}
	second.Stable = true
	return second, nil
}

func observeSchema(ctx context.Context, db *gorm.DB) (SchemaAudit, error) {
	report := SchemaAudit{Version: 1, GeneratedAt: time.Now().UTC(), ObjectLimit: SchemaAuditObjectLimit, ByteLimit: schemaAuditByteLimit,
		Groups: []SchemaAuditGroup{}, ProvenanceNote: "Visible metadata only; privileges can hide objects or definitions. Two matching observations are not a DDL snapshot or ABA protection. Stop concurrent DDL for review. Expression hashes do not redact identifiers or prove schema correctness. This report does not execute, approve or version a migration."}
	used := 0
	err := db.WithContext(ctx).Session(&gorm.Session{NewDB: true}).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw("SELECT @@server_uuid,VERSION(),DATABASE(),CURRENT_USER()").Row().Scan(&report.ServerUUID, &report.ServerVersion, &report.Database, &report.DatabaseUser); err != nil {
			return err
		}
		if report.ServerUUID == "" || report.Database == "" {
			return errors.New("schema inventory requires a selected database and server identity")
		}
		queries := append([]schemaAuditQuery(nil), schemaAuditQueries...)
		var ledger int64
		if err := tx.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='cloudnest_schema_migration' AND table_type='BASE TABLE'").Scan(&ledger).Error; err != nil {
			return err
		}
		if ledger == 1 {
			queries = append(queries, schemaAuditQuery{"migration_ledger", "SELECT LEFT(version,4097) AS version,LEFT(checksum,4097) AS checksum FROM cloudnest_schema_migration ORDER BY BINARY version"})
		}
		for _, query := range queries {
			group, err := readSchemaAuditGroup(tx, query, &report.ObservedRows, &used)
			if err != nil {
				return err
			}
			report.Groups = append(report.Groups, group)
		}
		return nil
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelReadCommitted})
	if err != nil {
		return SchemaAudit{}, err
	}
	raw, err := json.Marshal(report.Groups)
	if err != nil {
		return SchemaAudit{}, err
	}
	if len(raw) > schemaAuditByteLimit {
		return SchemaAudit{}, ErrSchemaAuditLimit
	}
	report.SHA256 = fmt.Sprintf("%x", sha256.Sum256(raw))
	return report, nil
}

func readSchemaAuditGroup(db *gorm.DB, query schemaAuditQuery, count, used *int) (SchemaAuditGroup, error) {
	group := SchemaAuditGroup{Kind: query.kind, Rows: [][]*string{}}
	rows, err := db.Raw(query.query+" LIMIT ?", SchemaAuditObjectLimit+1).Rows()
	if err != nil {
		return group, err
	}
	defer rows.Close()
	group.Columns, err = rows.Columns()
	if err != nil {
		return group, err
	}
	for rows.Next() {
		if *count >= SchemaAuditObjectLimit {
			return group, ErrSchemaAuditLimit
		}
		values := make([]sql.NullString, len(group.Columns))
		pointers := make([]any, len(values))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return group, err
		}
		row := make([]*string, len(values))
		for i, value := range values {
			if !value.Valid && (group.Columns[i] == "definition_sha256" || group.Columns[i] == "statement_sha256") {
				return group, ErrSchemaAuditVisibility
			}
			if value.Valid {
				if len(value.String) > schemaAuditCellLimit {
					return group, ErrSchemaAuditLimit
				}
				v := value.String
				row[i] = &v
			}
		}
		raw, err := json.Marshal(row)
		if err != nil {
			return group, err
		}
		*used += len(raw)
		if *used > schemaAuditByteLimit {
			return group, ErrSchemaAuditLimit
		}
		(*count)++
		group.Rows = append(group.Rows, row)
	}
	return group, rows.Err()
}
