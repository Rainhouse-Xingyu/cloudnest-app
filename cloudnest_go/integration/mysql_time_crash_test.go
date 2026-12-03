//go:build integration

package integration

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cloudenest_go/internal/store"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type timeCrashLogger struct {
	logger.Interface
	signal string
}

func (l *timeCrashLogger) LogMode(level logger.LogLevel) logger.Interface {
	l.Interface = l.Interface.LogMode(level)
	return l
}
func (l *timeCrashLogger) Trace(ctx context.Context, start time.Time, fc func() (string, int64), err error) {
	query, rows := fc()
	if err == nil && strings.HasPrefix(query, "UPDATE `file` SET") {
		if err := os.WriteFile(l.signal, []byte("uncommitted SQL completed"), 0600); err != nil {
			panic(err)
		}
		select {}
	}
	l.Interface.Trace(ctx, start, func() (string, int64) { return query, rows }, err)
}

// A child test process executes the real transaction against the parent's
// guarded MySQL. The only hook observes an actual SQL completion; it supplies
// neither rows nor a replacement application executor.
func TestMySQLTimeExecutionProcessCrash(t *testing.T) {
	if source := os.Getenv("CLOUDNEST_TIME_CRASH_REQUEST"); source != "" {
		raw, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		var request store.MySQLTimeApplyRequest
		if err := json.Unmarshal(raw, &request); err != nil {
			t.Fatal(err)
		}
		cfg := disposableConfig(t)
		db, err := store.NewMySQL(cfg)
		if err != nil {
			t.Fatal(err)
		}
		signal := os.Getenv("CLOUDNEST_TIME_CRASH_SIGNAL")
		if os.Getenv("CLOUDNEST_TIME_CRASH_MODE") == "before_commit" {
			db = db.Session(&gorm.Session{Logger: &timeCrashLogger{Interface: logger.Default, signal: signal}})
		}
		if _, err := store.ApplyMySQLTime(t.Context(), db, cfg.MySQLDSN, request); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(signal, []byte("committed without returning receipt to caller"), 0600); err != nil {
			t.Fatal(err)
		}
		select {}
	}
	for _, mode := range []string{"before_commit", "after_commit"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			file := f.upload(t, f.alice, "time-crash-"+mode+".txt", []byte("real transaction crash "+mode))
			if err := f.db.Exec("UPDATE file SET create_time='2025-12-31 23:30:00',update_time='2020-01-02 03:04:05' WHERE id=?", file.ID).Error; err != nil {
				t.Fatal(err)
			}
			request := timeApplyRequest(t, f, timeSelection(file.ID, "create_time", "America/Phoenix"))
			gen := timeGeneration(t, f, file.ID)
			private := t.TempDir()
			source, signal := filepath.Join(private, "request.json"), filepath.Join(private, "boundary")
			raw, _ := json.Marshal(request)
			if err := os.WriteFile(source, raw, 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestMySQLTimeExecutionProcessCrash$")
			child.Env = append(os.Environ(), "CLOUDNEST_TIME_CRASH_REQUEST="+source, "CLOUDNEST_TIME_CRASH_SIGNAL="+signal, "CLOUDNEST_TIME_CRASH_MODE="+mode)
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if child.ProcessState == nil {
					child.Process.Kill()
					child.Wait()
				}
			})
			deadline := time.Now().Add(10 * time.Second)
			for {
				if _, err := os.Stat(signal); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("child did not reach actual SQL boundary")
				}
				time.Sleep(20 * time.Millisecond)
			}
			if err := child.Process.Kill(); err != nil {
				t.Fatal(err)
			}
			if err := child.Wait(); err == nil {
				t.Fatal("child was not killed")
			}
			// Wait for MySQL to observe the killed connection and release its
			// session lock. This is not a delay-based proof of transaction state.
			deadline = time.Now().Add(5 * time.Second)
			lock := fmt.Sprintf("cn:time:%x", sha256.Sum256([]byte(request.Plan.Database)))[:63]
			for {
				var free int
				if err := f.db.Raw("SELECT IS_FREE_LOCK(?)", lock).Scan(&free).Error; err != nil {
					t.Fatal(err)
				}
				if free == 1 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("killed executor retained lock")
				}
				time.Sleep(20 * time.Millisecond)
			}
			create, update := timeRaw(t, f, file.ID)
			wanted := "2025-12-31 23:30:00.000000"
			wantedGen := gen
			if mode == "after_commit" {
				wanted = "2026-01-01 06:30:00.000000"
				wantedGen++
			}
			if create != wanted || update != "2020-01-02 03:04:05.000000" || timeGeneration(t, f, file.ID) != wantedGen {
				t.Fatal("crash left partial or incorrect committed state")
			}
			receipt, err := store.ApplyMySQLTime(t.Context(), f.db, f.cfg.MySQLDSN, request)
			if err != nil {
				t.Fatal(err)
			}
			if receipt.AuditID <= 0 || timeGeneration(t, f, file.ID) != gen+1 {
				t.Fatal("crash recovery applied more than once")
			}
		})
	}
}
