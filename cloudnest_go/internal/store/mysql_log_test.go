package store

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm/logger"
)

type unformattableSQLValue struct{}

func (unformattableSQLValue) String() string { panic("sensitive value formatted") }

type unformattableSQLError struct{}

func (unformattableSQLError) Error() string { panic("sensitive error formatted") }

func decodeDatabaseEvents(t *testing.T, output string) []map[string]any {
	t.Helper()
	var result []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		var event map[string]any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal("invalid database JSON", err)
		}
		if event["version"] != float64(1) || event["event"] != "database_log" {
			t.Fatal("invalid version/event")
		}
		stamp, ok := event["time_utc"].(string)
		if !ok {
			t.Fatal("missing timestamp")
		}
		date, err := time.Parse(time.RFC3339Nano, stamp)
		_, offset := date.Zone()
		if err != nil || offset != 0 || !strings.HasSuffix(stamp, "Z") {
			t.Fatal("timestamp is not UTC")
		}
		for key := range event {
			switch key {
			case "version", "event", "time_utc", "kind", "latency_ms", "rows_affected", "error_class", "mysql_number", "sql_state":
			default:
				t.Fatal("unexpected database log field", key)
			}
		}
		result = append(result, event)
	}
	return result
}

func TestDatabaseLoggerNeverFormatsSensitiveDiagnostics(t *testing.T) {
	var output bytes.Buffer
	l := newDatabaseLogger(&output).LogMode(logger.Info)
	ctx := context.Background()
	query := func() (string, int64) { return "SELECT 'private-sql-body'", 9 }
	l.Info(ctx, "private-message-%v", unformattableSQLValue{})
	l.Warn(ctx, "private-warning-%v", unformattableSQLValue{})
	l.Error(ctx, "private-error-%v", unformattableSQLError{})
	l.Trace(ctx, time.Now(), query, unformattableSQLError{})
	err := fmt.Errorf("private-wrapper: %w", &mysqldriver.MySQLError{Number: 1062, SQLState: [5]byte{'2', '3', '0', '0', '0'}, Message: "private-duplicate"})
	l.Trace(ctx, time.Now().Add(-2*time.Second), query, err)
	if strings.Contains(output.String(), "private-") {
		t.Fatal("sensitive diagnostic logged")
	}
	events := decodeDatabaseEvents(t, output.String())
	if len(events) != 5 || events[3]["error_class"] != "database" || events[4]["kind"] != "query_error" || events[4]["mysql_number"] != float64(1062) || events[4]["sql_state"] != "23000" || events[4]["rows_affected"] != float64(9) {
		t.Fatal("safe classification/trace metadata missing")
	}
	filter, ok := l.(interface {
		ParamsFilter(context.Context, string, ...any) (string, []any)
	})
	if !ok {
		t.Fatal("parameter filtering missing")
	}
	_, bindings := filter.ParamsFilter(ctx, "SELECT ?", unformattableSQLValue{})
	if bindings != nil {
		t.Fatal("bindings retained for interpolation")
	}
}

func TestDatabaseLoggerLevelsAndErrorClasses(t *testing.T) {
	var output bytes.Buffer
	base := newDatabaseLogger(&output)
	ctx := context.Background()
	// Suppressed paths must not even construct a statement string.
	for _, l := range []logger.Interface{base, base.LogMode(logger.Silent)} {
		l.Trace(ctx, time.Now(), func() (string, int64) { t.Fatal("suppressed query materialized"); return "", 0 }, nil)
	}
	base.Trace(ctx, time.Now(), func() (string, int64) { t.Fatal("normal not-found logged"); return "", 0 }, logger.ErrRecordNotFound)
	if output.Len() != 0 {
		t.Fatal("unexpected default log")
	}
	query := func() (string, int64) { return "private-query", -1 }
	base.Trace(ctx, time.Now().Add(-2*time.Second), query, nil)
	base.Trace(ctx, time.Now(), query, context.Canceled)
	base.Trace(ctx, time.Now(), query, context.DeadlineExceeded)
	base.Trace(ctx, time.Now(), query, driver.ErrBadConn)
	base.Trace(ctx, time.Now(), query, errors.New("private-database-detail"))
	base.Trace(ctx, time.Now(), query, &mysqldriver.MySQLError{Number: 1234, SQLState: [5]byte{'a', '\n', 'b', 'c', 'd'}, Message: "private-value"})
	base.LogMode(logger.Info).Trace(ctx, time.Now().Add(time.Hour), query, nil)
	base.LogMode(logger.Silent).Error(ctx, "private-unlogged")
	if strings.Contains(output.String(), "private-") {
		t.Fatal("private value logged")
	}
	events := decodeDatabaseEvents(t, output.String())
	if len(events) != 7 || events[0]["kind"] != "slow_query" || events[1]["error_class"] != "canceled" || events[2]["error_class"] != "deadline" || events[3]["error_class"] != "bad_connection" || events[4]["error_class"] != "database" || events[5]["sql_state"] != nil || events[6]["kind"] != "query_info" {
		t.Fatal("level/classification contract violated")
	}
}

func TestDatabaseLoggerConcurrentRecordsStayWhole(t *testing.T) {
	var output bytes.Buffer
	l := newDatabaseLogger(&output)
	var workers sync.WaitGroup
	for range 96 {
		workers.Go(func() {
			l.Trace(context.Background(), time.Now(), func() (string, int64) { return "not logged", 1 }, context.DeadlineExceeded)
		})
	}
	workers.Wait()
	if got := len(decodeDatabaseEvents(t, output.String())); got != 96 {
		t.Fatal("lost or interleaved records", got)
	}
}
