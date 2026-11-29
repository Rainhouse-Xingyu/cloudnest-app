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

type ModelSchemaObservation struct {
	Kind string `json:"kind"`
	Rows int    `json:"rows"`
}

// ModelSchemaPlan is an inspection artifact. Version one has no apply path;
// its hash binds the review to this identity and observation, not permission.
type ModelSchemaPlan struct {
	Version            int                       `json:"version"`
	GeneratedAt        time.Time                 `json:"generated_at"`
	ReviewOnly         bool                      `json:"review_only"`
	Status             string                    `json:"status"`
	ServerUUID         string                    `json:"server_uuid"`
	ServerVersion      string                    `json:"server_version"`
	Database           string                    `json:"database"`
	DatabaseUser       string                    `json:"database_user"`
	BeforeSchemaSHA256 string                    `json:"before_schema_sha256"`
	CatalogVersion     string                    `json:"catalog_version"`
	CatalogChecksum    string                    `json:"catalog_checksum"`
	Observations       []ModelSchemaObservation  `json:"observations"`
	Statements         []ModelMigrationStatement `json:"statements"`
	SHA256             string                    `json:"sha256,omitempty"`
	ProvenanceNote     string                    `json:"provenance_note"`
}

// PlanModelSchema reads visible metadata only. Existing databases receive no
// SQL conversion plan: historical adoption and changes need their own reviewed
// versioned steps. Empty-database SQL comes exclusively from the compiled catalog.
func PlanModelSchema(ctx context.Context, db *gorm.DB) (ModelSchemaPlan, error) {
	catalog, err := ModelSchemaBaseline()
	if err != nil {
		return ModelSchemaPlan{}, err
	}
	audit, err := AuditSchema(ctx, db)
	if err != nil {
		return ModelSchemaPlan{}, err
	}
	plan := ModelSchemaPlan{Version: 1, GeneratedAt: time.Now().UTC(), ReviewOnly: true,
		Status: "empty_database_review", ServerUUID: audit.ServerUUID, ServerVersion: audit.ServerVersion,
		Database: audit.Database, DatabaseUser: audit.DatabaseUser, BeforeSchemaSHA256: audit.SHA256,
		CatalogVersion: catalog.Version, CatalogChecksum: catalog.Checksum,
		Observations: []ModelSchemaObservation{}, Statements: []ModelMigrationStatement{},
		ProvenanceNote: "Read-only review; no apply command is provided for this plan version. Visible metadata depends on privileges, is not an atomic DDL snapshot and cannot exclude ABA. SHA256 is an integrity reference, not authorization. Stop concurrent DDL and verify ownership/visibility before planning changes. Existing schema/data is never automatically adopted or converted."}
	for _, group := range audit.Groups {
		plan.Observations = append(plan.Observations, ModelSchemaObservation{Kind: group.Kind, Rows: len(group.Rows)})
		if group.Kind != "database_defaults" && len(group.Rows) != 0 {
			plan.Status = "existing_database_requires_explicit_adoption"
		}
	}
	if plan.Status == "empty_database_review" {
		plan.Statements = catalog.Statements
		for i := range plan.Statements {
			plan.Statements[i].SQL = strings.ReplaceAll(plan.Statements[i].SQL, "{{DATABASE_HEX}}", fmt.Sprintf("%X", []byte(plan.Database)))
		}
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		return ModelSchemaPlan{}, err
	}
	plan.SHA256 = fmt.Sprintf("%x", sha256.Sum256(raw))
	return plan, nil
}
