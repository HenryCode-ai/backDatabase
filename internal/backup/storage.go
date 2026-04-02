package backup

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"BackupDatabase/internal/config"
	"BackupDatabase/pkg/file"

	ezip "github.com/alexmullins/zip"
	"go.uber.org/zap"
)

type Storage struct {
	backDir     string
	zapDir      string
	zipPassword string
	count       int
}

func NewStorage(conf *config.Config) *Storage {
	return &Storage{
		backDir:     conf.Back.BackDir,
		zapDir:      conf.Back.ZapDir,
		zipPassword: config.GetZipPassword(),
		count:       conf.Back.Count,
	}
}

func (s *Storage) CompressAndSave(tempDir string, dbName string) (string, error) {
	zapDir := filepath.Join(s.backDir, s.zapDir)
	if err := file.CreateDir(zapDir); err != nil {
		return "", fmt.Errorf("创建备份目录失败: %w", err)
	}

	zipFilename := config.GetZipFileName(dbName)
	zipPath := filepath.Join(zapDir, zipFilename)

	if dbName != "" {
		dbDir := filepath.Join(tempDir, dbName)
		if err := s.compress(dbDir, zipPath, s.zipPassword); err != nil {
			return "", fmt.Errorf("压缩失败: %w", err)
		}
	} else {
		if err := s.compress(tempDir, zipPath, s.zipPassword); err != nil {
			return "", fmt.Errorf("压缩失败: %w", err)
		}
	}

	zap.L().Info("备份包创建完成", zap.String("file", zipPath))
	return zipPath, nil
}

func (s *Storage) CompressMultiDatabases(tempDir string, dbNames []string) ([]string, error) {
	zapDir := filepath.Join(s.backDir, s.zapDir)
	if err := file.CreateDir(zapDir); err != nil {
		return nil, fmt.Errorf("创建备份目录失败: %w", err)
	}

	var zipPaths []string
	for _, dbName := range dbNames {
		dbDir := filepath.Join(tempDir, dbName)
		zipFilename := config.GetZipFileName(dbName)
		zipPath := filepath.Join(zapDir, zipFilename)

		if err := s.compress(dbDir, zipPath, s.zipPassword); err != nil {
			zap.L().Warn("数据库压缩失败", zap.String("db", dbName), zap.Error(err))
			continue
		}

		zipPaths = append(zipPaths, zipPath)
		zap.L().Info("数据库备份包创建完成", zap.String("db", dbName), zap.String("file", zipPath))
	}

	return zipPaths, nil
}

func (s *Storage) compress(srcDir, destZip, password string) error {
	exists, err := file.PathExists(srcDir)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("源目录不存在: %s", srcDir)
	}

	zipfile, err := os.Create(destZip)
	if err != nil {
		return err
	}
	defer zipfile.Close()

	archive := ezip.NewWriter(zipfile)
	defer archive.Close()

	return filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == srcDir {
			return nil
		}

		header, err := ezip.FileInfoHeader(info)
		if err != nil {
			return err
		}

		path = strings.ReplaceAll(path, "\\", "/")
		srcDir = strings.ReplaceAll(srcDir, "\\", "/")
		header.Name = strings.Trim(strings.Replace(path, srcDir, "", -1), "/")

		if password != "" {
			header.SetPassword(password)
		}

		if !info.IsDir() {
			header.Method = zip.Deflate
		}

		writer, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}

		if !info.IsDir() {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			data, err := io.ReadAll(f)
			if err != nil {
				return err
			}
			_, err = writer.Write(data)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Storage) CleanOldBackups() error {
	zapDir := filepath.Join(s.backDir, s.zapDir)

	exists, err := file.PathExists(zapDir)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	count, err := file.CleanOldFiles(zapDir, s.count)
	if err != nil {
		return fmt.Errorf("清理旧备份失败: %w", err)
	}

	zap.L().Info("旧备份清理完成", zap.Int("删除数量", count))
	return nil
}

func (s *Storage) RemoveTempDir(tempDir string) error {
	if err := os.RemoveAll(tempDir); err != nil {
		return fmt.Errorf("删除临时目录失败: %w", err)
	}
	zap.L().Info("临时目录已清理", zap.String("dir", tempDir))
	return nil
}
