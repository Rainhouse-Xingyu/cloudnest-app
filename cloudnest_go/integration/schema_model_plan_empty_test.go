//go:build integration && schemacatalog

package integration

import (
	"fmt"
	"strings"
	"testing"

	"cloudenest_go/internal/store"
)

func TestModelSchemaPlanEmptyDatabaseBindsTargetAndStaysEmpty(t *testing.T) {
	cfg := disposableConfig(t)
	db, err := store.NewMySQL(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	before, err := store.AuditSchema(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range before.Groups {
		if group.Kind != "database_defaults" && len(group.Rows) != 0 {
			t.Fatal("empty planner test requires a fresh isolated database")
		}
	}
	plan, err := store.PlanModelSchema(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	cli, _ := modelSchemaPlanCLI(t, cfg)
	for _, observed := range []store.ModelSchemaPlan{plan, cli} {
		if !observed.ReviewOnly || observed.Status != "empty_database_review" || len(observed.Statements) != 47 || observed.BeforeSchemaSHA256 != before.SHA256 || observed.ServerUUID != before.ServerUUID || observed.Database != before.Database || observed.DatabaseUser != before.DatabaseUser || len(observed.SHA256) != 64 {
			t.Fatal("empty planner lost target identity or falsely changed the database")
		}
		helperFound := false
		for _, step := range observed.Statements {
			if strings.Contains(step.SQL, "{{DATABASE_HEX}}") {
				t.Fatal("review SQL contains an unresolved database target")
			}
			if step.Kind == "procedure" {
				helperFound = strings.Contains(step.SQL, "HEX(trigger_schema)='"+fmt.Sprintf("%X", []byte(before.Database))+"'")
			}
		}
		if !helperFound {
			t.Fatal("review helper SQL was not bound to the observed database")
		}
	}
	after, err := store.AuditSchema(t.Context(), db)
	if err != nil || before.SHA256 != after.SHA256 {
		t.Fatal("empty review initialized schema or changed its defaults", err)
	}
	// A database containing only a routine is not an empty initialization target.
	if err := db.Exec("CREATE PROCEDURE model_plan_existing_routine() SELECT 1").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec("DROP PROCEDURE model_plan_existing_routine") })
	blocked, err := store.PlanModelSchema(t.Context(), db)
	if err != nil || blocked.Status != "existing_database_requires_explicit_adoption" || len(blocked.Statements) != 0 {
		t.Fatal("routine-only database was treated as empty", err)
	}
}
