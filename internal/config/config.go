package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v2"
)

type Config struct {
	MySQL     MySQLConfig      `yaml:"mysql"`
	Databases []DatabaseConfig `yaml:"databases"`
	Log       LogConfig        `yaml:"log"`
	Back      BackConfig       `yaml:"back"`
}

type MySQLConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type DatabaseConfig struct {
	Name   string `yaml:"name"`
	Tables string `yaml:"tables"` // "*" 表示全部表，或 "table1,table2"
}

type LogConfig struct {
	Level      string `yaml:"level"`
	Filename   string `yaml:"filename"`
	MaxSize    int    `yaml:"max_size"`
	MaxAge     int    `yaml:"max_age"`
	MaxBackups int    `yaml:"max_backups"`
}

type BackConfig struct {
	IsRun             int    `yaml:"is_run"`
	BackDir           string `yaml:"back_dir"`
	ZapDir            string `yaml:"zap_dir"`
	Count             int    `yaml:"count"`
	MaxGoroutineCount int    `yaml:"max_goroutine_count"`
	Timer             string `yaml:"timer"`
	Password          string `yaml:"password"`
}

var globalConfig *Config

func Init(path string) error {
	conf, err := loadConfig(path)
	if err != nil {
		return fmt.Errorf("加载配置文件失败: %w", err)
	}

	if err := validateConfig(conf); err != nil {
		return fmt.Errorf("配置校验失败: %w", err)
	}

	applyEnvOverrides(conf)
	globalConfig = conf
	return nil
}

func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var conf Config
	if err := yaml.Unmarshal(data, &conf); err != nil {
		return nil, err
	}

	return &conf, nil
}

func validateConfig(conf *Config) error {
	if conf.MySQL.Host == "" {
		return errors.New("mysql.host 不能为空")
	}
	if conf.MySQL.Port <= 0 || conf.MySQL.Port > 65535 {
		return errors.New("mysql.port 无效")
	}
	if conf.MySQL.Username == "" {
		return errors.New("mysql.username 不能为空")
	}
	if conf.MySQL.Password == "" {
		return errors.New("mysql.password 不能为空")
	}
	if len(conf.Databases) == 0 {
		return errors.New("databases 不能为空")
	}
	for i, db := range conf.Databases {
		if db.Name == "" {
			return fmt.Errorf("databases[%d].name 不能为空", i)
		}
		if db.Tables == "" {
			conf.Databases[i].Tables = "*"
		}
	}
	if conf.Back.BackDir == "" {
		return errors.New("back.back_dir 不能为空")
	}
	if conf.Back.Timer == "" {
		return errors.New("back.timer 不能为空")
	}
	if conf.Back.Count <= 0 {
		conf.Back.Count = 5
	}
	if conf.Back.MaxGoroutineCount <= 0 {
		conf.Back.MaxGoroutineCount = 200
	}
	if conf.Back.ZapDir == "" {
		conf.Back.ZapDir = "data"
	}
	if conf.Log.Filename == "" {
		conf.Log.Filename = "info.log"
	}
	if conf.Log.MaxSize <= 0 {
		conf.Log.MaxSize = 10
	}
	if conf.Log.MaxAge <= 0 {
		conf.Log.MaxAge = 30
	}
	if conf.Log.MaxBackups <= 0 {
		conf.Log.MaxBackups = 7
	}
	if conf.Log.Level == "" {
		conf.Log.Level = "info"
	}

	if err := validateCronExpr(conf.Back.Timer); err != nil {
		return fmt.Errorf("back.timer cron 表达式无效: %w", err)
	}

	return nil
}

func validateCronExpr(expr string) error {
	fields := strings.Fields(expr)
	if len(fields) < 5 || len(fields) > 6 {
		return errors.New("cron 表达式格式错误")
	}
	return nil
}

func applyEnvOverrides(conf *Config) {
	if v := os.Getenv("MYSQL_HOST"); v != "" {
		conf.MySQL.Host = v
	}
	if v := os.Getenv("MYSQL_PORT"); v != "" {
		fmt.Sscanf(v, "%d", &conf.MySQL.Port)
	}
	if v := os.Getenv("MYSQL_USERNAME"); v != "" {
		conf.MySQL.Username = v
	}
	if v := os.Getenv("MYSQL_PASSWORD"); v != "" {
		conf.MySQL.Password = v
	}
	if v := os.Getenv("BACK_DIR"); v != "" {
		conf.Back.BackDir = v
	}
}

func Get() *Config {
	return globalConfig
}

func Reload(path string) (*Config, error) {
	conf, err := loadConfig(path)
	if err != nil {
		return nil, fmt.Errorf("加载配置文件失败: %w", err)
	}

	if err := validateConfig(conf); err != nil {
		return nil, fmt.Errorf("配置校验失败: %w", err)
	}

	applyEnvOverrides(conf)
	globalConfig = conf
	return conf, nil
}

func GetMySQLDSN(dbName string) string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&loc=Local",
		globalConfig.MySQL.Username,
		globalConfig.MySQL.Password,
		globalConfig.MySQL.Host,
		globalConfig.MySQL.Port,
		dbName,
	)
}

func GetTempDirName() string {
	now := time.Now()
	return fmt.Sprintf("%d%02d%02d", now.Year(), now.Month(), now.Day())
}

func GetZipFileName(dbName string) string {
	now := time.Now()
	return fmt.Sprintf("%s-%d%02d%02d-%d.zip",
		dbName,
		now.Year(), now.Month(), now.Day(),
		now.Unix(),
	)
}

func GetZipPassword() string {
	if globalConfig.Back.Password == "" {
		return ""
	}
	now := time.Now()
	return fmt.Sprintf("%s%d%02d%02d",
		globalConfig.Back.Password,
		now.Year(), now.Month(), now.Day(),
	)
}
