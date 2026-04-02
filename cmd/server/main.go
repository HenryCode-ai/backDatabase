package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"BackupDatabase/internal/backup"
	"BackupDatabase/internal/config"
	"BackupDatabase/internal/logger"

	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
)

var (
	backupCore *backup.BackupCore
	ctx        context.Context
	cancel     context.CancelFunc
	configPath = "config.yaml"
	conf       *config.Config
	proc       *exec.Cmd
)

func init() {
	fmt.Println("1. 初始化配置...")
	if err := config.Init(configPath); err != nil {
		fmt.Fprintf(os.Stderr, "配置初始化失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("   配置初始化完成")

	fmt.Println("2. 初始化日志...")
	if err := logger.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "日志初始化失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("   日志初始化完成")

	fmt.Println("3. 检查单实例...")
	if !acquireLock() {
		fmt.Fprintf(os.Stderr, "程序已在运行中，拒绝启动\n")
		os.Exit(1)
	}
	fmt.Println("   单实例检查通过")

	fmt.Println("4. 初始化备份核心...")
	conf = config.Get()
	bc, err := backup.NewBackupCore(conf)
	if err != nil {
		zap.L().Fatal("备份核心初始化失败", zap.Error(err))
	}
	backupCore = bc
	fmt.Println("   备份核心初始化完成")

	ctx, cancel = context.WithCancel(context.Background())

	zap.L().Info("备份程序初始化完成")
}

func acquireLock() bool {
	lockFile := ".backup.lock"
	f, err := os.OpenFile(lockFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

func releaseLock() {
	lockFile := ".backup.lock"
	os.Remove(lockFile)
}

func reloadConfig() error {
	zap.L().Info("开始重载配置...")

	newConf, err := config.Reload(configPath)
	if err != nil {
		zap.L().Error("配置重载失败", zap.Error(err))
		return fmt.Errorf("配置重载失败: %w", err)
	}

	conf = newConf

	bc, err := backup.NewBackupCore(conf)
	if err != nil {
		zap.L().Error("备份核心重创建失败", zap.Error(err))
		return fmt.Errorf("备份核心重创建失败: %w", err)
	}
	backupCore = bc

	zap.L().Info("配置重载完成")
	return nil
}

func run() {
	start := time.Now()
	fmt.Println(">>>>>>>>>> 备份任务开始 <<<<<<<<<<")
	zap.L().Info(">>>>>>>>>> 备份任务开始 <<<<<<<<<<")

	if err := backupCore.Run(ctx); err != nil {
		fmt.Printf("备份执行失败: %v\n", err)
		zap.L().Error("备份执行失败", zap.Error(err))
		return
	}

	elapsed := time.Since(start)
	fmt.Printf("执行完毕，总耗时: %v\n", elapsed)
	zap.L().Info(">>>>>>>>>> 备份任务完成 <<<<<<<<<<",
		zap.String("总耗时", elapsed.String()))
}

func main() {
	fmt.Println("========================================")
	fmt.Println("       MySQL 数据库备份程序启动         ")
	fmt.Println("========================================")

	cro := cron.New(cron.WithSeconds())

	if conf.Back.IsRun == 1 {
		run()
	}

	scheduleId, err := cro.AddFunc(conf.Back.Timer, run)
	if err != nil {
		zap.L().Fatal("定时任务注册失败", zap.Error(err))
	}

	fmt.Printf("定时任务已启动 (ID: %d, 表达式: %s)\n", scheduleId, conf.Back.Timer)
	fmt.Println("发送 SIGHUP 信号可重载配置")
	fmt.Println("按 Ctrl+C 退出")
	zap.L().Info("定时任务已启动", zap.String("表达式", conf.Back.Timer))
	zap.L().Info("发送 SIGHUP 信号可重载配置")
	cro.Start()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	for {
		select {
		case sig := <-sigChan:
			switch sig {
			case syscall.SIGHUP:
				fmt.Println("收到 SIGHUP 信号，正在重载配置...")
				if err := reloadConfig(); err != nil {
					fmt.Printf("配置重载失败: %v\n", err)
				} else {
					fmt.Println("配置重载完成")
				}
			case syscall.SIGINT, syscall.SIGTERM:
				fmt.Println("收到退出信号，正在关闭...")
				zap.L().Info("收到退出信号，正在关闭...")
				cancel()
				cro.Stop()
				releaseLock()
				logger.Sync()
				fmt.Println("程序已安全退出")
				zap.L().Info("程序已安全退出")
				return
			}
		}
	}
}
