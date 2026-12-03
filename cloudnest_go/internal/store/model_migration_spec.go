package store

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gorm.io/gorm"
)

const ModelMigrationVersion = "20261130_01_model_schema"
const modelMigrationProgramSHA = "3b6adcf93782f4495a87cb615b84049be06c994a7987d7c322f9d0c67f0fa87a"

//go:embed migrations/20261130_01_model_program.json
var modelMigrationProgramJSON []byte

//go:embed migrations/20261021_00_legacy_models.json
var originalModelSchemaJSON []byte

//go:embed migrations/20261114_00_legacy_models.json
var legacyModelSchemaJSON []byte

var ErrModelMigration = errors.New("model migration plan or state is invalid")
var ErrModelMigrationDrift = errors.New("model schema differs from a supported definition; inspect without overwriting data")
var ErrModelMigrationBusy = errors.New("another model migration owns this database")

type modelMigrationProgram struct {
	FormatVersion    int    `json:"format_version"`
	Version          string `json:"version"`
	BaselineVersion  string `json:"baseline_version"`
	BaselineChecksum string `json:"baseline_checksum"`
	LegacySources    []struct {
		Path         string `json:"path"`
		SourceCommit string `json:"source_commit"`
		Checksum     string `json:"checksum"`
	} `json:"legacy_sources"`
	FRPHistorySQL    []string                            `json:"frp_history_sql"`
	LegacyFRPIndexes []struct{ Name, Definition string } `json:"legacy_frp_indexes"`
	Notes            []string                            `json:"notes"`
}

type modelTableShape struct {
	Name        string
	Columns     map[string]string
	Keys        map[string]string
	Constraints map[string]string
	Order       []string
	Tail        string
}

func modelIdentifier(name string) string { return "`" + strings.ReplaceAll(name, "`", "``") + "`" }

func modelDefinitionName(text string) (string, string, error) {
	if !strings.HasPrefix(text, "`") {
		return "", "", ErrModelMigrationDrift
	}
	end := strings.Index(text[1:], "`")
	if end < 0 {
		return "", "", ErrModelMigrationDrift
	}
	name := text[1 : end+1]
	if !safeSQLIdentifier.MatchString(name) {
		return "", "", ErrModelMigrationDrift
	}
	return name, strings.TrimSpace(text[end+2:]), nil
}

var modelAutoIncrementCounter = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)
var modelTableCharset = regexp.MustCompile(` DEFAULT CHARSET=([a-zA-Z0-9_]+) COLLATE=([a-zA-Z0-9_]+)(?: |$)`)
var modelExplicitStringCharset = regexp.MustCompile(`^((?:var)?char\([0-9]+\)|(?:tiny|medium|long)?text|enum\([^)]*\)) CHARACTER SET ([a-zA-Z0-9_]+) COLLATE ([a-zA-Z0-9_]+)( .*)?$`)

// SHOW CREATE retains explicit column character-set markers after an ALTER,
// even when they equal the table defaults. Remove only that redundant prefix;
// never rewrite a generated expression/comment or collapse distinct collations.
func canonicalModelColumn(definition, tail string) string {
	table := modelTableCharset.FindStringSubmatch(tail)
	column := modelExplicitStringCharset.FindStringSubmatch(definition)
	if len(table) == 3 && len(column) == 5 && table[1] == column[2] && table[2] == column[3] {
		return column[1] + column[4]
	}
	return definition
}

func modelColumnMatches(table, name, actual, wanted string) bool {
	if actual == wanted {
		return true
	}
	// The independent G02 name migration deliberately preserves an existing
	// binary filename comparison. Adoption retains this known variant and the
	// managed fingerprint records its actual definition, so a later comparison
	// change still invalidates the completed ledger.
	return table == "file" && name == "filename" && wanted == "varchar(255) NOT NULL" && actual == "varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL"
}

// Only parses SHOW CREATE's bounded, one-definition-per-line form for the
// frozen model catalogs. Unknown syntax is rejected, never interpreted as DDL.
func parseModelTable(name, ddl string) (modelTableShape, error) {
	s := modelTableShape{Name: name, Columns: map[string]string{}, Keys: map[string]string{}, Constraints: map[string]string{}}
	if !safeSQLIdentifier.MatchString(name) || !strings.HasPrefix(ddl, "CREATE TABLE "+modelIdentifier(name)+" (\n") || len(ddl) > 256<<10 {
		return s, ErrModelMigrationDrift
	}
	end := strings.LastIndex(ddl, "\n) ")
	start := strings.IndexByte(ddl, '\n')
	if end < start {
		return s, ErrModelMigrationDrift
	}
	s.Tail = modelAutoIncrementCounter.ReplaceAllString(ddl[end+1:], "")
	for _, line := range strings.Split(ddl[start+1:end], "\n") {
		line = strings.TrimSuffix(strings.TrimSpace(line), ",")
		var key, rest string
		var err error
		switch {
		case strings.HasPrefix(line, "`"):
			key, rest, err = modelDefinitionName(line)
			if err == nil {
				s.Columns[key] = canonicalModelColumn(rest, s.Tail)
				s.Order = append(s.Order, key)
			}
		case strings.HasPrefix(line, "PRIMARY KEY "):
			key = "PRIMARY"
			s.Keys[key] = line
		case strings.HasPrefix(line, "UNIQUE KEY "):
			key, _, err = modelDefinitionName(strings.TrimPrefix(line, "UNIQUE KEY "))
			if err == nil {
				s.Keys[key] = line
			}
		case strings.HasPrefix(line, "KEY "):
			key, _, err = modelDefinitionName(strings.TrimPrefix(line, "KEY "))
			if err == nil {
				s.Keys[key] = line
			}
		case strings.HasPrefix(line, "CONSTRAINT "):
			key, _, err = modelDefinitionName(strings.TrimPrefix(line, "CONSTRAINT "))
			if err == nil {
				s.Constraints[key] = line
			}
		default:
			err = ErrModelMigrationDrift
		}
		if err != nil {
			return s, fmt.Errorf("%w: unsupported definition in %s", ErrModelMigrationDrift, name)
		}
	}
	return s, nil
}

func readModelTable(db *gorm.DB, name string) (*modelTableShape, error) {
	if !safeSQLIdentifier.MatchString(name) {
		return nil, ErrModelMigration
	}
	var rows []struct{ TableType, Engine, TableCollation string }
	if err := db.Raw("SELECT table_type,engine,table_collation FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?", name).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if len(rows) != 1 || rows[0].TableType != "BASE TABLE" || rows[0].Engine != "InnoDB" || !strings.HasPrefix(rows[0].TableCollation, "utf8mb4_") {
		return nil, fmt.Errorf("%w: %s is not an InnoDB base table", ErrModelMigrationDrift, name)
	}
	var returned, ddl string
	if err := db.Raw("SHOW CREATE TABLE "+modelIdentifier(name)).Row().Scan(&returned, &ddl); err != nil {
		return nil, err
	}
	if returned != name {
		return nil, ErrModelMigrationDrift
	}
	s, err := parseModelTable(name, ddl)
	return &s, err
}

type modelMigrationSpec struct {
	Catalog       ModelMigrationCatalog
	Program       modelMigrationProgram
	Tables        map[string]modelTableShape
	LegacyColumns map[string]map[string]map[string]bool
}

func loadModelMigrationSpec() (modelMigrationSpec, error) {
	s := modelMigrationSpec{Tables: map[string]modelTableShape{}, LegacyColumns: map[string]map[string]map[string]bool{}}
	if fmt.Sprintf("%x", sha256.Sum256(modelMigrationProgramJSON)) != modelMigrationProgramSHA {
		return s, ErrModelMigration
	}
	if err := json.Unmarshal(modelMigrationProgramJSON, &s.Program); err != nil {
		return s, err
	}
	var err error
	s.Catalog, err = ModelSchemaBaseline()
	if err != nil {
		return s, err
	}
	if s.Program.Version != ModelMigrationVersion || s.Program.FormatVersion != 1 || s.Program.BaselineVersion != s.Catalog.Version || s.Program.BaselineChecksum != s.Catalog.Checksum || len(s.Program.FRPHistorySQL) != 3 {
		return s, ErrModelMigration
	}
	for _, statement := range s.Catalog.Statements {
		if statement.Kind == "table" {
			table, err := parseModelTable(statement.Name, statement.SQL)
			if err != nil {
				return s, err
			}
			s.Tables[statement.Name] = table
		}
	}
	for _, entry := range []struct {
		raw      []byte
		checksum string
	}{{originalModelSchemaJSON, "d4e4f27a2ec5fa57ad5d5d39ac0b28f87f3dca210728c645e8120f2f1b8081d5"}, {legacyModelSchemaJSON, "c3a70bb789b74d3063785596dfe5c029b123e9a3bb998cb47ac0876384e34baa"}} {
		var catalog struct {
			Statements []ModelMigrationStatement `json:"statements"`
			Checksum   string                    `json:"statements_sha256"`
		}
		if json.Unmarshal(entry.raw, &catalog) != nil || catalog.Checksum != entry.checksum {
			return s, ErrModelMigration
		}
		canonical, err := json.Marshal(catalog.Statements)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(canonical)) != entry.checksum {
			return s, ErrModelMigration
		}
		for _, statement := range catalog.Statements {
			if statement.Kind != "table" {
				continue
			}
			table, err := parseModelTable(statement.Name, statement.SQL)
			if err != nil {
				return s, err
			}
			if s.LegacyColumns[table.Name] == nil {
				s.LegacyColumns[table.Name] = map[string]map[string]bool{}
			}
			for name, definition := range table.Columns {
				if s.LegacyColumns[table.Name][name] == nil {
					s.LegacyColumns[table.Name][name] = map[string]bool{}
				}
				s.LegacyColumns[table.Name][name][definition] = true
			}
		}
	}
	return s, nil
}

func sortedModelKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
