package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"cloudenest_go/internal/aiindex"
	"cloudenest_go/internal/app"
	"cloudenest_go/internal/config"
	"cloudenest_go/internal/frpconfig"
	"cloudenest_go/internal/indexqueue"
	storageMaintenance "cloudenest_go/internal/maintenance"
	"cloudenest_go/internal/pdfextract"
	"cloudenest_go/internal/service"
	"cloudenest_go/internal/service/contract"
	storageMysql "cloudenest_go/internal/storage/mysql"
	"cloudenest_go/internal/store"
	"cloudenest_go/internal/transfer"

	"github.com/joho/godotenv"
)

var (
	buildVersion = "dev"
	buildCommit  = "none"
	buildTime    = "unknown"
)

func main() {
	if handled, code := pdfextract.Helper(os.Args[1:]); handled {
		os.Exit(code)
	}
	loadEnv()

	cfg := config.Load()
	args := os.Args[1:]
	maintenance, recognized, err := parseMaintenanceArgs(args)
	if err != nil {
		log.Fatal(err)
	}
	if recognized {
		args = nil
	}
	if err := applyCLIOverrides(&cfg, args); err != nil {
		log.Fatalf("启动参数错误: %v", err)
	}
	modelPlanCommand := maintenance.kind == "plan-model-migrations" || maintenance.kind == "apply-model-migrations" || maintenance.kind == "migrate"
	timeExecutionCommand := maintenance.kind == "apply-mysql-time" || maintenance.kind == "rollback-mysql-time"
	databaseOnly := timeExecutionCommand || modelPlanCommand || maintenance.kind == "plan-model-schema" || maintenance.kind == "audit-schema" || maintenance.kind == "plan-mysql-time" || maintenance.kind == "audit-mysql-time" || maintenance.kind == "reconcile-frp-reservation" || maintenance.kind == "audit-frp-configs" || maintenance.kind == "encrypt-frp-configs" || maintenance.kind == "audit-file-names" || maintenance.kind == "migrate-file-names" || maintenance.kind == "audit-storage-references" || maintenance.kind == "migrate-storage-references" || maintenance.kind == "gc-storage" || maintenance.kind == "prune-read-leases" || maintenance.kind == "audit-transfers" || maintenance.kind == "reconcile-transfers" || maintenance.kind == "set-transfer-limit"
	if databaseOnly {
		err = cfg.ValidateDatabase()
	} else {
		err = cfg.Validate()
	}
	if err != nil {
		log.Fatalf("配置错误: %v", err)
	}
	if cfg.FRPKeyFile != "" && !modelPlanCommand && maintenance.kind != "audit-schema" && maintenance.kind != "plan-model-schema" {
		cfg.FRPKeys, err = frpconfig.LoadFile(cfg.FRPKeyFile)
		if err != nil {
			log.Fatal(err)
		}
	}
	if (maintenance.kind == "audit-frp-configs" || maintenance.kind == "encrypt-frp-configs") && cfg.FRPKeys == nil {
		log.Fatal(frpconfig.ErrUnavailable)
	}
	if maintenance.kind == "bootstrap-admin" {
		if err := store.ValidateBootstrapPassword(os.Getenv("CLOUDNEST_BOOTSTRAP_PASSWORD")); err != nil {
			log.Fatal(err)
		}
	}

	var resetPassword string
	if maintenance.kind == "reset-password" {
		info, err := os.Stdin.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice != 0 {
			log.Fatal("reset-password requires a private pipe/file on stdin; terminal echo input is refused")
		}
		resetPassword, err = readResetPassword(os.Stdin)
		if err != nil {
			log.Fatal(err)
		}
	}

	var timeApplyRequest store.MySQLTimeApplyRequest
	var timeReceipt store.MySQLTimeReceipt
	if timeExecutionCommand {
		info, statErr := os.Stdin.Stat()
		if statErr != nil || info.Mode()&os.ModeCharDevice != 0 {
			log.Fatal("timestamp execution requires a reviewed request/receipt on private stdin")
		}
		var target any = &timeApplyRequest
		if maintenance.kind == "rollback-mysql-time" {
			target = &timeReceipt
		}
		if err := readMySQLTimeExecution(os.Stdin, target); err != nil {
			log.Fatal(err)
		}
	}

	var timePlanRequest store.MySQLTimePlanRequest
	if maintenance.kind == "plan-mysql-time" {
		info, statErr := os.Stdin.Stat()
		if statErr != nil || info.Mode()&os.ModeCharDevice != 0 {
			log.Fatal("plan-mysql-time requires a private pipe/file on stdin")
		}
		timePlanRequest, err = readMySQLTimePlanRequest(os.Stdin)
		if err != nil {
			log.Fatal(err)
		}
	}

	var modelPlan store.ModelMigrationPlan
	if maintenance.kind == "apply-model-migrations" || maintenance.kind == "migrate" {
		info, statErr := os.Stdin.Stat()
		if statErr != nil || info.Mode()&os.ModeCharDevice != 0 {
			log.Fatal("apply-model-migrations (and migrate alias) requires a reviewed version-two JSON plan on private stdin; first run plan-model-migrations")
		}
		modelPlan, err = store.DecodeModelMigrationPlan(os.Stdin)
		if err != nil {
			log.Fatal(err)
		}
	}

	db, err := store.NewMySQL(cfg)
	if err != nil {
		log.Fatalf("初始化 MySQL 失败: %s", explainStartupError(err))
	}

	if maintenance.kind != "migrate" && !databaseOnly {
		if err := store.CheckAuthSchema(db); err != nil {
			log.Fatal(err)
		}
	}
	// Inventory/planning stays available on incomplete legacy databases. All
	// ordinary startup and mutating maintenance require a completed model ledger.
	modelReadOnly := modelPlanCommand || maintenance.kind == "audit-schema" || maintenance.kind == "plan-model-schema" || maintenance.kind == "plan-mysql-time" || maintenance.kind == "audit-mysql-time" || strings.HasPrefix(maintenance.kind, "audit-")
	if !modelReadOnly {
		if err := store.CheckModelMigrationReady(db); err != nil {
			log.Fatal(err)
		}
	}
	if maintenance.kind != "" {
		switch maintenance.kind {
		case "plan-model-migrations":
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			plan, planErr := store.PlanModelMigration(ctx, db)
			err = planErr
			if err == nil {
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				err = encoder.Encode(plan)
			}
		case "apply-model-migrations", "migrate":
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			err = store.ApplyModelMigration(ctx, db, modelPlan)
		case "plan-model-schema":
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var plan store.ModelSchemaPlan
			plan, err = store.PlanModelSchema(ctx, db)
			if err == nil {
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				err = encoder.Encode(plan)
			}
		case "audit-schema":
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var report store.SchemaAudit
			report, err = store.AuditSchema(ctx, db)
			if err == nil {
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				err = encoder.Encode(report)
			}
		case "apply-mysql-time", "rollback-mysql-time":
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var receipt store.MySQLTimeReceipt
			if maintenance.kind == "apply-mysql-time" {
				receipt, err = store.ApplyMySQLTime(ctx, db, cfg.MySQLDSN, timeApplyRequest)
			} else {
				receipt, err = store.RollbackMySQLTime(ctx, db, cfg.MySQLDSN, timeReceipt)
			}
			if err == nil {
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				err = encoder.Encode(receipt)
			}

		case "plan-mysql-time":
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var plan store.MySQLTimePlan
			plan, err = store.PlanMySQLTime(ctx, db, cfg.MySQLDSN, timePlanRequest)
			if err == nil {
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				err = encoder.Encode(plan)
			}
		case "audit-mysql-time":
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var report store.MySQLTimeAudit
			report, err = store.AuditMySQLTime(ctx, db)
			if err == nil {
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				err = encoder.Encode(report)
				if err == nil && report.Truncated {
					err = store.ErrMySQLTimeAuditTruncated
				}
			}
		case "reconcile-frp-reservation":
			if err = store.CheckAgentSchema(db); err != nil {
				break
			}
			var report storageMysql.FRPReservationReview
			report, err = storageMysql.NewFrpRepo(db).ReconcileReservation(context.Background(), maintenance.reservationID, maintenance.evidence)
			if err == nil {
				err = json.NewEncoder(os.Stdout).Encode(report)
			}
		case "audit-frp-configs", "encrypt-frp-configs":
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var report storageMysql.FRPEncryptionReport
			report, err = storageMysql.NewFrpRepo(db, cfg.FRPKeys).ReencryptConfigs(ctx, maintenance.kind == "audit-frp-configs")
			if encodeErr := json.NewEncoder(os.Stdout).Encode(report); err == nil {
				err = encodeErr
			}
		case "audit-file-names":
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var report store.FileNameAudit
			report, err = store.AuditFileNames(ctx, db)
			if err == nil {
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				err = encoder.Encode(report)
				if err == nil && report.HasFindings() {
					err = store.ErrFileNameAuditFindings
				}
			}
		case "audit-storage-references":
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var report store.StorageReferenceAudit
			report, err = store.AuditStorageReferences(ctx, db)
			if err == nil {
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				err = encoder.Encode(report)
				if err == nil && report.HasFindings() {
					err = store.ErrStorageReferenceFindings
				}
			}
		case "audit-transfers", "reconcile-transfers", "set-transfer-limit":
			if strings.TrimSpace(os.Getenv("DATA_DIR")) == "" {
				log.Fatal("transfer maintenance requires explicit DATA_DIR")
			}
			if err = store.CheckFileSchema(db); err != nil {
				break
			}
			ctx, stop := context.WithTimeout(context.Background(), 10*time.Minute)
			defer stop()
			manager := transfer.NewManager(db, cfg)
			if maintenance.kind == "set-transfer-limit" {
				err = manager.SetLimit(ctx, maintenance.limitBytes)
				break
			}
			var report transfer.Report
			if maintenance.kind == "audit-transfers" {
				report, err = manager.Audit(ctx)
			} else {
				report, err = manager.Reconcile(ctx)
			}
			if err == nil || errors.Is(err, transfer.ErrPending) {
				err = errors.Join(err, json.NewEncoder(os.Stdout).Encode(report))
			}
		case "gc-storage":
			if strings.TrimSpace(os.Getenv("DATA_DIR")) == "" {
				log.Fatal("gc-storage requires explicit DATA_DIR; no default root is used")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			var report storageMaintenance.GCReport
			report, err = storageMaintenance.RunStorageGC(ctx, db, filepath.Join(strings.TrimSpace(cfg.DataDir), "storage"))
			if err == nil || errors.Is(err, storageMaintenance.ErrGCPending) {
				err = errors.Join(err, json.NewEncoder(os.Stdout).Encode(report))
			}
		case "prune-read-leases":
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			var pruned int64
			pruned, err = storageMaintenance.PruneExpiredReadLeases(ctx, db)
			if err == nil {
				err = json.NewEncoder(os.Stdout).Encode(map[string]int64{"pruned": pruned})
			}
		case "migrate-storage-references":
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			err = store.MigrateStorageReferences(ctx, db)
		case "migrate-file-names":
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			err = store.MigrateFileNames(ctx, db)
		case "bootstrap-admin":
			err = store.BootstrapAdminUser(db, os.Getenv("CLOUDNEST_BOOTSTRAP_PASSWORD"))
		case "reset-password":
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			svc := service.NewAuthService(storageMysql.NewAuthRepo(db), nil, cfg)
			err = svc.ResetPasswordForOperator(ctx, maintenance.userID, maintenance.username, resetPassword)
		}
		if err != nil {
			log.Fatalf("维护命令失败: %s", explainStartupError(err))
		}
		log.Printf("维护命令 %s 完成", maintenance.kind)
		return
	}
	if err := store.CheckFileSchema(db); err != nil {
		log.Fatal(err)
	}
	if err := store.CheckAgentSchema(db); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		log.Fatalf("准备数据目录失败: %v", err)
	}

	rdb, err := store.NewRedis(context.Background(), cfg)
	if err != nil {
		log.Fatalf("初始化 Redis 失败: %s", explainStartupError(err))
	}

	container := app.NewContainer(cfg, db, rdb)
	embedding, err := aiindex.NewOllama(cfg.AIOllamaBaseURL, cfg.AIEmbeddingModel)
	if err != nil {
		log.Fatal("invalid AI embedding configuration")
	}
	vision, err := aiindex.NewOllama(cfg.AIOllamaBaseURL, cfg.AIOCRModel)
	if err != nil {
		log.Fatal("invalid OCR configuration")
	}
	indexWorker := indexqueue.NewWorker(db, container.Blobs, aiindex.NewProcessor(db, embedding).WithPDF(cfg.AIPDFBinDir, vision).WithHEIF(cfg.ImageHEIFHelper).Process)
	worker := container.FileHandler.Transfers
	if cfg.TransferMaintenanceDSN != "" {
		workerCfg := cfg
		workerCfg.MySQLDSN = cfg.TransferMaintenanceDSN
		maintenanceDB, err := store.NewMySQL(workerCfg)
		if err != nil {
			log.Fatal("transfer maintenance database unavailable")
		}
		first, err := transfer.DatabaseIdentity(context.Background(), db)
		if err != nil {
			log.Fatal("runtime database identity unavailable")
		}
		second, err := transfer.DatabaseIdentity(context.Background(), maintenanceDB)
		if err != nil || first != second {
			log.Fatal("transfer maintenance database must match runtime database")
		}
		if sqlDB, err := maintenanceDB.DB(); err == nil {
			defer sqlDB.Close()
		}
		worker = transfer.NewManager(maintenanceDB, workerCfg)
	}
	r := container.NewRouter()

	addr := net.JoinHostPort(cfg.BindAddr, cfg.AppPort)
	log.Printf("服务启动成功，监听地址: %s，数据目录: %s", addr, cfg.DataDir)
	server := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 5 * time.Minute, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 1 << 20}
	lifetime, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server.BaseContext = func(net.Listener) context.Context { return lifetime }
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); worker.Run(lifetime) }()
	indexDone := make(chan struct{})
	go func() { defer close(indexDone); indexWorker.Run(lifetime) }()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-lifetime.Done()
		closing, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(closing); err != nil {
			_ = server.Close()
		}
	}()
	var serveErr error
	if cfg.TLSCertFile != "" {
		server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		serveErr = server.ListenAndServeTLS(cfg.TLSCertFile, cfg.TLSKeyFile)
	} else {
		serveErr = server.ListenAndServe()
	}
	stop()
	<-workerDone
	<-indexDone
	<-shutdownDone
	if err := serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("启动 HTTP 服务失败: %s", explainStartupError(err))
	}
}

func explainStartupError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, contract.ErrTransferUnavailable) {
		return "transfer storage unavailable; review registry/schema/volume configuration"
	}
	msg := err.Error()
	lower := strings.ToLower(msg)

	switch {
	case strings.Contains(msg, "Error 1045") || strings.Contains(lower, "access denied for user"):
		return "数据库账号或密码错误（MySQL 拒绝访问），请检查 MYSQL_DSN。原始错误: " + msg
	case strings.Contains(lower, "connection refused"):
		return "连接被拒绝，请确认 MySQL/Redis 服务已启动并监听正确地址。原始错误: " + msg
	case strings.Contains(lower, "no such host"):
		return "无法解析数据库或 Redis 主机名，请检查配置。原始错误: " + msg
	case strings.Contains(lower, "unknown database"):
		return "数据库不存在，请先创建对应库。原始错误: " + msg
	case strings.Contains(lower, "noauth"):
		return "Redis 需要认证，请检查 REDIS_PASSWORD。原始错误: " + msg
	default:
		return msg
	}
}

func loadEnv() {
	// 优先读取当前工作目录，其次读取可执行文件所在目录，便于发布包直接运行。
	_ = godotenv.Load()

	exePath, err := os.Executable()
	if err != nil {
		return
	}
	exeEnv := filepath.Join(filepath.Dir(exePath), ".env")
	_ = godotenv.Overload(exeEnv)
}

func applyCLIOverrides(cfg *config.Config, args []string) error {
	if len(args) == 0 {
		return nil
	}

	if args[0] == "version" {
		printVersion()
		os.Exit(0)
	}

	if isHelpArg(args[0]) {
		printUsage()
		os.Exit(0)
	}

	if args[0] == "start" {
		args = args[1:]
	}

	if len(args) > 2 {
		return errors.New("用法: cloudnest [start] [port] [data_dir]")
	}

	if len(args) >= 1 && args[0] != "" {
		if !isValidPort(args[0]) {
			return fmt.Errorf("端口无效: %s", args[0])
		}
		cfg.AppPort = args[0]
	}

	if len(args) == 2 {
		cfg.DataDir = filepath.Clean(args[1])
	}

	return nil
}

func isHelpArg(s string) bool {
	return s == "-h" || s == "--help" || s == "help"
}

func isValidPort(s string) bool {
	p, err := strconv.Atoi(s)
	if err != nil {
		return false
	}
	return p > 0 && p <= 65535
}

func printUsage() {
	fmt.Println("CloudNest 服务端")
	fmt.Println("用法:")
	fmt.Println("  cloudnest")
	fmt.Println("  cloudnest <端口> <数据目录>")
	fmt.Println("  cloudnest start <端口> <数据目录>")
	fmt.Println("  cloudnest version")
	fmt.Println("  cloudnest reset-password <用户ID> <精确用户名>   从标准输入读取新密码并撤销该用户全部会话")
	fmt.Println("  cloudnest audit-mysql-time      只读 JSON 时间字段盘点；超过 1000 列标记截断并非零退出")
	fmt.Println("  cloudnest apply-mysql-time      从私有 stdin 应用带备份/停写证据的逐值请求，输出事务回执")
	fmt.Println("  cloudnest rollback-mysql-time   从私有 stdin 核对应用回执，以逐值 CAS 撤回本批转换")
	fmt.Println("  cloudnest plan-mysql-time       从私有 stdin 读取来源清单，输出只读逐值时间计划；最多 200 项，不执行修复")
	fmt.Println("  cloudnest audit-file-names      只读 JSON 名称冲突审计；发现问题时非零退出，不修改数据")
	fmt.Println("  cloudnest migrate-file-names    审计通过后显式安装版本化活动文件名唯一约束（先备份并停旧实例）")
	fmt.Println("  cloudnest audit-storage-references   只读 JSON 存储引用审计；包括回收站与旧版本，不读取或删除物理文件")
	fmt.Println("  cloudnest migrate-storage-references 显式安装文件/版本到存储的 RESTRICT 外键（先备份并停旧实例）")
	fmt.Println("  cloudnest gc-storage           显式 DATA_DIR，仅回收已托管、无引用/有效租约且经过两段 24 小时宽限期的对象")
	fmt.Println("  cloudnest audit-transfers      只读检查已登记临时存储额度与阻塞状态，需要显式 DATA_DIR")
	fmt.Println("  cloudnest reconcile-transfers  有界对账/清理已登记且不再使用的候选，需要显式 DATA_DIR")
	fmt.Println("  cloudnest set-transfer-limit <bytes> 设置当前本地卷的持久临时存储上限")
	fmt.Println("  cloudnest prune-read-leases    每次最多清理 256 条已过期内部读取租约，不删除文件")
	fmt.Println("  cloudnest reconcile-frp-reservation <id> [--confirm-decommissioned <evidence>]  核对历史占用，或凭停用证据解除阻挡")
	fmt.Println("  cloudnest audit-frp-configs     校验配置密文并统计明文/旧密钥记录（只读）")
	fmt.Println("  cloudnest encrypt-frp-configs   显式加密历史配置或重加密旧密钥版本（先备份并停旧实例）")
	fmt.Println("  cloudnest plan-model-migrations 只读生成绑定目标/结构的版本 2 模型计划（先停写并备份）")
	fmt.Println("  cloudnest apply-model-migrations 从私有 stdin 应用已审查的版本 2 计划，支持核对后恢复断点")
	fmt.Println("  cloudnest migrate              apply-model-migrations 别名，必须从 stdin 提供版本 2 计划")
	fmt.Println("  cloudnest bootstrap-admin      仅初始化空用户表，密码从 CLOUDNEST_BOOTSTRAP_PASSWORD 读取")
	fmt.Println("")
	fmt.Println("示例:")
	fmt.Println("  ./cloudnest 8080 ./data")
	fmt.Println("  ./cloudnest start 8080 /var/lib/cloudnest")
}

func printVersion() {
	fmt.Printf("cloudnest version=%s commit=%s build_time=%s\n", buildVersion, buildCommit, buildTime)
}
