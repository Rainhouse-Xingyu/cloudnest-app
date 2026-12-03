package store

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"gorm.io/gorm"
)

func checkModelExtraTriggers(db *gorm.DB, spec modelMigrationSpec) error {
	var triggers []struct{ TriggerName, EventObjectTable string }
	if err := db.Raw("SELECT trigger_name,event_object_table FROM information_schema.triggers WHERE trigger_schema=DATABASE()").Scan(&triggers).Error; err != nil {
		return err
	}
	known := map[string]bool{}
	for _, s := range spec.Catalog.Statements {
		if s.Kind == "trigger" {
			known[s.Name] = true
		}
	}
	for _, trigger := range triggers {
		_, managed := spec.Tables[trigger.EventObjectTable]
		if (managed && !known[trigger.TriggerName]) || trigger.EventObjectTable == modelJournalTable {
			return fmt.Errorf("%w: unexpected trigger on a managed table", ErrModelMigrationDrift)
		}
	}
	return nil
}

func checkModelRemainingActions(db *gorm.DB, spec modelMigrationSpec, initial ModelMigrationPlan, step uint64) error {
	wanted := []ModelMigrationAction{}
	for _, action := range initial.Actions[step:] {
		present, err := modelActionSatisfied(db, spec, action)
		if err != nil {
			return err
		}
		if !present {
			wanted = append(wanted, action)
		}
	}
	actual, err := buildModelActions(db, spec)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(actual, wanted) {
		return fmt.Errorf("%w: remaining actions differ from the recorded plan", ErrModelMigrationDrift)
	}
	return modelMigrationDataPreflight(db, actual, spec)
}

func modelSeedPresent(db *gorm.DB, table string) (bool, error) {
	shape, err := readModelTable(db, table)
	if err != nil || shape == nil {
		return false, err
	}
	var count int64
	if err := db.Raw("SELECT COUNT(*) FROM " + modelIdentifier(table)).Scan(&count).Error; err != nil {
		return false, err
	}
	if count == 0 {
		return false, nil
	}
	if count != 1 {
		return false, fmt.Errorf("%w: unexpected singleton rows in %s", ErrModelMigrationDrift, table)
	}
	var id int64
	if err := db.Raw("SELECT id FROM " + modelIdentifier(table) + " LIMIT 1").Scan(&id).Error; err != nil {
		return false, err
	}
	if id != 1 {
		return false, ErrModelMigrationDrift
	}
	if table == "frp_reservation_schema" {
		var version int64
		if err := db.Raw("SELECT version FROM frp_reservation_schema WHERE id=1").Scan(&version).Error; err != nil {
			return false, err
		}
		if version != 1 {
			return false, ErrModelMigrationDrift
		}
	}
	return true, nil
}

type modelIdentityObject struct {
	Name, TableName, EventName, Timing, Body, Security, Access, Definer, SQLMode, Charset, Collation, DatabaseCollation string
	ActionOrder                                                                                                         int
}

func modelObjectDefinition(db *gorm.DB, wanted ModelMigrationStatement) (bool, modelIdentityObject, error) {
	var rows []modelIdentityObject
	var expectedBody string
	switch wanted.Kind {
	case "trigger":
		if err := db.Raw(`SELECT trigger_name AS name,event_object_table AS table_name,event_manipulation AS event_name,action_timing AS timing,action_statement AS body,definer,sql_mode,character_set_client AS charset,collation_connection AS collation,database_collation,action_order FROM information_schema.triggers WHERE trigger_schema=DATABASE() AND trigger_name=?`, wanted.Name).Scan(&rows).Error; err != nil {
			return false, modelIdentityObject{}, err
		}
		marker := " FOR EACH ROW "
		at := strings.Index(wanted.SQL, marker)
		if at < 0 {
			return false, modelIdentityObject{}, ErrModelMigration
		}
		expectedBody = wanted.SQL[at+len(marker):]
	case "procedure":
		if err := db.Raw(`SELECT routine_name AS name,routine_definition AS body,security_type AS security,sql_data_access AS access,definer,sql_mode,character_set_client AS charset,collation_connection AS collation,database_collation FROM information_schema.routines WHERE routine_schema=DATABASE() AND routine_name=? AND routine_type='PROCEDURE'`, wanted.Name).Scan(&rows).Error; err != nil {
			return false, modelIdentityObject{}, err
		}
		var database string
		if err := db.Raw("SELECT DATABASE()").Row().Scan(&database); err != nil {
			return false, modelIdentityObject{}, err
		}
		at := strings.Index(wanted.SQL, "\nSELECT ")
		if at < 0 {
			return false, modelIdentityObject{}, ErrModelMigration
		}
		expectedBody = strings.ReplaceAll(wanted.SQL[at+1:], "{{DATABASE_HEX}}", fmt.Sprintf("%X", []byte(database)))
	default:
		return false, modelIdentityObject{}, ErrModelMigration
	}
	if len(rows) == 0 {
		return false, modelIdentityObject{}, nil
	}
	if len(rows) != 1 {
		return false, modelIdentityObject{}, ErrModelMigrationDrift
	}
	row := rows[0]
	if row.Body == "" {
		return false, row, ErrSchemaAuditVisibility
	}
	if row.Body != expectedBody || row.Definer == "" || row.SQLMode != wanted.SQLMode || row.Charset != wanted.Charset || row.Collation != wanted.Collation {
		return false, row, fmt.Errorf("%w: identity object %s", ErrModelMigrationDrift, wanted.Name)
	}
	if wanted.Kind == "trigger" {
		prefix := "CREATE TRIGGER " + modelIdentifier(wanted.Name) + " AFTER " + row.EventName + " ON " + modelIdentifier(wanted.Table) + " FOR EACH ROW "
		if row.TableName != wanted.Table || row.Timing != "AFTER" || row.ActionOrder != wanted.ActionOrder || !strings.HasPrefix(wanted.SQL, prefix) {
			return false, row, ErrModelMigrationDrift
		}
	} else {
		if row.Security != "DEFINER" || row.Access != "READS SQL DATA" {
			return false, row, ErrModelMigrationDrift
		}
		var parameters []struct {
			Name, Mode, DataType string
			Length               int64
			Ordinal              int
		}
		if err := db.Raw("SELECT parameter_name AS name,parameter_mode AS mode,data_type,character_maximum_length AS length,ordinal_position AS ordinal FROM information_schema.parameters WHERE specific_schema=DATABASE() AND specific_name=? AND routine_type='PROCEDURE' ORDER BY ordinal_position", wanted.Name).Scan(&parameters).Error; err != nil {
			return false, row, err
		}
		if len(parameters) != 1 || parameters[0].Name != "p_trigger_name" || parameters[0].Mode != "IN" || parameters[0].DataType != "varchar" || parameters[0].Length != 64 || parameters[0].Ordinal != 1 {
			return false, row, ErrModelMigrationDrift
		}
	}
	return true, row, nil
}

func modelMigrationDataPreflight(db *gorm.DB, actions []ModelMigrationAction, spec modelMigrationSpec) error {
	liveNeeded, domainNeeded := false, false
	for _, a := range actions {
		liveNeeded = liveNeeded || (a.Table == "live_photo" && a.Kind == "add_index")
		domainNeeded = domainNeeded || (a.Table == "frp_mapping" && a.Kind == "frp_indexes")
		if a.Kind == "add_column" {
			definition := spec.Tables[a.Table].Columns[a.Name]
			// Recognized historical additions are nullable, generated, or have
			// explicit defaults. Never ask MySQL to invent implicit zero/empty
			// values or new identity numbers for populated unknown layouts.
			if strings.Contains(definition, "NOT NULL") && !strings.Contains(definition, " DEFAULT ") && !strings.Contains(definition, "GENERATED ALWAYS AS") {
				var populated int
				if err := db.Raw("SELECT EXISTS(SELECT 1 FROM " + modelIdentifier(a.Table) + " LIMIT 1)").Scan(&populated).Error; err != nil {
					return err
				}
				if populated != 0 {
					return fmt.Errorf("%w: cannot infer required historical column %s.%s", ErrModelMigrationDrift, a.Table, a.Name)
				}
			}
		}
		if a.Kind == "add_index" {
			definition := spec.Tables[a.Table].Keys[a.Name]
			if strings.HasPrefix(definition, "UNIQUE KEY ") || strings.HasPrefix(definition, "PRIMARY KEY ") {
				at := strings.Index(definition, " (")
				if at < 0 || !strings.HasSuffix(definition, ")") {
					return ErrModelMigration
				}
				columns := strings.Split(definition[at+2:len(definition)-1], ",")
				actual, err := readModelTable(db, a.Table)
				if err != nil {
					return err
				}
				if actual == nil {
					return ErrModelMigrationDrift
				}
				allPresent := actual != nil
				predicates := []string{}
				for _, column := range columns {
					name, rest, err := modelDefinitionName(column)
					if err != nil || rest != "" {
						return ErrModelMigration
					}
					_, present := actual.Columns[name]
					allPresent = allPresent && present
					predicates = append(predicates, column+" IS NOT NULL")
				}
				if allPresent {
					var count int64
					query := "SELECT COUNT(*) FROM(SELECT 1 FROM " + modelIdentifier(a.Table) + " WHERE " + strings.Join(predicates, " AND ") + " GROUP BY " + strings.Join(columns, ",") + " HAVING COUNT(*)>1 LIMIT 1) conflicts"
					if err := db.Raw(query).Scan(&count).Error; err != nil {
						return err
					}
					if count != 0 {
						return fmt.Errorf("%w: duplicate values for %s.%s", ErrModelMigrationDrift, a.Table, a.Name)
					}
				}
			}
		}
	}
	if liveNeeded {
		var count int64
		if err := db.Raw(`SELECT COUNT(*) FROM(SELECT file_id FROM(SELECT image_file_id AS file_id FROM live_photo UNION ALL SELECT video_file_id FROM live_photo) sources GROUP BY file_id HAVING COUNT(*)>1 LIMIT 1) conflicts`).Scan(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("%w: conflicting historical Live Photo source roles", ErrModelMigrationDrift)
		}
	}
	if domainNeeded {
		property := spec.Tables["frp_mapping"].Columns["cn_domain_key_v1"]
		start := strings.Index(property, "GENERATED ALWAYS AS (")
		end := strings.LastIndex(property, ") STORED")
		if start < 0 || end < start {
			return ErrModelMigration
		}
		expression := property[start+len("GENERATED ALWAYS AS (") : end]
		var count int64
		query := "SELECT COUNT(*) FROM(SELECT " + expression + " AS domain_key FROM frp_mapping GROUP BY domain_key HAVING domain_key IS NOT NULL AND COUNT(*)>1 LIMIT 1) conflicts"
		if err := db.Raw(query).Scan(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("%w: canonical legacy FRP domains conflict", ErrModelMigrationDrift)
		}
	}
	for _, a := range actions {
		if a.Kind != "seed" || a.Table != "frp_reservation_schema" {
			continue
		}
		shape, err := readModelTable(db, "frp_reservation")
		if err != nil {
			return err
		}
		if shape == nil {
			continue
		}
		var count int64
		if err := db.Raw("SELECT COUNT(*) FROM frp_reservation").Scan(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("%w: reservation history without a version marker", ErrModelMigrationDrift)
		}
	}
	return nil
}

func modelActionSatisfied(db *gorm.DB, spec modelMigrationSpec, action ModelMigrationAction) (bool, error) {
	switch action.Kind {
	case "create_table", "add_column", "column_comment", "add_index", "add_constraint", "frp_indexes":
		actual, err := readModelTable(db, action.Table)
		if err != nil || actual == nil {
			return false, err
		}
		wanted := spec.Tables[action.Table]
		switch action.Kind {
		case "create_table":
			if actual.Tail != wanted.Tail || len(actual.Columns) != len(wanted.Columns) || len(actual.Keys) != len(wanted.Keys) || len(actual.Constraints) != len(wanted.Constraints) {
				return false, ErrModelMigrationDrift
			}
			for k, v := range wanted.Columns {
				if actual.Columns[k] != v {
					return false, ErrModelMigrationDrift
				}
			}
			for k, v := range wanted.Keys {
				if actual.Keys[k] != v {
					return false, ErrModelMigrationDrift
				}
			}
			for k, v := range wanted.Constraints {
				if actual.Constraints[k] != v {
					return false, ErrModelMigrationDrift
				}
			}
			return true, nil
		case "add_column", "column_comment":
			v, ok := actual.Columns[action.Name]
			if !ok {
				return false, nil
			}
			if v == wanted.Columns[action.Name] {
				return true, nil
			}
			if action.Kind == "column_comment" && spec.LegacyColumns[action.Table][action.Name][v] {
				return false, nil
			}
			return false, ErrModelMigrationDrift
		case "add_index":
			v, ok := actual.Keys[action.Name]
			if !ok {
				return false, nil
			}
			if v != wanted.Keys[action.Name] {
				return false, ErrModelMigrationDrift
			}
			return true, nil
		case "add_constraint":
			v, ok := actual.Constraints[action.Name]
			if !ok {
				return false, nil
			}
			if v != wanted.Constraints[action.Name] {
				return false, ErrModelMigrationDrift
			}
			return true, nil
		case "frp_indexes":
			complete := true
			before := true
			for _, name := range action.Add {
				v, ok := actual.Keys[name]
				if ok && v != wanted.Keys[name] {
					return false, ErrModelMigrationDrift
				}
				complete = complete && ok
				before = before && !ok
			}
			for _, name := range action.Drop {
				v, ok := actual.Keys[name]
				if ok {
					known := false
					for _, old := range spec.Program.LegacyFRPIndexes {
						known = known || (old.Name == name && old.Definition == v)
					}
					if !known {
						return false, ErrModelMigrationDrift
					}
				}
				complete = complete && !ok
				before = before && ok
			}
			if !before && !complete {
				return false, ErrModelMigrationDrift
			}
			return complete, nil
		}
	case "create_trigger", "create_procedure":
		for _, s := range spec.Catalog.Statements {
			if "create_"+s.Kind == action.Kind && s.Name == action.Name {
				present, _, err := modelObjectDefinition(db, s)
				return present, err
			}
		}
	case "seed":
		return modelSeedPresent(db, action.Table)
	}
	return false, ErrModelMigration
}

func modelManagedFingerprints(db *gorm.DB, spec modelMigrationSpec, objects bool) (string, string, error) {
	if err := checkModelExtensions(db); err != nil {
		return "", "", err
	}
	if objects {
		if err := checkModelExtraTriggers(db, spec); err != nil {
			return "", "", err
		}
	}
	tables := map[string]modelTableShape{}
	for name, wanted := range spec.Tables {
		actual, err := readModelTable(db, name)
		if err != nil {
			return "", "", err
		}
		if actual == nil {
			return "", "", ErrModelMigrationDrift
		}
		clean := modelTableShape{Name: name, Tail: actual.Tail, Columns: map[string]string{}, Keys: map[string]string{}, Constraints: map[string]string{}}
		for k, v := range wanted.Columns {
			if !modelColumnMatches(name, k, actual.Columns[k], v) {
				return "", "", fmt.Errorf("%w: column %s.%s", ErrModelMigrationDrift, name, k)
			}
			clean.Columns[k] = actual.Columns[k]
		}
		for k, v := range wanted.Keys {
			if actual.Keys[k] != v {
				return "", "", fmt.Errorf("%w: index %s.%s", ErrModelMigrationDrift, name, k)
			}
			clean.Keys[k] = v
		}
		for k, v := range wanted.Constraints {
			if actual.Constraints[k] != v {
				return "", "", ErrModelMigrationDrift
			}
			clean.Constraints[k] = v
		}
		for k := range actual.Columns {
			if _, ok := wanted.Columns[k]; !ok && !modelExtraAllowed(name, "column", k) {
				return "", "", ErrModelMigrationDrift
			}
		}
		for k := range actual.Keys {
			if _, ok := wanted.Keys[k]; !ok && !modelExtraAllowed(name, "key", k) {
				return "", "", ErrModelMigrationDrift
			}
		}
		for k := range actual.Constraints {
			if _, ok := wanted.Constraints[k]; !ok && !modelExtraAllowed(name, "constraint", k) {
				return "", "", ErrModelMigrationDrift
			}
		}
		tables[name] = clean
	}
	raw, err := json.Marshal(tables)
	if err != nil {
		return "", "", err
	}
	tableSHA := fmt.Sprintf("%x", sha256.Sum256(raw))
	if !objects {
		return tableSHA, "", nil
	}
	identity := map[string]modelIdentityObject{}
	for _, s := range spec.Catalog.Statements {
		if s.Kind == "trigger" || s.Kind == "procedure" {
			present, row, err := modelObjectDefinition(db, s)
			if err != nil {
				return "", "", err
			}
			if !present {
				return "", "", ErrModelMigrationDrift
			}
			identity[s.Name] = row
		}
		if s.Kind == "seed" {
			present, err := modelSeedPresent(db, s.Name)
			if err != nil {
				return "", "", err
			}
			if !present {
				return "", "", ErrModelMigrationDrift
			}
		}
	}
	raw, err = json.Marshal(identity)
	if err != nil {
		return "", "", err
	}
	return tableSHA, fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

// Independently versioned extensions may coexist with the model catalog, but
// their names alone do not grant adoption. Validate every present step and any
// recorded checksum, permitting the independent executor's exact DDL-before-
// ledger window. CheckFileSchema still requires all independent steps complete.
func checkModelExtensions(db *gorm.DB) error {
	file, err := readModelTable(db, "file")
	if err != nil {
		return err
	}
	if file != nil {
		d, err := readFileNameDefinition(db)
		if err != nil {
			return err
		}
		if d.hasObjects() || len(d.ledger) > 0 {
			if err := d.validateObjects(); err != nil {
				return err
			}
			if len(d.ledger) > 1 || len(d.ledger) == 1 && d.ledger[0].Checksum != d.checksum() {
				return ErrModelMigrationDrift
			}
		}
	}
	var database string
	if err := db.Raw("SELECT DATABASE()").Row().Scan(&database); err != nil {
		return err
	}
	for _, step := range storageReferenceSteps {
		d, err := readStorageReferenceDefinition(db, step)
		if err != nil {
			return err
		}
		if d.hasObjects() || len(d.ledger) > 0 {
			if err := d.validateObjects(database, step.constraint); err != nil {
				return err
			}
			if len(d.ledger) > 1 || len(d.ledger) == 1 && d.ledger[0].Checksum != step.checksum() {
				return ErrModelMigrationDrift
			}
		}
	}
	return nil
}

func checkModelMigrationPrefix(db *gorm.DB, spec modelMigrationSpec, plan ModelMigrationPlan, steps uint64) error {
	if steps > uint64(len(plan.Actions)) {
		return ErrModelMigration
	}
	for _, action := range plan.Actions[:steps] {
		present, err := modelActionSatisfied(db, spec, action)
		if err != nil {
			return err
		}
		if !present {
			return fmt.Errorf("%w: completed %s/%s missing", ErrModelMigrationDrift, action.Kind, action.Name)
		}
	}
	return nil
}
