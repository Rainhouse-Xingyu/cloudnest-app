package store

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"log"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm/logger"
)

// Parameterizing SQL alone does not redact a driver's Error(): duplicate-key
// diagnostics can repeat the bound value. Never format SQL, messages or args.
type databaseLogger struct {
	output *log.Logger
	level  logger.LogLevel
}

func newDatabaseLogger(output io.Writer) logger.Interface {
	return &databaseLogger{output: log.New(output, "", 0), level: logger.Warn}
}

func (l *databaseLogger) LogMode(level logger.LogLevel) logger.Interface {
	return &databaseLogger{output: l.output, level: level}
}

func (l *databaseLogger) Info(_ context.Context, _ string, _ ...any) {
	if l.level >= logger.Info {
		l.emit("orm_info", 0, nil, nil)
	}
}
func (l *databaseLogger) Warn(_ context.Context, _ string, _ ...any) {
	if l.level >= logger.Warn {
		l.emit("orm_warning", 0, nil, nil)
	}
}
func (l *databaseLogger) Error(_ context.Context, _ string, _ ...any) {
	if l.level >= logger.Error {
		l.emit("orm_error", 0, nil, nil)
	}
}

// Keep GORM from interpolating bindings even when it builds a trace lazily.
func (l *databaseLogger) ParamsFilter(_ context.Context, query string, _ ...any) (string, []any) {
	return query, nil
}

func (l *databaseLogger) Trace(_ context.Context, begin time.Time, query func() (string, int64), err error) {
	if l.level <= logger.Silent {
		return
	}
	elapsed := max(time.Since(begin), 0)
	kind := ""
	switch {
	case err != nil && !errors.Is(err, logger.ErrRecordNotFound) && l.level >= logger.Error:
		kind = "query_error"
	case elapsed > time.Second && l.level >= logger.Warn:
		kind = "slow_query"
	case l.level >= logger.Info:
		kind = "query_info"
	default:
		return
	}
	_, rows := query()
	if errors.Is(err, logger.ErrRecordNotFound) {
		err = nil
	}
	l.emit(kind, elapsed, &rows, err)
}

func (l *databaseLogger) emit(kind string, elapsed time.Duration, rows *int64, err error) {
	record := struct {
		Version       int     `json:"version"`
		Event         string  `json:"event"`
		Time          string  `json:"time_utc"`
		Kind          string  `json:"kind"`
		LatencyMillis float64 `json:"latency_ms,omitempty"`
		Rows          *int64  `json:"rows_affected,omitempty"`
		ErrorClass    string  `json:"error_class,omitempty"`
		MySQLNumber   uint16  `json:"mysql_number,omitempty"`
		SQLState      string  `json:"sql_state,omitempty"`
	}{Version: 1, Event: "database_log", Time: time.Now().UTC().Format(time.RFC3339Nano), Kind: kind,
		LatencyMillis: float64(elapsed) / float64(time.Millisecond), Rows: rows}
	if err != nil {
		record.ErrorClass = "database"
		var mysqlError *mysqldriver.MySQLError
		switch {
		case errors.As(err, &mysqlError):
			record.ErrorClass = "mysql"
			record.MySQLNumber = mysqlError.Number
			state := string(mysqlError.SQLState[:])
			if validSQLState(state) {
				record.SQLState = state
			}
		case errors.Is(err, context.Canceled):
			record.ErrorClass = "canceled"
		case errors.Is(err, context.DeadlineExceeded):
			record.ErrorClass = "deadline"
		case errors.Is(err, driver.ErrBadConn):
			record.ErrorClass = "bad_connection"
		}
	}
	encoded, marshalErr := json.Marshal(record)
	if marshalErr != nil {
		l.output.Print(`{"version":1,"event":"database_log_encoding_failed"}`)
		return
	}
	l.output.Print(string(encoded))
}

func validSQLState(state string) bool {
	if len(state) != 5 {
		return false
	}
	for _, c := range state {
		if c < '0' || c > '9' && c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}
