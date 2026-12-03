package main

import (
	"strings"
	"testing"

	"cloudenest_go/internal/store"
)

func TestMaintenanceRejectsAmbiguousTargetsAndPasswordArguments(t *testing.T) {
	for _, args := range [][]string{
		{"plan-model-schema", "extra"},
		{"plan-model-migrations", "extra"}, {"apply-model-migrations", "extra"},
		{"audit-schema", "extra"},
		{"plan-mysql-time", "extra"},
		{"apply-mysql-time", "extra"}, {"rollback-mysql-time", "extra"},
		{"audit-mysql-time", "extra"},
		{"reconcile-frp-reservation", "0"}, {"reconcile-frp-reservation", "1", "CHG-42"}, {"reconcile-frp-reservation", "1", "--confirm-decommissioned", ""}, {"reconcile-frp-reservation", "1", "--confirm-decommissioned", "invalid\nreference"},
		{"audit-frp-configs", "extra"}, {"encrypt-frp-configs", "extra"}, {"reset-password"}, {"reset-password", "1"}, {"reset-password", "0", "alice"},
		{"reset-password", "-1", "alice"}, {"reset-password", "1", ""},
		{"reset-password", "alice", "alice"}, {"reset-password", "1", "alice", "secret-must-not-be-argv"},
		{"audit-transfers", "extra"}, {"reconcile-transfers", "extra"}, {"set-transfer-limit"}, {"set-transfer-limit", "0"}, {"set-transfer-limit", "-1"}, {"set-transfer-limit", "8GiB"}, {"set-transfer-limit", "32", "extra"},
		{"gc-storage", "extra"}, {"prune-read-leases", "extra"}, {"migrate-storage-references", "extra"}, {"audit-storage-references", "extra"}, {"migrate-file-names", "extra"}, {"audit-file-names", "extra"}, {"migrate", "extra"}, {"bootstrap-admin", "extra"},
	} {
		_, recognized, err := parseMaintenanceArgs(args)
		if !recognized || err == nil {
			t.Fatalf("unsafe maintenance args accepted: %q", args[:1])
		}
		if strings.Contains(err.Error(), "secret-must-not-be-argv") {
			t.Fatal("error leaked input")
		}
	}
	cmd, recognized, err := parseMaintenanceArgs([]string{"reset-password", "42", "Alice"})
	if err != nil || !recognized || cmd.userID != 42 || cmd.username != "Alice" {
		t.Fatal("exact target lost")
	}
}

func TestTimestampExecutionStdinIsBoundedAndStrict(t *testing.T) {
	for _, raw := range []string{"", "{} {}", "{} null", `{"unknown":"private-fixture"}`, `{"plan":{"cells":[{"row_id":1.5}]}}`, strings.Repeat(" ", (1<<20)+1)} {
		var request store.MySQLTimeApplyRequest
		if err := readMySQLTimeExecution(strings.NewReader(raw), &request); err == nil || strings.Contains(err.Error(), "private-fixture") {
			t.Fatal("unsafe timestamp input accepted or echoed")
		}
	}
	for _, kind := range []string{"apply-mysql-time", "rollback-mysql-time"} {
		command, recognized, err := parseMaintenanceArgs([]string{kind})
		if err != nil || !recognized || command.kind != kind {
			t.Fatal("timestamp command unavailable", err)
		}
	}
}

func TestTimestampPlanStdinRejectsAmbiguousOrOversizedDocuments(t *testing.T) {
	for _, raw := range []string{"", "{} {}", "{} null", `{"unknown":"fixture-private-value"}`, `{"version":1,"cells":[{"row_id":1.5}]}`, strings.Repeat(" ", (1<<20)+1)} {
		if _, err := readMySQLTimePlanRequest(strings.NewReader(raw)); err == nil || strings.Contains(err.Error(), "fixture-private-value") {
			t.Fatal("ambiguous input accepted or raw input exposed")
		}
	}
	request, err := readMySQLTimePlanRequest(strings.NewReader(`{"version":1,"cells":[{"table":"file","column":"create_time","row_id":1,"source_zone":"UTC","evidence":"CHG-1"}]}`))
	if err != nil || request.Version != 1 || len(request.Cells) != 1 || request.Cells[0].Evidence != "CHG-1" {
		t.Fatal("valid bounded request lost", err)
	}
}

func TestPasswordStdinBoundaries(t *testing.T) {
	for _, input := range []string{"", "short", strings.Repeat("a", 73), strings.Repeat("a", 5000), " secret-is-padded ", "password-with\nembedded-newline", "password-with\x00null", "CHANGE_ME-123456789"} {
		if _, err := readResetPassword(strings.NewReader(input)); err == nil {
			t.Fatal("invalid password input accepted")
		}
	}
	for _, suffix := range []string{"", "\n", "\r\n"} {
		want := strings.Repeat("a", 72)
		got, err := readResetPassword(strings.NewReader(want + suffix))
		if err != nil || got != want {
			t.Fatal("valid bounded stdin password rejected")
		}
	}
}
