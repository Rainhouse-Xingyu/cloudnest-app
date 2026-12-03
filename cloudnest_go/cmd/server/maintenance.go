package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"cloudenest_go/internal/auth"
	storageMysql "cloudenest_go/internal/storage/mysql"
	"cloudenest_go/internal/store"
)

type maintenanceCommand struct {
	kind          string
	userID        int64
	username      string
	limitBytes    int64
	reservationID int64
	evidence      string
}

func parseMaintenanceArgs(args []string) (maintenanceCommand, bool, error) {
	if len(args) == 0 {
		return maintenanceCommand{}, false, nil
	}
	switch args[0] {
	case "apply-mysql-time", "rollback-mysql-time", "plan-model-migrations", "apply-model-migrations", "plan-model-schema", "audit-schema", "plan-mysql-time", "audit-mysql-time", "audit-frp-configs", "encrypt-frp-configs", "migrate", "bootstrap-admin", "audit-file-names", "migrate-file-names", "audit-storage-references", "migrate-storage-references", "gc-storage", "prune-read-leases", "audit-transfers", "reconcile-transfers":
		if len(args) != 1 {
			return maintenanceCommand{}, true, errors.New("maintenance command does not accept extra arguments")
		}
		return maintenanceCommand{kind: args[0]}, true, nil
	case "reconcile-frp-reservation":
		usage := errors.New("usage: cloudnest reconcile-frp-reservation <positive-reservation-id> [--confirm-decommissioned <evidence-reference>]")
		if len(args) != 2 && len(args) != 4 {
			return maintenanceCommand{}, true, usage
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || id <= 0 {
			return maintenanceCommand{}, true, usage
		}
		command := maintenanceCommand{kind: args[0], reservationID: id}
		if len(args) == 4 {
			if args[2] != "--confirm-decommissioned" || !storageMysql.ValidFRPReservationEvidence(args[3]) {
				return maintenanceCommand{}, true, usage
			}
			command.evidence = args[3]
		}
		return command, true, nil
	case "set-transfer-limit":
		if len(args) != 2 {
			return maintenanceCommand{}, true, errors.New("usage: cloudnest set-transfer-limit <positive-bytes>; DATA_DIR must be explicit")
		}
		value, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || value <= 0 || value > 4<<40 {
			return maintenanceCommand{}, true, errors.New("transfer limit must be positive and no larger than 4 TiB")
		}
		return maintenanceCommand{kind: args[0], limitBytes: value}, true, nil
	case "reset-password":
		if len(args) != 3 {
			return maintenanceCommand{}, true, errors.New("usage: cloudnest reset-password <positive-user-id> <exact-username>; password is read from stdin, never argv")
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || id <= 0 || args[2] == "" {
			return maintenanceCommand{}, true, errors.New("positive user ID and exact username are required")
		}
		return maintenanceCommand{kind: args[0], userID: id, username: args[2]}, true, nil
	default:
		return maintenanceCommand{}, false, nil
	}
}

func readMySQLTimePlanRequest(input io.Reader) (store.MySQLTimePlanRequest, error) {
	const limit = 1 << 20
	invalid := errors.New("plan-mysql-time requires one JSON request of at most 1 MiB on private stdin")
	raw, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil || len(raw) > limit {
		return store.MySQLTimePlanRequest{}, invalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var request store.MySQLTimePlanRequest
	if err := decoder.Decode(&request); err != nil {
		return store.MySQLTimePlanRequest{}, invalid
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return store.MySQLTimePlanRequest{}, invalid
	}
	return request, nil
}

func readMySQLTimeExecution(input io.Reader, target any) error {
	const limit = 1 << 20
	invalid := errors.New("timestamp execution requires one strict JSON document of at most 1 MiB on private stdin")
	raw, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil || len(raw) > limit {
		return invalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return invalid
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return invalid
	}
	return nil
}

func readResetPassword(input io.Reader) (string, error) {
	// 72 bcrypt bytes plus optional CRLF. Read one extra byte to reject overflow.
	raw, err := io.ReadAll(io.LimitReader(input, 75))
	if err != nil {
		return "", errors.New("could not read password from stdin")
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if err := auth.ValidateNewPassword(password); err != nil {
		return "", err
	}
	return password, nil
}
