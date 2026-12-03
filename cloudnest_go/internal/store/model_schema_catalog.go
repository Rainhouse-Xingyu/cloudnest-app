package store

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const ModelSchemaVersionV1 = "20261129_01_model_baseline"
const modelSchemaV1Checksum = "f8688bc481665ae4c37d958f202aff421c6c241950b0dc7b1e85017c73cc9a85"

//go:embed migrations/20261129_01_model_baseline.json
var modelSchemaV1JSON []byte

var ErrModelSchemaCatalog = errors.New("frozen model schema catalog is invalid or differs from its pinned version checksum")

// Field order defines the version-one canonical statement encoding. Existing
// versions are immutable; model edits require a separately reviewed step.
type ModelMigrationStatement struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	SQL         string `json:"sql"`
	SQLMode     string `json:"sql_mode,omitempty"`
	Charset     string `json:"charset,omitempty"`
	Collation   string `json:"collation,omitempty"`
	Table       string `json:"table,omitempty"`
	ActionOrder int    `json:"action_order,omitempty"`
}

type ModelMigrationCatalog struct {
	FormatVersion int                       `json:"format_version"`
	Version       string                    `json:"version"`
	Checksum      string                    `json:"statements_sha256"`
	Statements    []ModelMigrationStatement `json:"statements"`
}

// ModelSchemaBaseline returns a fresh copy of the compiled immutable catalog.
// Loading it has no database side effects and is not migration authorization.
func ModelSchemaBaseline() (ModelMigrationCatalog, error) {
	return decodeModelSchemaCatalog(modelSchemaV1JSON)
}

func decodeModelSchemaCatalog(raw []byte) (ModelMigrationCatalog, error) {
	if len(raw) == 0 || len(raw) > 1<<20 {
		return ModelMigrationCatalog{}, ErrModelSchemaCatalog
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var catalog ModelMigrationCatalog
	if decoder.Decode(&catalog) != nil || decoder.Decode(new(any)) != io.EOF || catalog.FormatVersion != 1 || catalog.Version != ModelSchemaVersionV1 || catalog.Checksum != modelSchemaV1Checksum || len(catalog.Statements) != 47 {
		return ModelMigrationCatalog{}, ErrModelSchemaCatalog
	}
	canonical, err := json.Marshal(catalog.Statements)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(canonical)) != modelSchemaV1Checksum {
		return ModelMigrationCatalog{}, ErrModelSchemaCatalog
	}
	counts, seen := map[string]int{}, map[string]bool{}
	for _, statement := range catalog.Statements {
		key := statement.Kind + "/" + statement.Name
		if !safeSQLIdentifier.MatchString(statement.Name) || seen[key] || statement.SQL == "" {
			return ModelMigrationCatalog{}, ErrModelSchemaCatalog
		}
		seen[key] = true
		counts[statement.Kind]++
		switch statement.Kind {
		case "table":
			if !strings.HasPrefix(statement.SQL, "CREATE TABLE `"+statement.Name+"` (") {
				return ModelMigrationCatalog{}, ErrModelSchemaCatalog
			}
		case "trigger":
			if !safeSQLIdentifier.MatchString(statement.Table) || statement.ActionOrder < 1 || !strings.HasPrefix(statement.SQL, "CREATE TRIGGER `"+statement.Name+"` ") {
				return ModelMigrationCatalog{}, ErrModelSchemaCatalog
			}
		case "procedure":
			if statement.Name != "cn_agent_trigger_check_v2" || strings.Count(statement.SQL, "{{DATABASE_HEX}}") != 1 || !strings.HasPrefix(statement.SQL, "CREATE PROCEDURE `"+statement.Name+"`") {
				return ModelMigrationCatalog{}, ErrModelSchemaCatalog
			}
		case "seed":
			if !strings.HasPrefix(statement.SQL, "INSERT INTO "+statement.Name+"(") {
				return ModelMigrationCatalog{}, ErrModelSchemaCatalog
			}
		default:
			return ModelMigrationCatalog{}, ErrModelSchemaCatalog
		}
	}
	if len(counts) != 4 || counts["table"] != 38 || counts["trigger"] != 5 || counts["procedure"] != 1 || counts["seed"] != 3 {
		return ModelMigrationCatalog{}, ErrModelSchemaCatalog
	}
	return catalog, nil
}
