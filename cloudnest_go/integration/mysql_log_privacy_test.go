//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"cloudenest_go/internal/store"
	"cloudenest_go/model"
	mysqldriver "github.com/go-sql-driver/mysql"
)

// The child owns the production logger's stderr. No global logger or os.Stderr
// is replaced in the concurrent parent test process. Both connections pass the
// existing disposable-only database guard.
func TestMySQLLogPrivacy(t *testing.T) {
	if os.Getenv("CLOUDNEST_TEST_SQL_LOG_CHILD") == "1" {
		cfg := disposableConfig(t)
		canary := os.Getenv("CLOUDNEST_TEST_SQL_LOG_CANARY")
		if !strings.HasPrefix(canary, "sql-private-") || len(canary) > 50 {
			t.Fatal("invalid private logger fixture")
		}
		db, err := store.NewMySQL(cfg)
		if err != nil {
			t.Fatal("logger fixture connection failed")
		}
		sqlDB, err := db.DB()
		if err != nil {
			t.Fatal("logger fixture pool unavailable")
		}
		defer sqlDB.Close()
		err = db.Create(&model.User{Username: canary, Password: "unused-fixture-value", Status: 1}).Error
		var driverError *mysqldriver.MySQLError
		if !errors.As(err, &driverError) || driverError.Number != 1062 || !strings.Contains(driverError.Message, canary) {
			t.Fatal("actual driver did not return a value-bearing duplicate error")
		}
		var row struct {
			Delay int
			Value string
		}
		if err := db.Raw("SELECT SLEEP(1.05) AS delay, ? AS value", canary).Scan(&row).Error; err != nil || row.Value != canary {
			t.Fatal("actual slow bound query failed")
		}
		return
	}
	f := newFixture(t)
	canary := fmt.Sprintf("sql-private-%d", f.aliceID)
	if err := f.db.Create(&model.User{Username: canary, Password: "unused-fixture-value", Status: 1}).Error; err != nil {
		t.Fatal("cannot seed private logger duplicate")
	}
	command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMySQLLogPrivacy$", "-test.v")
	command.Env = append(os.Environ(), "CLOUDNEST_TEST_SQL_LOG_CHILD=1", "CLOUDNEST_TEST_SQL_LOG_CANARY="+canary)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatal("isolated SQL logger child failed; raw diagnostic intentionally withheld")
	}
	if bytes.Contains(stderr.Bytes(), []byte(canary)) {
		t.Fatal("production SQL log disclosed a bound value through a driver error")
	}
	var sawDuplicate, sawSlow bool
	for _, line := range strings.Split(strings.TrimSpace(stderr.String()), "\n") {
		var event struct {
			Event       string `json:"event"`
			Kind        string `json:"kind"`
			MySQLNumber uint16 `json:"mysql_number"`
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil || event.Event != "database_log" {
			t.Fatal("SQL logger did not emit the bounded structured contract")
		}
		if event.Kind == "query_error" && event.MySQLNumber == 1062 {
			sawDuplicate = true
		}
		if event.Kind == "slow_query" {
			sawSlow = true
		}
	}
	if !sawDuplicate || !sawSlow {
		t.Fatal("missing actual driver error or slow-query observation")
	}
}
