package backup

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"BackupDatabase/internal/config"
	"BackupDatabase/pkg/file"

	"go.uber.org/zap"
)

type BackupCore struct {
	config     *config.Config
	tempDir    string
	workerPool chan struct{}
	results    map[string]map[string]error
	mu         sync.Mutex
}

func NewBackupCore(conf *config.Config) (*BackupCore, error) {
	bc := &BackupCore{
		config:     conf,
		workerPool: make(chan struct{}, conf.Back.MaxGoroutineCount),
		results:    make(map[string]map[string]error),
	}

	zap.L().Info("备份核心初始化完成",
		zap.Int("数据库数量", len(conf.Databases)))

	return bc, nil
}

func (bc *BackupCore) Run(ctx context.Context) error {
	startTime := time.Now()
	zap.L().Info("========== 备份开始 ==========")

	tempDir, err := file.CreateTempDir(bc.config.Back.BackDir)
	if err != nil {
		return fmt.Errorf("创建临时目录失败: %w", err)
	}
	bc.tempDir = tempDir

	for _, dbConfig := range bc.config.Databases {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		zap.L().Info("开始备份数据库", zap.String("db", dbConfig.Name))

		dumper, err := NewMySQLDumper(bc.config, dbConfig.Name)
		if err != nil {
			zap.L().Error("数据库连接失败", zap.String("db", dbConfig.Name), zap.Error(err))
			continue
		}

		dbTempDir := filepath.Join(tempDir, dbConfig.Name)
		if err := file.CreateDir(dbTempDir); err != nil {
			zap.L().Error("创建数据库临时目录失败", zap.String("db", dbConfig.Name), zap.Error(err))
			dumper.Close()
			continue
		}

		if err := bc.backupDatabase(ctx, dumper, dbConfig, dbTempDir); err != nil {
			zap.L().Error("数据库备份失败", zap.String("db", dbConfig.Name), zap.Error(err))
		}

		dumper.Close()
	}

	storage := NewStorage(bc.config)

	zipPath, err := storage.CompressAndSave(tempDir, "")
	if err != nil {
		return fmt.Errorf("压缩失败: %w", err)
	}

	if err := storage.CleanOldBackups(); err != nil {
		zap.L().Warn("清理旧备份失败", zap.Error(err))
	}

	elapsed := time.Since(startTime)
	zap.L().Info("========== 备份完成 ==========",
		zap.String("耗时", elapsed.String()),
		zap.String("备份文件", zipPath),
	)

	return nil
}

func (bc *BackupCore) backupDatabase(ctx context.Context, dumper *MySQLDumper, dbConfig config.DatabaseConfig, dbTempDir string) error {
	tables := parseTables(dbConfig.Tables)
	zap.L().Info("开始备份表", zap.String("db", dbConfig.Name), zap.Any("tables", tables))

	bc.results[dbConfig.Name] = make(map[string]error)

	if tables[0] == "*" {
		if _, err := dumper.DumpFull(dbTempDir); err != nil {
			return fmt.Errorf("全库备份失败: %w", err)
		}
	} else {
		var wg sync.WaitGroup
		errChan := make(chan error, len(tables))

		for _, table := range tables {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			bc.workerPool <- struct{}{}
			wg.Add(1)

			go func(t string) {
				defer wg.Done()
				defer func() { <-bc.workerPool }()

				_, err := dumper.DumpTable(t, dbTempDir)
				bc.mu.Lock()
				bc.results[dbConfig.Name][t] = err
				bc.mu.Unlock()

				if err != nil {
					errChan <- fmt.Errorf("表 %s 备份失败: %w", t, err)
					zap.L().Error("表备份失败", zap.String("table", t), zap.Error(err))
				}
			}(table)
		}

		wg.Wait()
	}

	return nil
}

func parseTables(tablesStr string) []string {
	tablesStr = strings.TrimSpace(tablesStr)
	if tablesStr == "*" {
		return []string{"*"}
	}

	tables := strings.Split(tablesStr, ",")
	var result []string
	for _, t := range tables {
		t = strings.TrimSpace(t)
		if t != "" {
			result = append(result, t)
		}
	}
	return result
}

func (bc *BackupCore) GetResults() map[string]map[string]error {
	bc.mu.Lock()
	defer bc.mu.Unlock()
	return bc.results
}

func (bc *BackupCore) GetTempDir() string {
	return bc.tempDir
}
