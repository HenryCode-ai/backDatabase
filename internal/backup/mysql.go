package backup

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"BackupDatabase/internal/config"
	"BackupDatabase/pkg/file"

	"github.com/go-sql-driver/mysql"
	_ "github.com/go-sql-driver/mysql"
	"go.uber.org/zap"
)

type MySQLDumper struct {
	db       *sql.DB
	dumpDir  string
	host     string
	port     int
	username string
	password string
	dbName   string
}

func NewMySQLDumper(conf *config.Config, dbName string) (*MySQLDumper, error) {
	mysqlConfig := mysql.NewConfig()
	mysqlConfig.User = conf.MySQL.Username
	mysqlConfig.Passwd = conf.MySQL.Password
	mysqlConfig.Net = "tcp"
	mysqlConfig.Addr = fmt.Sprintf("%s:%d", conf.MySQL.Host, conf.MySQL.Port)
	mysqlConfig.DBName = dbName
	mysqlConfig.ParseTime = true
	mysqlConfig.Loc = nil

	db, err := sql.Open("mysql", mysqlConfig.FormatDSN())
	if err != nil {
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("数据库ping失败: %w", err)
	}

	dumpDir := filepath.Join(conf.Back.BackDir, config.GetTempDirName())
	if err := file.CreateDir(dumpDir); err != nil {
		return nil, fmt.Errorf("创建临时目录失败: %w", err)
	}

	return &MySQLDumper{
		db:       db,
		dumpDir:  dumpDir,
		host:     conf.MySQL.Host,
		port:     conf.MySQL.Port,
		username: conf.MySQL.Username,
		password: conf.MySQL.Password,
		dbName:   dbName,
	}, nil
}

func (m *MySQLDumper) UseDatabase(dbName string) error {
	m.dbName = dbName
	_, err := m.db.Exec("USE " + dbName)
	return err
}

func (m *MySQLDumper) DumpFull(outputDir string) (string, error) {
	zap.L().Info("开始全量备份数据库", zap.String("db", m.dbName))
	tables, err := m.getTables()
	if err != nil {
		return "", err
	}
	return m.dumpTables(tables, outputDir)
}

func (m *MySQLDumper) getTables() ([]string, error) {
	rows, err := m.db.Query("SHOW FULL TABLES WHERE Table_type = 'BASE TABLE'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName, tableType string
		if err := rows.Scan(&tableName, &tableType); err != nil {
			return nil, err
		}
		tables = append(tables, tableName)
	}

	zap.L().Info("获取到的表列表", zap.Any("tables", tables))
	return tables, nil
}

func (m *MySQLDumper) getViews() ([]string, error) {
	rows, err := m.db.Query("SHOW FULL TABLES WHERE Table_type = 'VIEW'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var views []string
	for rows.Next() {
		var tableName, tableType string
		if err := rows.Scan(&tableName, &tableType); err != nil {
			return nil, err
		}
		views = append(views, tableName)
	}
	return views, nil
}

func (m *MySQLDumper) dumpTables(tables []string, outputDir string) (string, error) {
	extraFile, err := m.createDefaultsFile()
	if err != nil {
		return "", err
	}
	defer os.Remove(extraFile)

	filename := fmt.Sprintf("%s.sql", m.dbName)
	outputPath := filepath.Join(outputDir, filename)

	outputFile, err := os.Create(outputPath)
	if err != nil {
		return "", err
	}
	defer outputFile.Close()

	for i, table := range tables {
		zap.L().Info("备份表中", zap.String("table", table), zap.Int("进度", i+1), zap.Int("总数", len(tables)))

		tableFile := filepath.Join(m.dumpDir, table+".sql")
		cmdStr := fmt.Sprintf("mysqldump --defaults-extra-file=%s --single-transaction --skip-lock-tables %s %s >%s",
			extraFile, m.dbName, table, tableFile)

		command := exec.Command("cmd", "/c", cmdStr)
		output, err := command.CombinedOutput()
		if err != nil {
			zap.L().Warn("表备份失败，跳过", zap.String("table", table), zap.String("error", string(output)))
			continue
		}

		data, err := os.ReadFile(tableFile)
		if err != nil {
			continue
		}
		outputFile.Write(data)
		os.Remove(tableFile)
	}

	zap.L().Info("全量备份完成", zap.String("file", outputPath))
	return outputPath, nil
}

func (m *MySQLDumper) DumpTable(tableName string, outputDir string) (string, error) {
	zap.L().Info("开始备份表", zap.String("table", tableName))

	extraFile, err := m.createDefaultsFile()
	if err != nil {
		return "", err
	}
	defer os.Remove(extraFile)

	filename := fmt.Sprintf("%s.sql", tableName)
	outputPath := filepath.Join(outputDir, filename)

	cmdStr := fmt.Sprintf("mysqldump --defaults-extra-file=%s --single-transaction --skip-lock-tables %s %s >%s",
		extraFile, m.dbName, tableName, outputPath)

	command := exec.Command("cmd", "/c", cmdStr)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("表 %s 备份失败: %w, output: %s", tableName, err, string(output))
	}

	zap.L().Info("表备份完成", zap.String("table", tableName), zap.String("file", outputPath))
	return outputPath, nil
}

func (m *MySQLDumper) createDefaultsFile() (string, error) {
	extraFile := filepath.Join(m.dumpDir, "my.cnf")

	content := fmt.Sprintf(`[mysqldump]
user=%s
password=%s
host=%s
port=%d
`, m.username, m.password, m.host, m.port)

	if err := os.WriteFile(extraFile, []byte(content), 0600); err != nil {
		return "", fmt.Errorf("创建临时配置文件失败: %w", err)
	}

	return extraFile, nil
}

func (m *MySQLDumper) execCommand(cmd string) error {
	isWindows := runtime.GOOS == "windows"

	var name, param string
	if isWindows {
		name = "cmd"
		param = "/c"
	} else {
		name = "bash"
		param = "-c"
	}

	command := exec.Command(name, param, cmd)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("执行备份命令失败: %w, output: %s", err, string(output))
	}
	return nil
}

func (m *MySQLDumper) Close() error {
	if m.db != nil {
		return m.db.Close()
	}
	return nil
}

func (m *MySQLDumper) GetTempDir() string {
	return m.dumpDir
}
