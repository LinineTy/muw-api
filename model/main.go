package model

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/clickhouse"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var commonGroupCol string
var commonKeyCol string
var commonTrueVal string
var commonFalseVal string

var logKeyCol string
var logGroupCol string

// jsonScanBytes 归一化 json 列的驱动返回值:不同驱动/协议模式下同一列可能
// 以 []byte 或 string 返回,静默丢弃 string 会导致字段被清零而不报错。
func jsonScanBytes(value any) []byte {
	switch v := value.(type) {
	case []byte:
		return v
	case string:
		return []byte(v)
	default:
		return nil
	}
}

func initCol() {
	// init common column names
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		commonGroupCol = `"group"`
		commonKeyCol = `"key"`
		commonTrueVal = "true"
		commonFalseVal = "false"
	} else {
		commonGroupCol = "`group`"
		commonKeyCol = "`key`"
		commonTrueVal = "1"
		commonFalseVal = "0"
	}
	switch common.LogDatabaseType() {
	case common.DatabaseTypePostgreSQL:
		logGroupCol = `"group"`
		logKeyCol = `"key"`
	default:
		logGroupCol = "`group`"
		logKeyCol = "`key`"
	}
}

var DB *gorm.DB

var LOG_DB *gorm.DB

func createRootAccountIfNeed() error {
	var user User
	//if user.Status != common.UserStatusEnabled {
	if err := DB.First(&user).Error; err != nil {
		common.SysLog("no user exists, create a root user for you: username is root, password is 123456")
		hashedPassword, err := common.Password2Hash("123456")
		if err != nil {
			return err
		}
		rootUser := User{
			Username:    "root",
			Password:    hashedPassword,
			Role:        common.RoleRootUser,
			Status:      common.UserStatusEnabled,
			DisplayName: "Root User",
			AccessToken: nil,
			Quota:       100000000,
		}
		DB.Create(&rootUser)
	}
	return nil
}

func CheckSetup() {
	setup := GetSetup()
	if setup == nil {
		// No setup record exists, check if we have a root user
		if RootUserExists() {
			common.SysLog("system is not initialized, but root user exists")
			// Create setup record
			newSetup := Setup{
				Version:       common.Version,
				InitializedAt: time.Now().Unix(),
			}
			err := DB.Create(&newSetup).Error
			if err != nil {
				common.SysLog("failed to create setup record: " + err.Error())
			}
			constant.Setup = true
		} else {
			common.SysLog("system is not initialized and no root user exists")
			constant.Setup = false
		}
	} else {
		// Setup record exists, system is initialized
		common.SysLog("system is already initialized at: " + time.Unix(setup.InitializedAt, 0).String())
		constant.Setup = true
	}
}

func isClickHouseDSN(dsn string) bool {
	return strings.HasPrefix(dsn, "clickhouse://") ||
		strings.HasPrefix(dsn, "tcp://") ||
		strings.HasPrefix(dsn, "http://") ||
		strings.HasPrefix(dsn, "https://")
}

func normalizeClickHouseDSN(dsn string) string {
	parsed, err := url.Parse(dsn)
	if err != nil || parsed.Scheme != "https" {
		return dsn
	}
	query := parsed.Query()
	if _, ok := query["secure"]; !ok {
		query.Set("secure", "true")
		parsed.RawQuery = query.Encode()
	}
	return parsed.String()
}

func chooseDB(envName string, isLog bool) (*gorm.DB, common.DatabaseType, error) {
	dsn := os.Getenv(envName)
	if dsn != "" {
		if isClickHouseDSN(dsn) {
			if !isLog {
				return nil, "", fmt.Errorf("%s does not support ClickHouse; use SQLite, MySQL, or PostgreSQL for the primary database and LOG_SQL_DSN for ClickHouse logs", envName)
			}
			common.SysLog("using ClickHouse as log database")
			db, err := gorm.Open(clickhouse.Open(normalizeClickHouseDSN(dsn)), newGormConfig(false))
			return db, common.DatabaseTypeClickHouse, err
		}
		if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
			// Use PostgreSQL
			common.SysLog("using PostgreSQL as database")
			// 同时关闭 pgx 隐式与 GORM 显式预处理语句:命名 prepared statement 与
			// 事务池代理(PgBouncer/Neon/Supabase)不兼容,会触发 FATAL 08P01/42P05。
			db, err := gorm.Open(postgresMigrationDialector{postgres.Dialector{Config: &postgres.Config{
				DSN:                  dsn,
				PreferSimpleProtocol: true,
			}}}, newGormConfig(false))
			return db, common.DatabaseTypePostgreSQL, err
		}
		if strings.HasPrefix(dsn, "local") {
			common.SysLog("SQL_DSN not set, using SQLite as database")
			db, err := gorm.Open(sqlite.Open(common.SQLitePath), newGormConfig(true))
			return db, common.DatabaseTypeSQLite, err
		}
		// Use MySQL
		common.SysLog("using MySQL as database")
		// check parseTime
		if !strings.Contains(dsn, "parseTime") {
			if strings.Contains(dsn, "?") {
				dsn += "&parseTime=true"
			} else {
				dsn += "?parseTime=true"
			}
		}
		db, err := gorm.Open(mysqlMigrationDialector{mysql.Dialector{Config: &mysql.Config{DSN: dsn}}}, newGormConfig(true))
		return db, common.DatabaseTypeMySQL, err
	}
	// Use SQLite
	common.SysLog("SQL_DSN not set, using SQLite as database")
	db, err := gorm.Open(sqlite.Open(common.SQLitePath), newGormConfig(true))
	return db, common.DatabaseTypeSQLite, err
}

func InitDB() (err error) {
	db, dbType, err := chooseDB("SQL_DSN", false)
	if err == nil {
		common.SetMainDatabaseType(dbType)
		if os.Getenv("LOG_SQL_DSN") == "" {
			common.SetLogDatabaseType(dbType)
		}
		initCol()
		if common.DebugEnabled {
			db = db.Debug()
		}
		DB = db
		// MySQL charset/collation startup check: ensure Chinese-capable charset
		if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
			if err := checkMySQLChineseSupport(DB); err != nil {
				panic(err)
			}
		}
		if err := ensureUserQuotaColumns(DB, common.MainDatabaseType()); err != nil {
			return err
		}
		sqlDB, err := DB.DB()
		if err != nil {
			return err
		}
		sqlDB.SetMaxIdleConns(common.GetEnvOrDefault("SQL_MAX_IDLE_CONNS", 100))
		sqlDB.SetMaxOpenConns(common.GetEnvOrDefault("SQL_MAX_OPEN_CONNS", 1000))
		sqlDB.SetConnMaxLifetime(time.Second * time.Duration(common.GetEnvOrDefault("SQL_MAX_LIFETIME", 60)))

		if !common.IsMasterNode {
			// Only the master node migrates. A node that cannot read the deadline
			// keeps rejecting legacy access tokens instead of refusing to start.
			if err := EnsureLegacyAccessTokenRetireAt(common.GetTimestamp()); err != nil {
				common.SysError("initialize legacy access token deadline: " + err.Error())
			}
			return nil
		}
		if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
			//_, _ = sqlDB.Exec("ALTER TABLE channels MODIFY model_mapping TEXT;") // TODO: delete this line when most users have upgraded
		}
		common.SysLog("database migration started")
		err = migrateDB()
		return err
	} else {
		common.FatalLog(err)
	}
	return err
}

func InitLogDB() (err error) {
	if os.Getenv("LOG_SQL_DSN") == "" {
		LOG_DB = DB
		common.SetLogDatabaseType(common.MainDatabaseType())
		initCol()
		if common.IsMasterNode {
			return MigrateAuditLogs()
		}
		return
	}
	db, dbType, err := chooseDB("LOG_SQL_DSN", true)
	if err == nil {
		common.SetLogDatabaseType(dbType)
		initCol()
		if common.DebugEnabled {
			db = db.Debug()
		}
		LOG_DB = db
		// If log DB is MySQL, also ensure Chinese-capable charset
		if common.UsingLogDatabase(common.DatabaseTypeMySQL) {
			if err := checkMySQLChineseSupport(LOG_DB); err != nil {
				panic(err)
			}
		}
		sqlDB, err := LOG_DB.DB()
		if err != nil {
			return err
		}
		sqlDB.SetMaxIdleConns(common.GetEnvOrDefault("SQL_MAX_IDLE_CONNS", 100))
		sqlDB.SetMaxOpenConns(common.GetEnvOrDefault("SQL_MAX_OPEN_CONNS", 1000))
		sqlDB.SetConnMaxLifetime(time.Second * time.Duration(common.GetEnvOrDefault("SQL_MAX_LIFETIME", 60)))

		if !common.IsMasterNode {
			// 非主节点不迁移，但仍要读到旧版访问令牌的退役期限：读失败只记日志，
			// 不让节点起不来（此时旧令牌继续被拒，不会放宽）。
			if err := EnsureLegacyAccessTokenRetireAt(common.GetTimestamp()); err != nil {
				common.SysError("initialize legacy access token deadline: " + err.Error())
			}
			return nil
		}
		common.SysLog("database migration started")
		err = migrateLOGDB()
		return err
	} else {
		common.FatalLog(err)
	}
	return err
}

var userQuotaColumns = []string{"quota", "used_quota", "aff_quota", "aff_history"}

// ensureUserQuotaColumns rejects a legacy 32-bit wallet schema before any
// migrations run. The 64-bit-only build intentionally does not auto-upgrade
// an existing wallet; operators must migrate it explicitly before starting.
func ensureUserQuotaColumns(db *gorm.DB, dbType common.DatabaseType) error {
	if common.GetEnvOrDefaultBool("SKIP_64BIT_QUOTA_SCHEMA_CHECK", false) {
		common.SysLog("SKIP_64BIT_QUOTA_SCHEMA_CHECK=true; skipping user quota schema check")
		return nil
	}
	if db == nil || dbType == common.DatabaseTypeSQLite {
		return nil
	}
	if !db.Migrator().HasTable(&User{}) {
		return nil
	}
	columnTypes, err := db.Migrator().ColumnTypes(&User{})
	if err != nil {
		return fmt.Errorf("failed to inspect users schema: %w", err)
	}
	for _, expected := range userQuotaColumns {
		for _, actual := range columnTypes {
			if !strings.EqualFold(actual.Name(), expected) {
				continue
			}
			dataType := actual.DatabaseTypeName()
			if !is64BitIntegerType(dbType, dataType) {
				return fmt.Errorf("users.%s uses %s; 32-bit is not supported", expected, dataType)
			}
		}
	}
	return nil
}

func is64BitIntegerType(dbType common.DatabaseType, dataType string) bool {
	normalized := strings.ToLower(strings.TrimSpace(dataType))
	switch dbType {
	case common.DatabaseTypeMySQL:
		return normalized == "bigint" || normalized == "unsigned bigint" || normalized == "bigint unsigned"
	case common.DatabaseTypePostgreSQL:
		return normalized == "bigint" || normalized == "int8"
	default:
		return false
	}
}

func migrateDB() error {
	// 上游新增：旧库遗留的 PostgreSQL 唯一约束 / options 主键修复。三者都幂等，
	// 且必须在 AutoMigrate 之前执行（AutoMigrate 会按当前 model 检查列与索引现状），
	// 故放在最前面，跳过路径与完整路径都会跑。
	if err := migrateTokenKeyUniqueness(DB); err != nil {
		return err
	}
	if err := migratePrefillGroupUniqueness(DB); err != nil {
		return err
	}
	if err := migrateOptionPrimaryKey(DB); err != nil {
		common.SysError("failed to migrate options primary key: " + err.Error())
	}
	// 迁移身份 = 名称（YYMMDD-slug），启动按两步校验决定跑哪些：
	// ① 先按时间：只执行日期 >= 当前已执行最大日期的迁移；
	// ② 再按名称：已执行（name 已在 schema_migrations）的跳过、未执行的执行。
	// 无待执行即"已最新"，跳过 AutoMigrate，避免 SQLite 每次启动整表重建。
	if err := validateMigrations(migrations); err != nil {
		panic("invalid schema migration list: " + err.Error())
	}
	if err := ensureSchemaMigrationsTable(DB); err != nil {
		return err
	}
	// SQLite 的 subscription_plans 走手工 DDL（AutoMigrate 不管理它），且列补齐是
	// 幂等的：每次启动都必须执行，不能放在会被 skip 跳过的 autoMigrateAll 里——
	// 否则已到最新版本的库永远不会补上新增列（如 priority）。
	if err := ensureSubscriptionPlanTableSQLite(); err != nil {
		return err
	}
	// subscription_plans.allow_renew 列（套餐级「允许续费」开关，）：已有表上的新列，
	// 已最新版本库走"跳过 AutoMigrate"路径，必须在这里幂等补齐。
	if err := ensureSubscriptionPlanAllowRenewColumn(DB); err != nil {
		return err
	}
	// 用户配额全局锁行:幂等,每次启动执行,保证新装与已迁移库都有该行
	if err := ensureUserCountLockSeeded(DB); err != nil {
		return err
	}
	// channels.account_mode 列:幂等加列,已最新版本库也补上。
	if err := ensureChannelAccountModeColumn(DB); err != nil {
		return err
	}
	// channel_model_settings 表 + models.context_window 列:幂等,每次启动执行,
	// 新装(升版本路径走 AutoMigrate)与已最新版本库(跳过路径)都补齐。
	if err := ensureChannelModelSettingsTable(DB); err != nil {
		return err
	}
	if err := ensureModelsContextWindowColumn(DB); err != nil {
		return err
	}
	// user_notifications 表(站内消息,):新表,存量库走"跳过 AutoMigrate"路径,
	// 必须在这里幂等建表,否则消息接口报 no such table。
	if err := ensureUserNotificationTable(DB); err != nil {
		return err
	}
	if err := ensureNotifyDeliveryTable(DB); err != nil {
		return err
	}
	if err := ensureUserLoginDeviceTable(DB); err != nil {
		return err
	}
	if err := ensureAnnouncementDispatchTable(DB); err != nil {
		return err
	}
	if err := ensureUserAccessTokenTable(DB); err != nil {
		return err
	}
	// user_access_tokens.client_id（OAuth 托管令牌）：存量表补列。
	if err := ensureUserAccessTokenClientColumn(DB); err != nil {
		return err
	}
	// users 的通知邮箱三列（LinuxDO 隐私邮箱）：存量库走"跳过 AutoMigrate"路径，
	// 必须在这里幂等补齐，否则读写该列会报 no such column。
	if err := ensureUserNotifyEmailColumns(DB); err != nil {
		return err
	}
	// redemptions.is_trap 列(钓鱼邀请码标记):已有表上的新列,已最新版本库走"跳过
	// AutoMigrate"路径,必须在这里幂等补齐,否则读写该列会报 no such column。
	if err := ensureRedemptionTrapColumn(DB); err != nil {
		return err
	}
	// invite_trap_graces 表(钓鱼邀请码命中后的宽限记录,):新表,存量库走"跳过
	// AutoMigrate"路径,必须在这里幂等建表,否则读取宽限状态会报 no such table。
	if err := ensureInviteTrapGraceTable(DB); err != nil {
		return err
	}
	// proxies 表(代理实体化,):新表,同上,存量库必须在这里幂等建表。
	if err := ensureProxyTable(DB); err != nil {
		return err
	}
	// 上游同步新增的 schema(task_plugins / login_encryption_keys 表、
	// users.access_token_created_at 列):已到最新迁移戳的库走"跳过 AutoMigrate"
	// 路径,必须在这里幂等补齐,否则升级库启动即报 no such table。
	if err := ensureUpstreamSyncSchema(DB); err != nil {
		return err
	}
	// image_assets.filename / kind 列（附件库：可读文件名 + 媒体/文件分区）：
	// 已有表上的新列，已最新版本库走"跳过 AutoMigrate"路径，必须在这里幂等补齐。
	if err := ensureImageAssetColumns(DB); err != nil {
		return err
	}
	// 头像从公开目录搬到私有目录（头像只有本人能取）。
	if err := ensurePrivateAvatars(DB); err != nil {
		return err
	}
	// tokens.allow_user_quota_query 列（令牌可读所属账号的配额）：已有表上的新列，
	// 已最新版本库走"跳过 AutoMigrate"路径，必须在这里幂等补齐，否则创建/更新令牌会报
	// Unknown column 'allow_user_quota_query' in 'field list'。
	if err := ensureTokenAllowUserQuotaQueryColumn(DB); err != nil {
		return err
	}
	// accounts 表 + channels.account_id 列 + 存量 backfill:幂等,每次启动执行。
	if err := ensureAccountsTable(DB); err != nil {
		return err
	}
	if err := ensureChannelAccountIdColumn(DB); err != nil {
		return err
	}
	if err := ensureChannelAccountBackfill(DB); err != nil {
		return err
	}
	// 专属 API 子域：列与索引 + 存量账号补 label（新账号在创建路径上生成）。
	if err := ensureUserApiLabelColumn(DB); err != nil {
		return err
	}
	if err := ensureUserApiLabels(DB); err != nil {
		return err
	}
	// accounts.disable_rule_threshold 列(手动停用规则的连续命中阈值,):已有表上的
	// 新列,已最新版本库走"跳过 AutoMigrate"路径,必须在这里幂等补齐。
	if err := ensureAccountDisableRuleThresholdColumn(DB); err != nil {
		return err
	}
	// users.credit_score_exempt 列（信誉分白名单，）：已有表上的新列，已最新版本库
	// 走"跳过 AutoMigrate"路径，必须在这里幂等补齐。
	if err := ensureUserCreditScoreExemptColumn(DB); err != nil {
		return err
	}
	// redemptions.assigned_user_id / listed / remark 列（兑换码领取页，）：
	// 已有表上的新列，已最新版本库走"跳过 AutoMigrate"路径，必须在这里幂等补齐。
	if err := ensureRedemptionClaimColumns(DB); err != nil {
		return err
	}
	// quota_claim_records.base_quota / rate / for_date 列与 quota_makeup_cards 表
	// （连续签到倍率与补签，）：新列/新表，存量库走"跳过 AutoMigrate"路径，
	// 必须在这里幂等补齐。
	if err := ensureQuotaPoolActivityColumns(DB); err != nil {
		return err
	}
	// user_channel_blocks 表（用户 × 渠道 永久禁用，）：新表，存量库走"跳过
	// AutoMigrate"路径，必须在这里幂等建表并装载内存索引。
	if err := EnsureUserChannelBlockTable(DB); err != nil {
		return err
	}
	if err := RefreshUserChannelBlockCache(); err != nil {
		return err
	}
	// channel_test_records.ttft_ms / output_tokens 列（健康页性能指标）：已有表上的
	// 新列，已最新版本库走"跳过 AutoMigrate"路径，必须在这里幂等补齐。
	if err := ensureChannelTestRecordPerfColumns(DB); err != nil {
		return err
	}
	// oidc_* 表（对外提供 OAuth2/OIDC 身份验证，）：新表，存量库走"跳过
	// AutoMigrate"路径，必须在这里幂等建表，否则 OIDC 端点报 no such table。
	if err := ensureOIDCProviderTables(DB); err != nil {
		return err
	}
	// oidc_clients.secret_cipher / homepage_url / icon_url 列 + oidc_usage_stats 表：同样幂等补。
	if err := ensureOIDCClientSecretCipherColumn(DB); err != nil {
		return err
	}
	if err := ensureOIDCApplicationProfileColumns(DB); err != nil {
		return err
	}
	if err := ensureOIDCClientGroupClaimColumn(DB); err != nil {
		return err
	}
	if err := EnsureOIDCUsageStatTable(DB); err != nil {
		return err
	}
	// oidc_access_logs 表（协议端点调用明细，带 IP/UA）：同样幂等补。
	if err := EnsureOIDCAccessLogTable(DB); err != nil {
		return err
	}
	// probe_flags 表（测活检测命中的待处置记录）：新表，同样幂等补。
	if err := EnsureProbeFlagTable(DB); err != nil {
		return err
	}
	// probe_flags.kind / evidence 列（节律判据）：存量库跳过 AutoMigrate 时也得有。
	if err := ensureProbeFlagCadenceColumns(DB); err != nil {
		return err
	}
	// channel_accounts 表（渠道↔账户 N:N 绑定）+ 存量绑定回填:幂等，每次启动执行。
	// 顺序固定——先建表、再回填，最后才允许读路径依赖绑定表。
	if err := ensureAccountDisableRuleColumns(DB); err != nil {
		return err
	}
	if err := ensureChannelRetryColumns(DB); err != nil {
		return err
	}
	if err := ensureChannelAccountsTable(DB); err != nil {
		return err
	}
	if err := ensureChannelAccountBindings(DB); err != nil {
		return err
	}
	// 模型组 / 用户组解耦 + 四层限速（步骤①：纯加法）。先建表、再由 abilities 回填；
	// 此时**不接管取渠道**——旧路径照旧，用 ShadowCompareAssignments 验证两边等价。
	if err := ensureModelGroupTables(DB); err != nil {
		return err
	}
	if err := BackfillModelGroupsFromLegacy(DB); err != nil {
		return err
	}
	// 越权/残留绑定：渠道删了还留着的 abilities/分配、渠道没声明该组却挂在该组上的分配。
	if err := ReconcileAuthorizedBindings(DB); err != nil {
		common.SysLog(fmt.Sprintf("[model-group] 越权绑定清理失败: %v", err))
	}
	// 挂载清单跟分配表对齐：历史遗留的"渠道没了、模型还挂着"在这里一次清掉（幂等）。
	if err := ReconcileModelGroupMounts(DB); err != nil {
		common.SysLog(fmt.Sprintf("[model-group] 挂载对账失败: %v", err))
	}
	// 旧分组清单（UserUsableGroups + 额外可见的 ± 补丁）一次性复制成「模型组 + 用户组可用分配」：
	// 只增不减、跑一次封口，多余的行由管理员在界面上自行删除。
	if err := BackfillUserGroupModelGroupsFromLegacy(DB); err != nil {
		return err
	}
	applied, err := readAppliedMigrationNames(DB)
	if err != nil {
		return err
	}
	head := migrations[len(migrations)-1]
	pending := pendingMigrationList(migrations, applied)
	if len(pending) == 0 && !common.DebugEnabled {
		// 已最新：表已存在，仍需补幂等 DDL（LONGTEXT 升级），否则经中间版本
		// 发布的库升级后永远补不上，&gt;64KB 消息会在 MySQL 写入失败。
		if err := ensurePlaygroundConversationMessagesLongText(DB); err != nil {
			return err
		}
		if err := ensurePlaygroundConversationMessagesBytes(DB); err != nil {
			return err
		}
		if err := ensureConversationRecordLongText(DB); err != nil {
			return err
		}
		if err := ensureConversationRecordSizeBytes(DB); err != nil {
			return err
		}
		if err := ensureUserCreditScoreIndex(DB); err != nil {
			return err
		}
		if err := ensureAuditLogTimeEventIndex(DB); err != nil {
			return err
		}
		if err := ensureQuotaDataCacheColumns(DB); err != nil {
			return err
		}
		if err := ensureCreditMarkerAnalyzedLogTable(DB); err != nil {
			return err
		}
		if err := ensureRedemptionUsesTable(DB); err != nil {
			return err
		}
		if err := ensureUserActivatedColumn(DB); err != nil {
			return err
		}
		if err := ensureCreditMarkerAnalysisLogRetried(DB); err != nil {
			return err
		}
		if err := ensureCreditMarkerSuggestionLogIds(DB); err != nil {
			return err
		}
		if err := ensureCreditMarkerAnalysisLogPromptUsed(DB); err != nil {
			return err
		}
		if err := ensureCreditScoreLogReverted(DB); err != nil {
			return err
		}
		if err := ensureSubscriptionPlanResetWindows(DB); err != nil {
			return err
		}
		if err := ensureSubscriptionPlanAllowRenewColumn(DB); err != nil {
			return err
		}
		if err := ensureUserSubscriptionWindowState(DB); err != nil {
			return err
		}
		if err := ensureUserSubscriptionPeriodUsedColumn(DB); err != nil {
			return err
		}
		if err := ensureUserSubscriptionRenewTermsColumn(DB); err != nil {
			return err
		}
		if err := ensureGroupPinTables(DB); err != nil {
			return err
		}
		if err := ensureSubscriptionOrderPinColumns(DB); err != nil {
			return err
		}
		if err := ensureDropLegacySubscriptionPlanColumns(DB); err != nil {
			return err
		}
		if err := ensureDropLegacyUserSubscriptionColumns(DB); err != nil {
			return err
		}
		if err := ensureDropLegacySubscriptionLedgerColumns(DB); err != nil {
			return err
		}
		if err := ensureDropLegacyBackupTables(DB); err != nil {
			return err
		}
		if err := ensureLegacyAccessTokenDeadline(); err != nil {
			return err
		}
		common.SysLog(fmt.Sprintf("schema up to date at migration %q (%d), skipping AutoMigrate", head.Name, migrationDate(head.Name)))
		return nil
	}
	if err := autoMigrateAll(); err != nil {
		return err
	}
	if err := ensureLegacyAccessTokenDeadline(); err != nil {
		return err
	}
	// MySQL 的 TEXT 列上限 64KB，装不下对话消息（消息体上限 2MB）；SQLite/PostgreSQL
	// 的 text 无此限制。把 messages 列升级为 LONGTEXT（幂等，AutoMigrate 不会改已存在
	// 列类型）。表由上方 autoMigrateAll 刚建或已存在。
	if err := ensurePlaygroundConversationMessagesLongText(DB); err != nil {
		return err
	}
	if err := ensurePlaygroundConversationMessagesBytes(DB); err != nil {
		return err
	}
	if err := ensureConversationRecordLongText(DB); err != nil {
		return err
	}
	if err := ensureConversationRecordSizeBytes(DB); err != nil {
		return err
	}
	if err := ensureUserCreditScoreIndex(DB); err != nil {
		return err
	}
	if err := ensureAuditLogTimeEventIndex(DB); err != nil {
		return err
	}
	if err := ensureQuotaDataCacheColumns(DB); err != nil {
		return err
	}
	if err := ensureCreditMarkerAnalysisLogRetried(DB); err != nil {
		return err
	}
	if err := ensureCreditMarkerSuggestionLogIds(DB); err != nil {
		return err
	}
	if err := ensureCreditMarkerAnalysisLogPromptUsed(DB); err != nil {
		return err
	}
	if err := ensureCreditScoreLogReverted(DB); err != nil {
		return err
	}
	if err := ensureUserActivatedColumn(DB); err != nil {
		return err
	}
	if err := ensureSubscriptionPlanResetWindows(DB); err != nil {
		return err
	}
	if err := ensureSubscriptionPlanAllowRenewColumn(DB); err != nil {
		return err
	}
	if err := ensureUserSubscriptionWindowState(DB); err != nil {
		return err
	}
	if err := ensureUserSubscriptionPeriodUsedColumn(DB); err != nil {
		return err
	}
	if err := ensureUserSubscriptionRenewTermsColumn(DB); err != nil {
		return err
	}
	if err := ensureGroupPinTables(DB); err != nil {
		return err
	}
	if err := ensureSubscriptionOrderPinColumns(DB); err != nil {
		return err
	}
	if err := ensureDropLegacySubscriptionPlanColumns(DB); err != nil {
		return err
	}
	if err := ensureDropLegacyUserSubscriptionColumns(DB); err != nil {
		return err
	}
	if err := ensureDropLegacySubscriptionLedgerColumns(DB); err != nil {
		return err
	}
	if err := ensureDropLegacyBackupTables(DB); err != nil {
		return err
	}
	if err := runMigrations(DB, pending); err != nil {
		return err
	}
	common.SysLog(fmt.Sprintf("database migrated; head migration %q (%d) applied", head.Name, migrationDate(head.Name)))
	return nil
}

// ensureLegacyAccessTokenDeadline 初始化并读取旧版面板访问令牌的退役期限
// （options.LegacyAccessTokenRetireAt）：首次写入 now+30 天，之后只读，幂等。
// 必须在 options 表存在之后调用 —— 全新库由 autoMigrateAll 建表，已是最新 schema 的
// 库走跳过路径时表早已存在，故两条路径各调一次。读全局 DB（时钟由参数传入）。
func ensureLegacyAccessTokenDeadline() error {
	if err := EnsureLegacyAccessTokenRetireAt(common.GetTimestamp()); err != nil {
		return fmt.Errorf("initialize legacy access token deadline: %w", err)
	}
	return nil
}

// autoMigrateAll 把全部业务模型 AutoMigrate 到当前 model 定义，并处理
// SubscriptionPlan 的 SQLite 手工 DDL 分支。
func autoMigrateAll() error {
	err := DB.AutoMigrate(
		&Channel{},
		&Account{},
		&Proxy{},
		&Token{},
		&User{},
		&ChannelModelSetting{},
		&UserSession{},
		&AuthFlow{},
		&ExternalIdentityClaim{},
		&PasskeyCredential{},
		&Option{},
		&LoginEncryptionKey{},
		&Redemption{},
		&RedemptionUse{},
		&Ability{},
		&Log{},
		&Midjourney{},
		&TopUp{},
		&QuotaData{},
		&Task{},
		&TaskPlugin{},
		&Model{},
		&Vendor{},
		&PrefillGroup{},
		&ImageAsset{},
		&PlaygroundImage{},
		&PlaygroundConversation{},
		&PlaygroundSpaceOrder{},
		&Setup{},
		&TwoFA{},
		&TwoFABackupCode{},
		&QuotaClaimRecord{},
		&QuotaMakeupCard{},
		&UserChannelBlock{},
		&QuotaClaimLock{},
		&UserCountLock{},
		&SubscriptionOrder{},
		&UserSubscription{},
		&SubscriptionPreConsumeRecord{},
		&GroupPinProduct{},
		&GroupPin{},
		&CustomOAuthProvider{},
		&UserOAuthBinding{},
		&SystemInstance{},
		&SystemTask{},
		&SystemTaskLock{},
		&ChannelTestRecord{},
		&CasbinRule{},
		&AuthzRole{},
		&CreditScoreLog{},
		&OIDCClient{},
		&OIDCAuthCode{},
		&OIDCRefreshToken{},
		&OIDCConsent{},
		&OIDCSigningKey{},
		&OIDCUsageStat{},
		&OIDCAccessLog{},
		&ConversationRecord{},
		&CreditMarkerSuggestion{},
		&CreditMarkerAnalysisLog{},
		&CreditMarkerAnalyzedLog{},
		&UserNotification{},
		&UserAccessToken{},
	)
	if err != nil {
		return err
	}
	// 注意：subscription_plans 的 SQLite 手工 DDL 在 migrateDB 每次启动时执行
	// （见 migrateDB），此处不再重复。非 SQLite 走 AutoMigrate 管理该表。
	if !common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		if err := DB.AutoMigrate(&SubscriptionPlan{}); err != nil {
			return err
		}
	}
	return nil
}

// ensurePlaygroundConversationMessagesLongText 把 playground_conversations.messages
// 列升级为 LONGTEXT（幂等，MySQL 专属；SQLite/PostgreSQL 的 text 无 64KB 上限，跳过）。
// MySQL TEXT 上限 64KB，装不下消息体上限 2MB。AutoMigrate 不会改已存在列类型，必须
// 显式 ALTER。表由 autoMigrateAll 或历史迁移保证存在，故只能在表建好后调用。
func ensurePlaygroundConversationMessagesLongText(db *gorm.DB) error {
	if !common.UsingMainDatabase(common.DatabaseTypeMySQL) {
		return nil
	}
	return db.Exec("ALTER TABLE playground_conversations MODIFY COLUMN messages LONGTEXT").Error
}

// ensurePlaygroundConversationMessagesBytes 幂等补 playground_conversations.messages_bytes
// 列（对话占用云空间容量核算用）并回填存量行。AutoMigrate 只在 schema 版本变化时执行，
// 存量库（已最新版本）走"跳过迁移"路径，需在这里显式补列；回填按批次处理，幂等可重跑。
// 注意：WHERE 必须排除 messages 为空的行——空消息的字节数本来就该是 0，若包含它们，
// 更新后仍匹配条件会被反复选中，回填循环永不终止（服务卡死在启动）。
func ensurePlaygroundConversationMessagesBytes(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&PlaygroundConversation{}, "messages_bytes") {
		if err := db.Migrator().AddColumn(&PlaygroundConversation{}, "messages_bytes"); err != nil {
			return err
		}
	}
	for {
		var rows []PlaygroundConversation
		if err := db.Where("(messages_bytes IS NULL OR messages_bytes = 0) AND messages != ''").
			Limit(1000).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, r := range rows {
			if err := db.Model(&PlaygroundConversation{}).Where("id = ?", r.Id).
				Update("messages_bytes", len(r.Messages)).Error; err != nil {
				return err
			}
		}
	}
}

// conversationColumnIsLongText 检查 conversation_records 某列是否已是 LONGTEXT。
// MySQL 的 ALTER TABLE ... MODIFY 即使类型不变也会整表 COPY 重建，表按设计会涨到
// GB 级，每次启动盲目执行代价很高，故先探测列类型、已是 LONGTEXT 则跳过。
func conversationColumnIsLongText(db *gorm.DB, column string) bool {
	types, err := db.Migrator().ColumnTypes(&ConversationRecord{})
	if err != nil {
		return false
	}
	for _, t := range types {
		if t.Name() == column {
			return strings.EqualFold(t.DatabaseTypeName(), "longtext")
		}
	}
	return false
}

// ensureConversationRecordLongText 把 conversation_records.request/response 列升级为
// LONGTEXT（幂等，MySQL 专属；SQLite/PostgreSQL 的 text 无 64KB 上限，跳过）。
// MySQL TEXT 上限 64KB，装不下响应体（SSE 流截断上限 64KB+）。照
// ensurePlaygroundConversationMessagesLongText 的模式。
func ensureConversationRecordLongText(db *gorm.DB) error {
	if !common.UsingMainDatabase(common.DatabaseTypeMySQL) {
		return nil
	}
	if conversationColumnIsLongText(db, "request") && conversationColumnIsLongText(db, "response") {
		return nil
	}
	if err := db.Exec("ALTER TABLE conversation_records MODIFY COLUMN request LONGTEXT").Error; err != nil {
		return err
	}
	return db.Exec("ALTER TABLE conversation_records MODIFY COLUMN response LONGTEXT").Error
}

// ensureUserCreditScoreIndex 幂等补 users.credit_score 索引。低分用户列表、风控
// 概览计数、被动恢复的关联查询都按 credit_score 过滤；AutoMigrate 只在新装/升版本时
// 建索引，存量已最新库走 skip 路径不会重跑，需显式补。
func ensureUserCreditScoreIndex(db *gorm.DB) error {
	if db.Migrator().HasIndex(&User{}, "idx_credit_score") {
		return nil
	}
	return db.Migrator().CreateIndex(&User{}, "idx_credit_score")
}

// ensureQuotaDataCacheColumns 幂等补 quota_data 的缓存用量列：上游在 schema 版本不变的
// 情况下给 QuotaData 加了 cache_read_tokens / cache_creation_tokens，已到最新迁移戳的库
// 走“跳过 AutoMigrate”路径不会重跑 AutoMigrate，需在这里显式补列；否则仪表盘的读写都会
// 报 unknown column（读接口返回空、写入直接失败）。
func ensureQuotaDataCacheColumns(db *gorm.DB) error {
	if !db.Migrator().HasTable(&QuotaData{}) {
		return nil
	}
	for _, field := range []string{"CacheReadTokens", "CacheCreationTokens"} {
		if db.Migrator().HasColumn(&QuotaData{}, field) {
			continue
		}
		if err := db.Migrator().AddColumn(&QuotaData{}, field); err != nil {
			return err
		}
	}
	return nil
}

// ensureAuditLogTimeEventIndex 幂等补 audit_logs 的 (created_at, event_id) 复合索引：
// 审计日志按时间倒序分页依赖它。AutoMigrate 只在 schema 版本变化时建索引，
// 存量已是最新版本的库走“跳过迁移”路径不会重跑，需显式补。
func ensureAuditLogTimeEventIndex(db *gorm.DB) error {
	if !db.Migrator().HasTable(&AuditLog{}) {
		return nil
	}
	if db.Migrator().HasIndex(&AuditLog{}, "idx_audit_time_event") {
		return nil
	}
	return db.Migrator().CreateIndex(&AuditLog{}, "idx_audit_time_event")
}

// ensureCreditMarkerAnalyzedLogTable 幂等建 credit_marker_analyzed_logs 表。该表在
// autoMigrateAll 的 AutoMigrate 列表里，但 AutoMigrate 只在 schema 版本变化时执行；存量库
// （已是最新版本）走"跳过迁移"路径不会重跑 AutoMigrate，需在这里显式建表。
func ensureCreditMarkerAnalyzedLogTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&CreditMarkerAnalyzedLog{}) {
		return nil
	}
	return db.Migrator().CreateTable(&CreditMarkerAnalyzedLog{})
}

// ensureRedemptionUsesTable 幂等建 redemption_uses 关联表（每用户每码一次的去重
// 记录）。AutoMigrate 只在 schema 版本变化时执行；已最新版本库走"跳过迁移"路径
// 不会重跑，需在这里显式建表，否则 used_count 去重逻辑引用该表会报表不存在。
func ensureRedemptionUsesTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&RedemptionUse{}) {
		return nil
	}
	return db.Migrator().CreateTable(&RedemptionUse{})
}

// ensureUserActivatedColumn 幂等补 users.activated 列（激活制：1=正式 / 0=待激活）
// 并把存量行归一为已激活。AutoMigrate 只在 schema 版本变化时执行；已最新版本库走
// "跳过迁移"路径不会重跑，需在这里显式补列，否则激活检查引用该列会报表不存在。
func ensureUserActivatedColumn(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&User{}, "activated") {
		if err := db.Migrator().AddColumn(&User{}, "activated"); err != nil {
			return err
		}
	}
	return db.Model(&User{}).Where("activated IS NULL").Update("activated", 1).Error
}

// ensureCreditMarkerAnalysisLogRetried 幂等补 credit_marker_analysis_logs.retried 列
// （分析遇 429/5xx 自动重试次数审计）。AutoMigrate 只在 schema 版本变化时执行；已最新版本
// 库走"跳过迁移"路径不会重跑，需在这里显式补列。
func ensureCreditMarkerAnalysisLogRetried(db *gorm.DB) error {
	if db.Migrator().HasColumn(&CreditMarkerAnalysisLog{}, "retried") {
		return nil
	}
	return db.Migrator().AddColumn(&CreditMarkerAnalysisLog{}, "retried")
}

// ensureCreditMarkerSuggestionLogIds 幂等补 credit_marker_suggestions.log_ids 列（AI 建议
// 关联的来源错误日志 id）。理由同 ensureCreditMarkerAnalysisLogRetried。
func ensureCreditMarkerSuggestionLogIds(db *gorm.DB) error {
	if db.Migrator().HasColumn(&CreditMarkerSuggestion{}, "log_ids") {
		return nil
	}
	return db.Migrator().AddColumn(&CreditMarkerSuggestion{}, "log_ids")
}

// ensureCreditMarkerAnalysisLogPromptUsed 幂等补 credit_marker_analysis_logs.prompt_used 列
// （本次分析用的默认/自定义提示词标识）。理由同 ensureCreditMarkerAnalysisLogRetried。
func ensureCreditMarkerAnalysisLogPromptUsed(db *gorm.DB) error {
	if db.Migrator().HasColumn(&CreditMarkerAnalysisLog{}, "prompt_used") {
		return nil
	}
	return db.Migrator().AddColumn(&CreditMarkerAnalysisLog{}, "prompt_used")
}

// ensureCreditScoreLogReverted 幂等补 credit_score_logs.reverted_at 列（管理端打回误判扣分
// 的标记）。理由同 ensureCreditMarkerAnalysisLogRetried：存量库（已是最新版本）走"跳过迁移"
// 路径不会重跑 AutoMigrate，需显式补列，否则打回/扣分查询引用 reverted_at 会报列不存在。
// 补列后把存量 NULL 归零（AddColumn 无默认值），保证 reverted_at = 0 语义。
func ensureCreditScoreLogReverted(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&CreditScoreLog{}, "reverted_at") {
		if err := db.Migrator().AddColumn(&CreditScoreLog{}, "reverted_at"); err != nil {
			return err
		}
	}
	return db.Model(&CreditScoreLog{}).Where("reverted_at IS NULL").Update("reverted_at", 0).Error
}

// ensureConversationRecordSizeBytes 幂等补 conversation_records.size_bytes 列（总存量核算用）。
// 该列在 AutoMigrate 模型里新增，但 AutoMigrate 只在 schema 版本变化时执行；存量库（已是最新
// 版本）走"跳过迁移"路径不会重跑 AutoMigrate，需在这里显式补列。
func ensureConversationRecordSizeBytes(db *gorm.DB) error {
	if db.Migrator().HasColumn(&ConversationRecord{}, "size_bytes") {
		return nil
	}
	return db.Migrator().AddColumn(&ConversationRecord{}, "size_bytes")
}

// ensureSubscriptionPlanRecommendedBackfill 升级兼容：is_recommended 已从 model
// 移除 gorm default 标签（避免 MySQL/PG 每次启动对 boolean 默认值反复 ALTER）。
// MySQL/PG 升级时该新列由 AutoMigrate 加列且无 DB 默认值，存量行会是 NULL；
// 统一回填 0 保证语义一致。SQLite 手工 DDL 带 DEFAULT 0，无 NULL 行，此函数
// 幂等无副作用。
func ensureSubscriptionPlanRecommendedBackfill(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&SubscriptionPlan{}, "is_recommended") {
		return nil
	}
	return db.Model(&SubscriptionPlan{}).
		Where("is_recommended IS NULL").
		Update("is_recommended", 0).Error
}

// ensureSubscriptionPlanResetWindows 幂等补 subscription_plans.reset_windows 列（动态重置
// 窗口列表，JSON 文本）。SQLite 走手工 DDL（migrateDB 每次启动执行）；MySQL/PG 在升版本
// 路径由 AutoMigrate 加列；存量库（已最新版本）走"跳过迁移"路径，需在这里显式补列。
// 无默认值的列在存量行上是 NULL，统一归一空串（空 reset_windows = 无限额度）。
func ensureSubscriptionPlanResetWindows(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&SubscriptionPlan{}, "reset_windows") {
		if err := db.Migrator().AddColumn(&SubscriptionPlan{}, "reset_windows"); err != nil {
			return err
		}
	}
	return db.Model(&SubscriptionPlan{}).
		Where("reset_windows IS NULL").
		Update("reset_windows", "").Error
}

// ensureSubscriptionPlanAllowRenewColumn 幂等补 subscription_plans.allow_renew 列（套餐级
// 「允许续费」开关）。无默认值的列在存量行上是 NULL，语义与允许相同（nil = 允许），
// 因此不需要回填。
func ensureSubscriptionPlanAllowRenewColumn(db *gorm.DB) error {
	if !db.Migrator().HasTable(&SubscriptionPlan{}) {
		return nil
	}
	if db.Migrator().HasColumn(&SubscriptionPlan{}, "allow_renew") {
		return nil
	}
	return db.Migrator().AddColumn(&SubscriptionPlan{}, "AllowRenew")
}

// ensureUserSubscriptionWindowState 幂等补 user_subscriptions.window_state 列（动态窗口
// 消费状态，JSON 文本）。列由 AutoMigrate（升版本路径）或此处（已最新版本库的跳过路径）
// 添加；存量订阅无窗口状态，统一归一空串（状态缺失由 advance 按满额补齐）。
func ensureUserSubscriptionWindowState(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&UserSubscription{}, "window_state") {
		if err := db.Migrator().AddColumn(&UserSubscription{}, "window_state"); err != nil {
			return err
		}
	}
	return db.Model(&UserSubscription{}).
		Where("window_state IS NULL").
		Update("window_state", "").Error
}

// ensureUserSubscriptionPeriodUsedColumn 幂等补 user_subscriptions.period_used 列（单期账本，
// 当前预付期累计消耗）。列带 NOT NULL DEFAULT 0（model tag），存量行 ALTER 时已回填 0。
// AutoMigrate 只在日期戳变化时执行；已最新库走 skip 路径不重跑，需显式补列，否则查询
// period_used 报表列不存在。
func ensureUserSubscriptionPeriodUsedColumn(db *gorm.DB) error {
	if db.Migrator().HasColumn(&UserSubscription{}, "period_used") {
		return nil
	}
	return db.Migrator().AddColumn(&UserSubscription{}, "period_used")
}

// ensureUserSubscriptionRenewTermsColumn 幂等补 user_subscriptions.renew_terms 列（续费条款
// 快照，JSON 文本）。理由同 ensureUserSubscriptionPeriodUsedColumn：skip 路径的已最新库需
// 显式补列。补列后把存量 NULL 归一空串（无快照 = 续费/估值回退套餐当前条款）。
func ensureUserSubscriptionRenewTermsColumn(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&UserSubscription{}, "renew_terms") {
		if err := db.Migrator().AddColumn(&UserSubscription{}, "renew_terms"); err != nil {
			return err
		}
	}
	return db.Model(&UserSubscription{}).
		Where("renew_terms IS NULL").
		Update("renew_terms", "").Error
}

// ensureQuotaClaimLockSeeded 确保额度池全局锁行存在（id=1），供 MySQL/PG 并发领取串行化
func ensureQuotaClaimLockSeeded(db *gorm.DB) error {
	var count int64
	if err := db.Model(&QuotaClaimLock{}).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return db.Create(&QuotaClaimLock{Id: 1}).Error
	}
	return nil
}

// ensureQuotaClaimRecordsClean 处理从旧版升级的 quota_claim_records 表。
// 旧版含 pool_id (NOT NULL) / period_key 列；收敛后 struct 已删除这两列，但
// AutoMigrate 只加列不删列，残留的 pool_id 会让新的 insert 触发
// NOT NULL constraint failed（SQLite 扩展错误码 1299）。检测到旧列时删除，
// 保证存量库升级后领取/打卡不报错。
func ensureQuotaClaimRecordsClean(db *gorm.DB) error {
	hasLegacy, err := quotaClaimRecordsHasLegacyPoolId(db)
	if err != nil {
		return err
	}
	if !hasLegacy {
		return nil
	}
	return dropLegacyQuotaClaimColumns(db)
}

// quotaClaimRecordsHasLegacyPoolId 检测 quota_claim_records 表是否仍含旧版 pool_id 列。
func quotaClaimRecordsHasLegacyPoolId(db *gorm.DB) (bool, error) {
	var count int64
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		err := db.Raw(
			"SELECT COUNT(*) FROM pragma_table_info('quota_claim_records') WHERE name = 'pool_id'",
		).Scan(&count).Error
		return count > 0, err
	}
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		err := db.Raw(
			"SELECT COUNT(*) FROM information_schema.COLUMNS WHERE table_schema = current_schema() AND table_name = 'quota_claim_records' AND column_name = 'pool_id'",
		).Scan(&count).Error
		return count > 0, err
	}
	err := db.Raw(
		"SELECT COUNT(*) FROM information_schema.COLUMNS WHERE table_schema = DATABASE() AND table_name = 'quota_claim_records' AND column_name = 'pool_id'",
	).Scan(&count).Error
	return count > 0, err
}

// dropLegacyQuotaClaimColumns 删除旧版残留的 pool_id / period_key 列。
// SQLite 的 DROP COLUMN 不允许列仍被索引引用，需先删对应索引。
func dropLegacyQuotaClaimColumns(db *gorm.DB) error {
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		if err := db.Exec("DROP INDEX IF EXISTS idx_quota_claim_records_pool_id").Error; err != nil {
			return err
		}
		if err := db.Exec("DROP INDEX IF EXISTS idx_quota_claim_records_period_key").Error; err != nil {
			return err
		}
		if err := db.Exec("ALTER TABLE quota_claim_records DROP COLUMN pool_id").Error; err != nil {
			return err
		}
		return db.Exec("ALTER TABLE quota_claim_records DROP COLUMN period_key").Error
	}
	return db.Exec("ALTER TABLE quota_claim_records DROP COLUMN pool_id, DROP COLUMN period_key").Error
}

// legacySubscriptionPlanColumns / legacyUserSubscriptionColumns 是随 legacy 订阅配额模型
// 移除而要删除的列（legacy 从早期版本就存在，删列逻辑版本无关：每次启动检测自检）。
var legacySubscriptionPlanColumns = []string{
	"total_amount", "quota_reset_period", "quota_reset_custom_seconds",
	"reset_amount_limit", "weekly_amount_limit", "monthly_amount_limit",
	// 随第三方支付渠道（Stripe/Creem/Waffo Pancake）一起移除的商品 ID 列。
	"stripe_price_id", "creem_product_id", "waffo_pancake_product_id",
}

var legacyUserSubscriptionColumns = []string{
	"cycle_start_at", "cycle_used", "next_cycle_reset_at",
	// 早期重置窗口模型遗留的时间列（现由 period_used/动态窗口取代）。
	"last_reset_time", "next_reset_time",
}

// legacySubscriptionLedgerColumns 是单期账本改造（period_used）移除的累计展示列：
// amount_total 在动态窗口模型下恒为 0；amount_used 曾是跨期累计展示，单期语义由
// period_used 取代（迁移清零起步，不搬历史值）。
var legacySubscriptionLedgerColumns = []string{
	"amount_total", "amount_used",
}

// existingColumnsOf 返回 table 中实际存在的目标列（跨 SQLite/MySQL/PostgreSQL）。
// table 与列名来自上方固定清单（非用户输入），直接拼接 SQL 与 dropLegacyQuotaClaimColumns 一致。
func existingColumnsOf(db *gorm.DB, table string, columns []string) ([]string, error) {
	var present []string
	for _, col := range columns {
		var count int64
		var err error
		switch {
		case common.UsingMainDatabase(common.DatabaseTypeSQLite):
			err = db.Raw("SELECT COUNT(*) FROM pragma_table_info('" + table + "') WHERE name = '" + col + "'").Scan(&count).Error
		case common.UsingMainDatabase(common.DatabaseTypePostgreSQL):
			err = db.Raw("SELECT COUNT(*) FROM information_schema.COLUMNS WHERE table_schema = current_schema() AND table_name = '" + table + "' AND column_name = '" + col + "'").Scan(&count).Error
		default:
			err = db.Raw("SELECT COUNT(*) FROM information_schema.COLUMNS WHERE table_schema = DATABASE() AND table_name = '" + table + "' AND column_name = '" + col + "'").Scan(&count).Error
		}
		if err != nil {
			return nil, err
		}
		if count > 0 {
			present = append(present, col)
		}
	}
	return present, nil
}

// sqliteIndexesOnColumns 返回 SQLite 表上引用了给定列的索引名。SQLite 的 DROP COLUMN
// 不允许列仍被索引引用，必须先删索引；索引清单用 pragma 动态查而不是手工维护——漏一个
// 就是启动期 FATAL（2026-09-10 踩过：legacy 列 next_reset_time 上的旧索引没删，
// 开发库 SQLite 直接起不来，MySQL 因为会随列自动删索引所以演练时没暴露）。
func sqliteIndexesOnColumns(db *gorm.DB, table string, columns []string) ([]string, error) {
	if len(columns) == 0 {
		return nil, nil
	}
	var indexes []string
	err := db.Raw(
		"SELECT DISTINCT il.name FROM pragma_index_list(?) AS il, pragma_index_info(il.name) AS ii WHERE ii.name IN (?)",
		table, columns,
	).Scan(&indexes).Error
	return indexes, err
}

// dropLegacySubscriptionColumns 幂等删除指定表上的 legacy 列。SQLite 逐列 DROP，且先删
// 掉引用这些列的索引（SQLite 不允许 DROP COLUMN 时列仍被索引引用）；MySQL/PostgreSQL
// 一条 ALTER 多列，索引随列自动消失。
func dropLegacySubscriptionColumns(db *gorm.DB, table string, columns []string) error {
	present, err := existingColumnsOf(db, table, columns)
	if err != nil {
		return err
	}
	if len(present) == 0 {
		return nil
	}
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		indexes, err := sqliteIndexesOnColumns(db, table, present)
		if err != nil {
			return err
		}
		for _, idx := range indexes {
			if err := db.Exec("DROP INDEX IF EXISTS " + idx).Error; err != nil {
				return err
			}
		}
		for _, col := range present {
			if err := db.Exec("ALTER TABLE " + table + " DROP COLUMN " + col).Error; err != nil {
				return err
			}
		}
		return nil
	}
	drops := make([]string, 0, len(present))
	for _, col := range present {
		drops = append(drops, "DROP COLUMN "+col)
	}
	return db.Exec("ALTER TABLE " + table + " " + strings.Join(drops, ", ")).Error
}

// ensureDropLegacySubscriptionPlanColumns 删除 subscription_plans 上随 legacy 模型移除的
// 列（total_amount / quota_reset_* / reset_amount_limit / weekly / monthly /
// stripe_price_id / creem_product_id / waffo_pancake_product_id）。
func ensureDropLegacySubscriptionPlanColumns(db *gorm.DB) error {
	return dropLegacySubscriptionColumns(db, "subscription_plans", legacySubscriptionPlanColumns)
}

// ensureDropLegacyUserSubscriptionColumns 删除 user_subscriptions 上随 legacy 模型移除的
// 列（cycle_start_at / cycle_used / next_cycle_reset_at / last_reset_time / next_reset_time）。
// 这些列上可能留有旧版 GORM 建的索引，dropLegacySubscriptionColumns 会在 SQLite 上先删索引。
func ensureDropLegacyUserSubscriptionColumns(db *gorm.DB) error {
	return dropLegacySubscriptionColumns(db, "user_subscriptions", legacyUserSubscriptionColumns)
}

// ensureDropLegacySubscriptionLedgerColumns 删除 user_subscriptions 上单期账本改造
// 移除的累计展示列（amount_total / amount_used，被 period_used 取代）。
func ensureDropLegacySubscriptionLedgerColumns(db *gorm.DB) error {
	return dropLegacySubscriptionColumns(db, "user_subscriptions", legacySubscriptionLedgerColumns)
}

// legacyBackupTables 是历史迁移留下的一次性备份表（_bak_<table>_<date>）。源表
// （abilities / subscription_orders / subscription_plans）仍在并由 AutoMigrate
// 管理，备份已无用途；显式删除，保证升级库与全新建库的表结构一致。
var legacyBackupTables = []string{
	"_bak_abilities_sponsored_20260628",
	"_bak_subscription_orders_20260628",
	"_bak_subscription_plans_20260628",
}

func ensureDropLegacyBackupTables(db *gorm.DB) error {
	for _, table := range legacyBackupTables {
		if !db.Migrator().HasTable(table) {
			continue
		}
		if err := db.Migrator().DropTable(table); err != nil {
			return err
		}
		common.SysLog("dropped legacy backup table " + table)
	}
	return nil
}

func migrateLOGDB() error {
	if err := MigrateAuditLogs(); err != nil {
		return err
	}
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		return migrateClickHouseLogDB()
	}
	return LOG_DB.AutoMigrate(&Log{})
}

func migrateClickHouseLogDB() error {
	ttlDays := clickHouseLogTTLDays()
	if err := LOG_DB.Exec(clickHouseLogCreateTableSQL(ttlDays)).Error; err != nil {
		return err
	}
	return syncClickHouseLogTTL(ttlDays)
}

func clickHouseLogTTLDays() int {
	ttlDays := common.GetEnvOrDefault("LOG_SQL_CLICKHOUSE_TTL_DAYS", 0)
	if ttlDays < 0 {
		return 0
	}
	return ttlDays
}

func clickHouseLogTTLExpression(ttlDays int) string {
	if ttlDays <= 0 {
		return ""
	}
	return fmt.Sprintf("toDateTime(created_at) + INTERVAL %d DAY DELETE", ttlDays)
}

func clickHouseLogTTLClause(ttlDays int) string {
	expression := clickHouseLogTTLExpression(ttlDays)
	if expression == "" {
		return ""
	}
	return "\nTTL " + expression
}

func clickHouseLogCreateTableSQL(ttlDays int) string {
	return fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS logs (
	id Int64 DEFAULT 0,
	user_id Int32 DEFAULT 0,
	created_at Int64 DEFAULT 0,
	type Int32 DEFAULT 0,
	content String DEFAULT '',
	username String DEFAULT '',
	token_name String DEFAULT '',
	model_name String DEFAULT '',
	quota Int32 DEFAULT 0,
	prompt_tokens Int32 DEFAULT 0,
	completion_tokens Int32 DEFAULT 0,
	use_time Int32 DEFAULT 0,
	is_stream UInt8 DEFAULT 0,
	channel_id Int32 DEFAULT 0,
	token_id Int32 DEFAULT 0,
	`+"`group`"+` String DEFAULT '',
	ip String DEFAULT '',
	request_id String DEFAULT '',
	upstream_request_id String DEFAULT '',
	other String DEFAULT ''
)
ENGINE = MergeTree()
PARTITION BY toYYYYMM(toDateTime(created_at))
ORDER BY (created_at, request_id)%s`, clickHouseLogTTLClause(ttlDays))
}

func syncClickHouseLogTTL(ttlDays int) error {
	expression := clickHouseLogTTLExpression(ttlDays)
	if expression != "" {
		return LOG_DB.Exec("ALTER TABLE logs MODIFY TTL " + expression).Error
	}

	hasTTL, err := clickHouseLogTableHasTTL()
	if err != nil {
		return err
	}
	if !hasTTL {
		return nil
	}
	return LOG_DB.Exec("ALTER TABLE logs REMOVE TTL").Error
}

func clickHouseLogTableHasTTL() (bool, error) {
	var createTableSQL string
	if err := LOG_DB.Raw("SHOW CREATE TABLE logs").Scan(&createTableSQL).Error; err != nil {
		return false, err
	}
	return clickHouseCreateTableHasTTL(createTableSQL), nil
}

func clickHouseCreateTableHasTTL(createTableSQL string) bool {
	upperSQL := strings.ToUpper(createTableSQL)
	return strings.Contains(upperSQL, "\nTTL ") || strings.Contains(upperSQL, " TTL ")
}

type sqliteColumnDef struct {
	Name string
	DDL  string
}

// ensureRedemptionTrapColumn 幂等加列:redemptions.is_trap 是已有表上的新列,已到最新
// schema 版本(跳过 autoMigrateAll)的库同样需要补上。HasTable/HasColumn 守卫 + AddColumn,
// SQLite/MySQL/PG 通用;全新安装时表尚不存在,直接返回交给 autoMigrateAll 全量建。
func ensureRedemptionTrapColumn(db *gorm.DB) error {
	if !db.Migrator().HasTable(&Redemption{}) {
		return nil
	}
	if db.Migrator().HasColumn(&Redemption{}, "is_trap") {
		return nil
	}
	return db.Migrator().AddColumn(&Redemption{}, "IsTrap")
}

// ensureImageAssetColumns 幂等补齐附件库新增列：
// image_assets.filename（可读落盘名，空 = 早期 <id>.<ext>）与 image_assets.kind（media/file）。
func ensureImageAssetColumns(db *gorm.DB) error {
	if !db.Migrator().HasTable(&ImageAsset{}) {
		return nil
	}
	if !db.Migrator().HasColumn(&ImageAsset{}, "filename") {
		if err := db.Migrator().AddColumn(&ImageAsset{}, "Filename"); err != nil {
			return err
		}
	}
	if !db.Migrator().HasColumn(&ImageAsset{}, "kind") {
		if err := db.Migrator().AddColumn(&ImageAsset{}, "Kind"); err != nil {
			return err
		}
	}
	return nil
}

// ensurePrivateAvatars 把旧版放在公开目录(<UploadDir>/avatar)里的头像搬到
// <PrivateUploadDir>/avatars，并把 users.avatar 改写成新的取图地址
// `/api/user/avatar?v=<落盘名>`。
//
// 落盘名用统一的 `<功能>-<时间戳>-<随机串>.<ext>`：不带用户 ID —— 归属只认 users.avatar
// 这一行（取图接口从行里取文件名），从文件名反推归属既冗余又容易写错。
//
// 幂等：只匹配还是 /uploads/avatar/ 开头的记录，跑过一次之后不会再命中。
func ensurePrivateAvatars(db *gorm.DB) error {
	// 全新库 / 只带部分表的库（TestMigrateDBAdoptsForeignHeadEndToEnd 这类路径）里
	// users 还不存在、或者还是加 avatar 列之前的旧表结构（TestAuditDatabaseMatrix）。
	// 这里是迁移过程中的早调用，必须自己确认表与列都在，否则直接报 no such table/column。
	if !db.Migrator().HasTable(&User{}) || !db.Migrator().HasColumn(&User{}, "avatar") {
		return nil
	}
	var users []User
	if err := db.Select("id", "avatar").Where("avatar LIKE ?", "/uploads/avatar/%").Find(&users).Error; err != nil {
		return err
	}
	if len(users) == 0 {
		return nil
	}
	legacyDir := filepath.Join(common.UploadDir, "avatar")
	targetDir := filepath.Join(common.PrivateUploadDir, "avatars")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	moved := 0
	for _, user := range users {
		oldName := filepath.Base(user.Avatar)
		ext := strings.TrimPrefix(filepath.Ext(oldName), ".")
		newName := common.UniqueUploadPath(targetDir, common.BuildUploadFilename("avatar", ext))
		data, err := os.ReadFile(filepath.Join(legacyDir, oldName))
		if err != nil {
			// 文件早就不在了：清空引用，前端渲染首字母兜底
			if err := db.Model(&User{}).Where("id = ?", user.Id).Update("avatar", "").Error; err != nil {
				return err
			}
			continue
		}
		if err := os.WriteFile(filepath.Join(targetDir, newName), data, 0o644); err != nil {
			common.SysError("failed to move avatar into private storage: " + err.Error())
			continue
		}
		_ = os.Remove(filepath.Join(legacyDir, oldName))
		if err := db.Model(&User{}).Where("id = ?", user.Id).
			Update("avatar", "/api/user/avatar?v="+url.QueryEscape(newName)).Error; err != nil {
			return err
		}
		moved++
	}
	if moved > 0 {
		common.SysLog("moved " + strconv.Itoa(moved) + " avatars into private storage")
	}
	return nil
}

// ensureChannelAccountModeColumn 幂等加列:channels.account_mode（绑定账户之间的分配方式，
// random / polling）。理由与下面的 coding_plan_* 相同：已有表上的新列，已到最新 schema
// 版本（跳过 autoMigrateAll）的库也要补上。
func ensureChannelAccountModeColumn(db *gorm.DB) error {
	if !db.Migrator().HasTable(&Channel{}) {
		return nil
	}
	if db.Migrator().HasColumn(&Channel{}, "account_mode") {
		return nil
	}
	return db.Migrator().AddColumn(&Channel{}, "AccountMode")
}

// ensureUpstreamSyncSchema 幂等补齐上游同步引入的 schema：task_plugins /
// login_encryption_keys 两张新表，以及 users.access_token_created_at 新列。
// 它们都在 autoMigrateAll 的模型列表里，但已到最新迁移戳的库会跳过 AutoMigrate，
// 因此这里显式补，保证升级库与全新建库的 schema 一致。
func ensureUpstreamSyncSchema(db *gorm.DB) error {
	if err := db.AutoMigrate(&LoginEncryptionKey{}, &TaskPlugin{}); err != nil {
		return err
	}
	if db.Migrator().HasTable(&User{}) && !db.Migrator().HasColumn(&User{}, "access_token_created_at") {
		if err := db.Migrator().AddColumn(&User{}, "access_token_created_at"); err != nil {
			return err
		}
	}
	return nil
}

// ensureTokenAllowUserQuotaQueryColumn 幂等补 tokens.allow_user_quota_query 列。
func ensureTokenAllowUserQuotaQueryColumn(db *gorm.DB) error {
	if !db.Migrator().HasTable(&Token{}) {
		return nil
	}
	if db.Migrator().HasColumn(&Token{}, "allow_user_quota_query") {
		return nil
	}
	return db.Migrator().AddColumn(&Token{}, "AllowUserQuotaQuery")
}

// ensureAccountDisableRuleThresholdColumn 幂等补 accounts.disable_rule_threshold 列。
func ensureAccountDisableRuleThresholdColumn(db *gorm.DB) error {
	if !db.Migrator().HasTable(&Account{}) {
		return nil
	}
	if db.Migrator().HasColumn(&Account{}, "disable_rule_threshold") {
		return nil
	}
	return db.Migrator().AddColumn(&Account{}, "DisableRuleThreshold")
}

// ensureQuotaPoolActivityColumns 幂等补连续签到倍率/补签用到的列与表。
func ensureQuotaPoolActivityColumns(db *gorm.DB) error {
	if db.Migrator().HasTable(&QuotaClaimRecord{}) {
		for _, name := range []string{"BaseQuota", "Rate", "ForDate"} {
			if db.Migrator().HasColumn(&QuotaClaimRecord{}, name) {
				continue
			}
			if err := db.Migrator().AddColumn(&QuotaClaimRecord{}, name); err != nil {
				return err
			}
		}
	}
	if !db.Migrator().HasTable(&QuotaMakeupCard{}) {
		return db.Migrator().CreateTable(&QuotaMakeupCard{})
	}
	return nil
}

// ensureRedemptionClaimColumns 幂等补兑换码领取页用到的三列。
func ensureRedemptionClaimColumns(db *gorm.DB) error {
	if !db.Migrator().HasTable(&Redemption{}) {
		return nil
	}
	for _, name := range []string{"AssignedUserId", "Listed", "Remark"} {
		if db.Migrator().HasColumn(&Redemption{}, name) {
			continue
		}
		if err := db.Migrator().AddColumn(&Redemption{}, name); err != nil {
			return err
		}
	}
	return nil
}

// ensureUserCreditScoreExemptColumn 幂等补 users.credit_score_exempt 列。
func ensureUserCreditScoreExemptColumn(db *gorm.DB) error {
	if !db.Migrator().HasTable(&User{}) {
		return nil
	}
	if db.Migrator().HasColumn(&User{}, "credit_score_exempt") {
		return nil
	}
	return db.Migrator().AddColumn(&User{}, "CreditScoreExempt")
}

// ensureChannelModelSettingsTable 幂等建 channel_model_settings 表（渠道内模型级禁用 +
// 渠道级 context_window 覆盖）。表在 autoMigrateAll 列表里，但 AutoMigrate 只在 schema
// 版本变化时执行；已最新版本库走"跳过迁移"路径不会重跑，需显式建表。
func ensureChannelModelSettingsTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&ChannelModelSetting{}) {
		return nil
	}
	return db.Migrator().CreateTable(&ChannelModelSetting{})
}

// ensureUserNotificationTable 幂等建 user_notifications 表（站内消息）。理由同
// ensureChannelModelSettingsTable：已最新版本库走跳过路径，需显式补表。
func ensureUserNotificationTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&UserNotification{}) {
		return nil
	}
	return db.Migrator().CreateTable(&UserNotification{})
}

// ensureNotifyDeliveryTable 幂等建 notify_deliveries 表（通知幂等键）。理由同上。
func ensureNotifyDeliveryTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&NotifyDelivery{}) {
		return nil
	}
	return db.Migrator().CreateTable(&NotifyDelivery{})
}

// ensureUserLoginDeviceTable 幂等建 user_login_devices 表（新设备登录提醒）。理由同上。
func ensureUserLoginDeviceTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&UserLoginDevice{}) {
		return nil
	}
	return db.Migrator().CreateTable(&UserLoginDevice{})
}

// ensureAnnouncementDispatchTable 幂等建 announcement_dispatches 表（公告群发去重）。
func ensureAnnouncementDispatchTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&AnnouncementDispatch{}) {
		return nil
	}
	return db.Migrator().CreateTable(&AnnouncementDispatch{})
}

// ensureUserNotifyEmailColumns 幂等补齐 users 的通知邮箱三列。
func ensureUserNotifyEmailColumns(db *gorm.DB) error {
	migrator := db.Migrator()
	// 全新库（还没建 users 表）由 AutoMigrate 一并建列；这里只服务存量库。
	if !migrator.HasTable(&User{}) {
		return nil
	}
	for _, field := range []string{"NotifyEmail", "NotifyEmailSource", "NotifyEmailUpdatedAt"} {
		if migrator.HasColumn(&User{}, field) {
			continue
		}
		if err := migrator.AddColumn(&User{}, field); err != nil {
			return err
		}
	}
	return nil
}

// ensureUserAccessTokenClientColumn 幂等补齐托管令牌的来源应用列与索引。
// AddColumn 不会带出 gorm 标签上的索引，存量库在这里补一次；补索引失败只告警。
func ensureUserAccessTokenClientColumn(db *gorm.DB) error {
	migrator := db.Migrator()
	if !migrator.HasTable(&UserAccessToken{}) {
		return nil
	}
	if !migrator.HasColumn(&UserAccessToken{}, "ClientId") {
		if err := migrator.AddColumn(&UserAccessToken{}, "ClientId"); err != nil {
			return err
		}
	}
	if !migrator.HasIndex(&UserAccessToken{}, "ClientId") {
		if err := migrator.CreateIndex(&UserAccessToken{}, "ClientId"); err != nil {
			common.SysLog("failed to create user_access_tokens.client_id index: " + err.Error())
		}
	}
	return nil
}

// ensureUserAccessTokenTable 幂等建 user_access_tokens 表（上游的作用域访问令牌）。
// 理由同 ensureUserNotificationTable：已是最新 schema 版本的存量库走"跳过 AutoMigrate"
// 路径，必须在这里显式补表，否则令牌接口与过期清理报 no such table。
func ensureUserAccessTokenTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&UserAccessToken{}) {
		return nil
	}
	return db.Migrator().CreateTable(&UserAccessToken{})
}

// ensureOIDCProviderTables 幂等建 OIDC Provider 的 5 张表。理由同
// ensureChannelModelSettingsTable：已最新版本库走跳过路径，需显式补表。
func ensureOIDCProviderTables(db *gorm.DB) error {
	for _, table := range []any{&OIDCClient{}, &OIDCAuthCode{}, &OIDCRefreshToken{}, &OIDCConsent{}, &OIDCSigningKey{}} {
		if db.Migrator().HasTable(table) {
			continue
		}
		if err := db.Migrator().CreateTable(table); err != nil {
			return err
		}
	}
	return nil
}

// ensureOIDCClientSecretCipherColumn 幂等补 oidc_clients.secret_cipher 列。
func ensureOIDCClientSecretCipherColumn(db *gorm.DB) error {
	if !db.Migrator().HasTable(&OIDCClient{}) {
		return nil
	}
	if db.Migrator().HasColumn(&OIDCClient{}, "secret_cipher") {
		return nil
	}
	return db.Migrator().AddColumn(&OIDCClient{}, "secret_cipher")
}

// ensureOIDCApplicationProfileColumns 幂等补 oidc_clients 的展示字段列。
func ensureOIDCApplicationProfileColumns(db *gorm.DB) error {
	if !db.Migrator().HasTable(&OIDCClient{}) {
		return nil
	}
	for _, column := range []string{"homepage_url", "icon_url"} {
		if db.Migrator().HasColumn(&OIDCClient{}, column) {
			continue
		}
		if err := db.Migrator().AddColumn(&OIDCClient{}, column); err != nil {
			return err
		}
	}
	return nil
}

// ensureOIDCClientGroupClaimColumn 幂等补 oidc_clients.group_claim_enabled 列。
// 带默认值 true：存量行回填为"允许" ⇒ 升级后既有应用拿到的 claim 与升级前一致。
func ensureOIDCClientGroupClaimColumn(db *gorm.DB) error {
	if !db.Migrator().HasTable(&OIDCClient{}) {
		return nil
	}
	if db.Migrator().HasColumn(&OIDCClient{}, "group_claim_enabled") {
		return nil
	}
	return db.Migrator().AddColumn(&OIDCClient{}, "group_claim_enabled")
}

// ensureAccountsTable 幂等建 accounts 表（凭证与渠道解耦）。理由同
// ensureChannelModelSettingsTable：已最新版本库走跳过路径需显式补表。
func ensureAccountsTable(db *gorm.DB) error {
	if db.Migrator().HasTable(&Account{}) {
		return nil
	}
	return db.Migrator().CreateTable(&Account{})
}

// ensureChannelAccountIdColumn 幂等补 channels.account_id 列。无默认值，
// 存量行为 NULL/0（未挂账户，legacy 降级路径），backfill 逐步回填。
func ensureChannelAccountIdColumn(db *gorm.DB) error {
	if !db.Migrator().HasTable(&Channel{}) {
		return nil
	}
	if !db.Migrator().HasColumn(&Channel{}, "account_id") {
		if err := db.Migrator().AddColumn(&Channel{}, "account_id"); err != nil {
			return err
		}
	}
	return nil
}

// ensureUserApiLabelColumn 幂等补 users.api_label 列与索引（非唯一，空串会互撞）。
// 已最新版本的库走"跳过 AutoMigrate"路径，必须在这里显式补。
func ensureUserApiLabelColumn(db *gorm.DB) error {
	if !db.Migrator().HasTable(&User{}) {
		return nil
	}
	if !db.Migrator().HasColumn(&User{}, "api_label") {
		if err := db.Migrator().AddColumn(&User{}, "ApiLabel"); err != nil {
			return err
		}
	}
	if !db.Migrator().HasIndex(&User{}, "idx_users_api_label") {
		if err := db.Migrator().CreateIndex(&User{}, "ApiLabel"); err != nil {
			return err
		}
	}
	return nil
}

// ensureUserApiLabels 给还没分配过前缀的存量账号补专属 API 子域标签。
// 只认 NULL：空串是管理员显式「移除前缀」留下的，不能在下一次启动时又被生成一个。
// 幂等（只处理 NULL），每条独立更新，写入失败时换一个标签重试。
func ensureUserApiLabels(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&User{}, "api_label") {
		return nil
	}
	var ids []int
	if err := db.Model(&User{}).
		Where("api_label IS NULL").
		Pluck("id", &ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		for attempt := 0; attempt < 5; attempt++ {
			err := db.Model(&User{}).Where("id = ?", id).
				Update("api_label", common.GenerateApiLabel()).Error
			if err == nil {
				break
			}
			if attempt == 4 {
				common.SysLog(fmt.Sprintf("api label backfill failed for user %d: %v", id, err))
			}
		}
	}
	return nil
}

// ensureChannelAccountBackfill 存量渠道账户化 backfill：对 account_id=0 的渠道，
// 每渠道生成一个私有账户（凭证字段一一搬运：key/base_url/代理/多key状态/编码套餐/
// 余额/组织），并回填 account_id。幂等（account_id>0 跳过）；分批事务执行，
// 单渠道失败记日志继续（下轮启动重试），失败计数汇总。
// 渠道 legacy 凭证列不清理（只读降级保留）；账户 AutoGenerated=true 标记系统生成
// （删除渠道后的孤儿清理只回收此类账户）。
func ensureChannelAccountBackfill(db *gorm.DB) error {
	if !db.Migrator().HasTable(&Account{}) || !db.Migrator().HasColumn(&Channel{}, "account_id") {
		return nil
	}
	var channels []*Channel
	if err := db.Where("account_id IS NULL OR account_id = 0").
		Find(&channels).Error; err != nil {
		return err
	}
	if len(channels) == 0 {
		return nil
	}
	failed := 0
	for _, ch := range channels {
		err := db.Transaction(func(tx *gorm.DB) error {
			account := buildPrivateAccountFromChannel(ch)
			if err := tx.Create(account).Error; err != nil {
				return err
			}
			return tx.Model(&Channel{}).Where("id = ?", ch.Id).Update("account_id", account.Id).Error
		})
		if err != nil {
			failed++
			common.SysLog(fmt.Sprintf("channel account backfill failed: channel_id=%d, error=%v", ch.Id, err))
		}
	}
	if failed > 0 {
		common.SysLog(fmt.Sprintf("channel account backfill: %d channels migrated, %d failed (will retry on next startup)", len(channels)-failed, failed))
	} else {
		common.SysLog(fmt.Sprintf("channel account backfill: %d channels migrated to private accounts", len(channels)))
	}
	return nil
}

// ensureModelsContextWindowColumn 幂等补 models.context_window 列（模型级上下文窗口）。
// 理由同 ensureChannelModelSettingsTable：已最新版本库走跳过路径需显式补列。
// AddColumn 无默认值，存量行是 NULL——Go 读作 0（不限制），语义正确，无需回填。
func ensureModelsContextWindowColumn(db *gorm.DB) error {
	if db.Migrator().HasTable(&Model{}) {
		if !db.Migrator().HasColumn(&Model{}, "context_window") {
			if err := db.Migrator().AddColumn(&Model{}, "context_window"); err != nil {
				return err
			}
		}
	}
	return nil
}

func ensureSubscriptionPlanTableSQLite() error {
	if !common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		return nil
	}
	tableName := "subscription_plans"
	if !DB.Migrator().HasTable(tableName) {
		createSQL := `CREATE TABLE ` + "`" + tableName + "`" + ` (
` + "`id`" + ` integer,
` + "`title`" + ` varchar(128) NOT NULL,
` + "`subtitle`" + ` varchar(255) DEFAULT '',
` + "`price_amount`" + ` decimal(10,6) NOT NULL,
` + "`currency`" + ` varchar(8) NOT NULL DEFAULT 'USD',
` + "`duration_unit`" + ` varchar(16) NOT NULL DEFAULT 'month',
` + "`duration_value`" + ` integer NOT NULL DEFAULT 1,
` + "`custom_seconds`" + ` bigint NOT NULL DEFAULT 0,
` + "`enabled`" + ` numeric DEFAULT 1,
` + "`sort_order`" + ` integer DEFAULT 0,
` + "`priority`" + ` integer NOT NULL DEFAULT 0,
` + "`is_recommended`" + ` numeric DEFAULT 0,
` + "`allow_balance_pay`" + ` numeric DEFAULT 1,
` + "`allow_renew`" + ` numeric DEFAULT 1,
` + "`allow_wallet_overflow`" + ` numeric DEFAULT 1,
` + "`max_purchase_per_user`" + ` integer DEFAULT 0,
` + "`max_purchase_total`" + ` integer DEFAULT 0,
` + "`max_active_total`" + ` integer DEFAULT 0,
` + "`upgrade_group`" + ` varchar(64) DEFAULT '',
` + "`downgrade_group`" + ` varchar(64) DEFAULT '',
` + "`max_cumulative_seconds`" + ` bigint NOT NULL DEFAULT 0,
` + "`exclusive_group`" + ` varchar(64) DEFAULT '',
` + "`allowed_groups`" + ` text DEFAULT '',
` + "`reset_windows`" + ` text DEFAULT '',
` + "`created_at`" + ` bigint,
` + "`updated_at`" + ` bigint,
PRIMARY KEY (` + "`id`" + `)
)`
		return DB.Exec(createSQL).Error
	}
	var cols []struct {
		Name string `gorm:"column:name"`
	}
	if err := DB.Raw("PRAGMA table_info(`" + tableName + "`)").Scan(&cols).Error; err != nil {
		return err
	}
	existing := make(map[string]struct{}, len(cols))
	for _, c := range cols {
		existing[c.Name] = struct{}{}
	}
	required := []sqliteColumnDef{
		{Name: "title", DDL: "`title` varchar(128) NOT NULL"},
		{Name: "subtitle", DDL: "`subtitle` varchar(255) DEFAULT ''"},
		{Name: "price_amount", DDL: "`price_amount` decimal(10,6) NOT NULL"},
		{Name: "currency", DDL: "`currency` varchar(8) NOT NULL DEFAULT 'USD'"},
		{Name: "duration_unit", DDL: "`duration_unit` varchar(16) NOT NULL DEFAULT 'month'"},
		{Name: "duration_value", DDL: "`duration_value` integer NOT NULL DEFAULT 1"},
		{Name: "custom_seconds", DDL: "`custom_seconds` bigint NOT NULL DEFAULT 0"},
		{Name: "enabled", DDL: "`enabled` numeric DEFAULT 1"},
		{Name: "sort_order", DDL: "`sort_order` integer DEFAULT 0"},
		{Name: "priority", DDL: "`priority` integer NOT NULL DEFAULT 0"},
		{Name: "is_recommended", DDL: "`is_recommended` numeric DEFAULT 0"},
		{Name: "allow_balance_pay", DDL: "`allow_balance_pay` numeric DEFAULT 1"},
		{Name: "allow_renew", DDL: "`allow_renew` numeric DEFAULT 1"},
		{Name: "allow_wallet_overflow", DDL: "`allow_wallet_overflow` numeric DEFAULT 1"},
		{Name: "max_purchase_per_user", DDL: "`max_purchase_per_user` integer DEFAULT 0"},
		{Name: "max_purchase_total", DDL: "`max_purchase_total` integer DEFAULT 0"},
		{Name: "max_active_total", DDL: "`max_active_total` integer DEFAULT 0"},
		{Name: "upgrade_group", DDL: "`upgrade_group` varchar(64) DEFAULT ''"},
		{Name: "downgrade_group", DDL: "`downgrade_group` varchar(64) DEFAULT ''"},
		{Name: "max_cumulative_seconds", DDL: "`max_cumulative_seconds` bigint NOT NULL DEFAULT 0"},
		{Name: "exclusive_group", DDL: "`exclusive_group` varchar(64) DEFAULT ''"},
		{Name: "allowed_groups", DDL: "`allowed_groups` text DEFAULT ''"},
		{Name: "reset_windows", DDL: "`reset_windows` text DEFAULT ''"},
		{Name: "created_at", DDL: "`created_at` bigint"},
		{Name: "updated_at", DDL: "`updated_at` bigint"},
	}
	for _, col := range required {
		if _, ok := existing[col.Name]; ok {
			continue
		}
		if err := DB.Exec("ALTER TABLE `" + tableName + "` ADD COLUMN " + col.DDL).Error; err != nil {
			return err
		}
	}
	return nil
}

// migrateTokenModelLimitsToText migrates model_limits column from varchar(1024) to text
// This is safe to run multiple times - it checks the column type first
func migrateTokenModelLimitsToText(db *gorm.DB) error {
	// SQLite uses type affinity, so TEXT and VARCHAR are effectively the same — no migration needed
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		return nil
	}

	tableName := "tokens"
	columnName := "model_limits"

	if !db.Migrator().HasTable(tableName) {
		return nil
	}

	if !db.Migrator().HasColumn(&Token{}, columnName) {
		return nil
	}

	var alterSQL string
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		var dataType string
		if err := db.Raw(`SELECT data_type FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = ? AND column_name = ?`,
			tableName, columnName).Scan(&dataType).Error; err != nil {
			common.SysLog(fmt.Sprintf("Warning: failed to query metadata for %s.%s: %v", tableName, columnName, err))
		} else if dataType == "text" {
			return nil
		}
		alterSQL = fmt.Sprintf(`ALTER TABLE %s ALTER COLUMN %s TYPE text`, tableName, columnName)
	} else if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
		var columnType string
		if err := db.Raw(`SELECT COLUMN_TYPE FROM information_schema.columns
				WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
			tableName, columnName).Scan(&columnType).Error; err != nil {
			common.SysLog(fmt.Sprintf("Warning: failed to query metadata for %s.%s: %v", tableName, columnName, err))
		} else if strings.ToLower(columnType) == "text" {
			return nil
		}
		alterSQL = fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s text", tableName, columnName)
	} else {
		return nil
	}

	if alterSQL != "" {
		if err := db.Exec(alterSQL).Error; err != nil {
			return fmt.Errorf("failed to migrate %s.%s to text: %w", tableName, columnName, err)
		}
		common.SysLog(fmt.Sprintf("Successfully migrated %s.%s to text", tableName, columnName))
	}
	return nil
}

// migrateSubscriptionPlanPriceAmount migrates price_amount column from float/double to decimal(10,6)
// This is safe to run multiple times - it checks the column type first
func migrateSubscriptionPlanPriceAmount(db *gorm.DB) error {
	// SQLite doesn't support ALTER COLUMN, and its type affinity handles this automatically
	// Skip early to avoid GORM parsing the existing table DDL which may cause issues
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		return nil
	}

	tableName := "subscription_plans"
	columnName := "price_amount"

	// Check if table exists first
	if !db.Migrator().HasTable(tableName) {
		return nil
	}

	// Check if column exists
	if !db.Migrator().HasColumn(&SubscriptionPlan{}, columnName) {
		return nil
	}

	var alterSQL string
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		// PostgreSQL: Check if already decimal/numeric
		var dataType string
		if err := db.Raw(`SELECT data_type FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = ? AND column_name = ?`,
			tableName, columnName).Scan(&dataType).Error; err != nil {
			common.SysLog(fmt.Sprintf("Warning: failed to query metadata for %s.%s: %v", tableName, columnName, err))
		} else if dataType == "numeric" {
			return nil // Already decimal/numeric
		}
		alterSQL = fmt.Sprintf(`ALTER TABLE %s ALTER COLUMN %s TYPE decimal(10,6) USING %s::decimal(10,6)`,
			tableName, columnName, columnName)
	} else if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
		// MySQL: Check if already decimal
		var columnType string
		if err := db.Raw(`SELECT COLUMN_TYPE FROM information_schema.columns
				WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
			tableName, columnName).Scan(&columnType).Error; err != nil {
			common.SysLog(fmt.Sprintf("Warning: failed to query metadata for %s.%s: %v", tableName, columnName, err))
		} else if strings.HasPrefix(strings.ToLower(columnType), "decimal") {
			return nil // Already decimal
		}
		alterSQL = fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s decimal(10,6) NOT NULL DEFAULT 0",
			tableName, columnName)
	} else {
		return nil
	}

	if alterSQL != "" {
		if err := db.Exec(alterSQL).Error; err != nil {
			return fmt.Errorf("failed to migrate %s.%s to decimal: %w", tableName, columnName, err)
		}
		common.SysLog(fmt.Sprintf("Successfully migrated %s.%s to decimal(10,6)", tableName, columnName))
	}
	return nil
}

func closeDB(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	err = sqlDB.Close()
	return err
}

func CloseDB() error {
	if LOG_DB != DB {
		err := closeDB(LOG_DB)
		if err != nil {
			return err
		}
	}
	return closeDB(DB)
}

// checkMySQLChineseSupport ensures the MySQL connection and current schema
// default charset/collation can store Chinese characters. It allows common
// Chinese-capable charsets (utf8mb4, utf8, gbk, big5, gb18030) and panics otherwise.
func checkMySQLChineseSupport(db *gorm.DB) error {
	// 仅检测：当前库默认字符集/排序规则 + 各表的排序规则（隐含字符集）

	// Read current schema defaults
	var schemaCharset, schemaCollation string
	err := db.Raw("SELECT DEFAULT_CHARACTER_SET_NAME, DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = DATABASE()").Row().Scan(&schemaCharset, &schemaCollation)
	if err != nil {
		return fmt.Errorf("读取当前库默认字符集/排序规则失败 / Failed to read schema default charset/collation: %v", err)
	}

	toLower := func(s string) string { return strings.ToLower(s) }
	// Allowed charsets that can store Chinese text
	allowedCharsets := map[string]string{
		"utf8mb4": "utf8mb4_",
		"utf8":    "utf8_",
		"gbk":     "gbk_",
		"big5":    "big5_",
		"gb18030": "gb18030_",
	}
	isChineseCapable := func(cs, cl string) bool {
		csLower := toLower(cs)
		clLower := toLower(cl)
		if prefix, ok := allowedCharsets[csLower]; ok {
			if clLower == "" {
				return true
			}
			return strings.HasPrefix(clLower, prefix)
		}
		// 如果仅提供了排序规则，尝试按排序规则前缀判断
		for _, prefix := range allowedCharsets {
			if strings.HasPrefix(clLower, prefix) {
				return true
			}
		}
		return false
	}

	// 1) 当前库默认值必须支持中文
	if !isChineseCapable(schemaCharset, schemaCollation) {
		return fmt.Errorf("当前库默认字符集/排序规则不支持中文：schema(%s/%s)。请将库设置为 utf8mb4/utf8/gbk/big5/gb18030 / Schema default charset/collation is not Chinese-capable: schema(%s/%s). Please set to utf8mb4/utf8/gbk/big5/gb18030",
			schemaCharset, schemaCollation, schemaCharset, schemaCollation)
	}

	// 2) 所有物理表的排序规则（隐含字符集）必须支持中文
	type tableInfo struct {
		Name      string
		Collation *string
	}
	var tables []tableInfo
	if err := db.Raw("SELECT TABLE_NAME, TABLE_COLLATION FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'").Scan(&tables).Error; err != nil {
		return fmt.Errorf("读取表排序规则失败 / Failed to read table collations: %v", err)
	}

	var badTables []string
	for _, t := range tables {
		// NULL 或空表示继承库默认设置，已在上面校验库默认，视为通过
		if t.Collation == nil || *t.Collation == "" {
			continue
		}
		cl := *t.Collation
		// 仅凭排序规则判断是否中文可用
		ok := false
		lower := strings.ToLower(cl)
		for _, prefix := range allowedCharsets {
			if strings.HasPrefix(lower, prefix) {
				ok = true
				break
			}
		}
		if !ok {
			badTables = append(badTables, fmt.Sprintf("%s(%s)", t.Name, cl))
		}
	}

	if len(badTables) > 0 {
		// 限制输出数量以避免日志过长
		maxShow := 20
		shown := badTables
		if len(shown) > maxShow {
			shown = shown[:maxShow]
		}
		return fmt.Errorf(
			"存在不支持中文的表，请修复其排序规则/字符集。示例（最多展示 %d 项）：%v / Found tables not Chinese-capable. Please fix their collation/charset. Examples (showing up to %d): %v",
			maxShow, shown, maxShow, shown,
		)
	}
	return nil
}

var (
	lastPingTime time.Time
	pingMutex    sync.Mutex
)

func PingDB() error {
	pingMutex.Lock()
	defer pingMutex.Unlock()

	if time.Since(lastPingTime) < time.Second*10 {
		return nil
	}

	sqlDB, err := DB.DB()
	if err != nil {
		log.Printf("Error getting sql.DB from GORM: %v", err)
		return err
	}

	err = sqlDB.Ping()
	if err != nil {
		log.Printf("Error pinging DB: %v", err)
		return err
	}

	lastPingTime = time.Now()
	common.SysLog("Database pinged successfully")
	return nil
}

// ensureGroupPinTables 幂等建固定分组两表（group_pin_products / group_pins）并补列。
// 表由 AutoMigrate（升日期路径）创建；存量已最新库走"跳过迁移"路径不重跑
// AutoMigrate，需在这里显式补齐。AutoMigrate 幂等：表存在只补缺失列
// （260909-group-pin 之后商品模型新增 subtitle/is_recommended 等列即靠这里兜底）。
func ensureGroupPinTables(db *gorm.DB) error {
	if err := db.AutoMigrate(&GroupPinProduct{}); err != nil {
		return err
	}
	return db.AutoMigrate(&GroupPin{})
}

// ensureSubscriptionOrderPinColumns 幂等补 subscription_orders.kind / pin_product_id
// 列（固定分组订单分流）。理由同 ensureGroupPinTables：skip 路径的已最新库需显式补列。
func ensureSubscriptionOrderPinColumns(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&SubscriptionOrder{}, "kind") {
		if err := db.Migrator().AddColumn(&SubscriptionOrder{}, "kind"); err != nil {
			return err
		}
	}
	if err := db.Model(&SubscriptionOrder{}).Where("kind IS NULL").Update("kind", OrderKindSubscription).Error; err != nil {
		return err
	}
	if !db.Migrator().HasColumn(&SubscriptionOrder{}, "pin_product_id") {
		return db.Migrator().AddColumn(&SubscriptionOrder{}, "pin_product_id")
	}
	return nil
}

// ensureChannelRetryColumns 给存量库补上渠道级重试的四列（幂等）。
// 这几项必须是渠道自己的列：放在渠道 setting 里时，挂账户的渠道保存会被剥离、
// 读取时 GetSetting() 又直接返回账户设置 —— 等于配不上也用不了。
func ensureChannelRetryColumns(db *gorm.DB) error {
	if db == nil || !db.Migrator().HasTable(&Channel{}) {
		return nil
	}
	for _, field := range []string{"RetryEnabled", "RetryAddStatusCodes", "RetryRemoveStatusCodes", "RetryTimes"} {
		if db.Migrator().HasColumn(&Channel{}, field) {
			continue
		}
		if err := db.Migrator().AddColumn(&Channel{}, field); err != nil {
			return err
		}
	}
	return nil
}

// ensureAccountDisableRuleColumns 给存量库补上账户的「手动停用规则」两列（幂等）。
// 规则挂在账户上而不是渠道上：额度/凭证是账户属性，一个账户被多个渠道绑定时
// 只需停一处，选路自会跳过（与套餐自动控停账户的做法一致）。
func ensureAccountDisableRuleColumns(db *gorm.DB) error {
	if db == nil || !db.Migrator().HasTable(&Account{}) {
		return nil
	}
	for _, field := range []string{"DisableStatusCodes", "DisableKeywords"} {
		if db.Migrator().HasColumn(&Account{}, field) {
			continue
		}
		if err := db.Migrator().AddColumn(&Account{}, field); err != nil {
			return err
		}
	}
	return nil
}

// ensureChannelTestRecordPerfColumns 幂等补 channel_test_records 的性能列
// （流式首字耗时、输出 token 数）。存量行为 NULL，聚合侧按"没有样本"跳过。
func ensureChannelTestRecordPerfColumns(db *gorm.DB) error {
	if !db.Migrator().HasTable(&ChannelTestRecord{}) {
		return nil
	}
	for _, column := range []string{"ttft_ms", "output_tokens"} {
		if db.Migrator().HasColumn(&ChannelTestRecord{}, column) {
			continue
		}
		if err := db.Migrator().AddColumn(&ChannelTestRecord{}, column); err != nil {
			return err
		}
	}
	return nil
}
