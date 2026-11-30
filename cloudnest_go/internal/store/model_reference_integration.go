//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"

	"cloudenest_go/model"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Reference-only ORM initializer for schema parity and legacy regression
// fixtures. It is excluded from production binaries. Product migration tests
// call PlanModelMigration/ApplyModelMigration against empty or pinned legacy
// databases instead of using this helper as an upgrade implementation.
func guardModelReferenceFixture(db *gorm.DB) error {
	dialector, ok := db.Dialector.(*mysql.Dialector)
	if !ok {
		return errors.New("reference fixture requires private MySQL")
	}
	parsed, err := mysqldriver.ParseDSN(dialector.DSN)
	if err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(parsed.Addr)
	if err != nil || parsed.Net != "tcp" || host != "127.0.0.1" || parsed.DBName != "cloudnest_test" || parsed.User != "cloudnest_test" || os.Getenv("CLOUDNEST_TEST_DISPOSABLE") != "1" {
		return errors.New("reference ORM initializer requires a guarded disposable test database")
	}
	var database string
	if err := db.Raw("SELECT DATABASE()").Row().Scan(&database); err != nil {
		return err
	}
	if database != "cloudnest_test" {
		return errors.New("unexpected private fixture schema")
	}
	return nil
}

// Migrate restores synthetic regression fixtures. A completed model ledger is
// not automatically repaired in production; tests which deliberately remove
// objects use the reference initializer to restore their own private fixture.
func Migrate(db *gorm.DB) error {
	if err := MigrateReferenceModels(db); err != nil {
		return err
	}
	journal, err := readModelMigrationJournal(db)
	if err != nil {
		return err
	}
	if journal != nil {
		if journal.State != "complete" {
			return ErrModelMigration
		}
		return nil
	}
	plan, err := PlanModelMigration(context.Background(), db)
	if err != nil {
		return err
	}
	return ApplyModelMigration(context.Background(), db, plan)
}

func MigrateReferenceModels(db *gorm.DB) error {
	if err := guardModelReferenceFixture(db); err != nil {
		return err
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.Role{},
		&model.UserRole{},
		&model.UserPathPermission{},
		&model.Storage{},
		&model.StorageReadLease{},
		&model.StorageGarbage{},
		&model.Workspace{},
		&model.WorkspaceUser{},
		&model.File{},
		&model.FileNamespace{},
		&model.FileVersion{},
		&model.FilePermission{},
		&model.UploadTask{},
		&model.TransferVolume{},
		&model.TransferArtifact{},
		&model.StorageQuotaPolicy{},
		&model.UserStorageLedger{},
		&model.UploadChunk{},
		&model.Share{},
		&model.OperationLog{},
		&model.SystemSetting{},
		&model.LivePhoto{},
		&model.Device{},
		&model.AgentBinding{},
		&model.AgentCommand{},
		&model.FrpMappingPool{},
		&model.FrpReservation{},
		&model.FrpReservationSchema{},
		&model.FrpConfig{},
		&model.FrpServer{},
		&model.FrpServerRevision{},
		&model.AiMetadata{},
		&model.AiTask{},
		&model.AIIndexJob{},
		&model.AIIndexDocument{},
		&model.AIIndexChunk{},
	); err != nil {
		return fmt.Errorf("migrate schema failed: %w", err)
	}

	if err := migrateLivePhotoSchema(db); err != nil {
		return err
	}
	if err := prepareMappingSchema(db); err != nil {
		return err
	}
	if err := installReservationSchema(db); err != nil {
		return err
	}
	if err := upgradeScopedMappingSchema(db); err != nil {
		return err
	}
	if err := installAgentTriggers(db); err != nil {
		return fmt.Errorf("agent identity migration: %w", err)
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&model.StorageQuotaPolicy{ID: 1}).Error
}
