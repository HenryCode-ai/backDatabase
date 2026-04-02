# MySQL 数据库备份工具

一款使用 Go 语言开发的高性能 MySQL 数据库备份工具，支持多库备份、表级过滤、热配置重载等功能。

## 功能特性

- **多库备份**：支持在一次运行中备份多个数据库
- **表级控制**：可备份全部表或指定特定表
- **并发备份**：可配置并发数，提升备份速度
- **自动清理**：自动清理旧备份文件
- **ZIP 加密**：支持密码保护的 ZIP 压缩包
- **热重载**：运行时修改配置无需重启程序
- **单实例运行**：防止重复启动

## 环境要求

- Go 1.18+
- MySQL 客户端工具（mysqldump 需添加到系统 PATH）

## 安装使用

```bash
# 克隆项目
git clone <repository-url>
cd BackupDatabase

# 编译
go build -o backup_db.exe ./cmd/server/main.go

# 运行
./backup_db.exe
```

## 配置说明

编辑 `config.yaml` 配置备份参数：

```yaml
# MySQL 连接配置
mysql:
  host: "192.168.1.203"
  port: 3306
  username: "your_username"
  password: "your_password"

# 需要备份的数据库列表
databases:
  - name: "database1"
    tables: "*"                    # 备份全部表
  - name: "database2"
    tables: "table1,table2,table3" # 只备份指定表

# 日志配置
log:
  level: "debug"        # debug, info, warn, error
  filename: "info.log"
  max_size: 10          # MB
  max_age: 30          # 天
  max_backups: 7

# 备份配置
back:
  is_run: 1             # 1: 启动时立即执行，0: 仅定时执行
  back_dir: "D:/back"  # 备份根目录
  zap_dir: "data"       # ZIP 文件存放子目录
  count: 5              # 最大保留备份文件数量
  max_goroutine_count: 200
  timer: "*/20 * * * *" # Cron 表达式（每20秒执行一次）
  password: ""          # ZIP 密码（空则不加密）
```

### 配置项说明

| 分类 | 配置项 | 说明 |
|------|--------|------|
| mysql | host | MySQL 服务器地址 |
| mysql | port | MySQL 端口 |
| mysql | username | 用户名 |
| mysql | password | 密码 |
| databases | name | 数据库名称 |
| databases | tables | `*` 全部表，或 `table1,table2` 指定表 |
| log | level | 日志级别 |
| log | filename | 日志文件名 |
| back | is_run | 是否立即执行（1立即，0仅定时） |
| back | back_dir | 备份根目录 |
| back | count | 最大保留备份数 |
| back | timer | Cron 定时表达式 |
| back | password | ZIP 加密密码（可选） |

## 使用方法

### 启动程序

```bash
./backup_db.exe
```

程序启动后会显示：
```
========================================
       MySQL 数据库备份程序启动         
========================================
1.  配置初始化完成
2.  日志初始化完成
3.  单实例检查通过
4.  备份核心初始化完成
定时任务已启动 (ID: 1, 表达式: */20 * * * *)
发送 SIGHUP 信号可重载配置
按 Ctrl+C 退出
>>>>>>>>>> 备份任务开始 <<<<<<<<<<
```

### 热重载配置

程序运行期间，修改 `config.yaml` 后，发送 SIGHUP 信号即可重载配置：

```bash
# Linux/Mac
kill -HUP $(pgrep -f backup_db)

# Windows（需要外部程序触发）
taskkill /F /IM backup_db.exe
```

### 退出程序

- 按 `Ctrl+C` 或 `Ctrl+Break`
- 或从另一个终端杀死进程

## 输出结构

```
D:/back/
└── data/
    ├── database1-20260401-1712000000.zip
    ├── database1-20260402-1712100000.zip
    └── database2-20260401-1712000001.zip
```

每个数据库独立生成一个带时间戳的 ZIP 文件。

## Cron 表达式示例

| 表达式 | 说明 |
|--------|------|
| `*/20 * * * *` | 每 20 秒执行一次 |
| `0 2 * * *` | 每天凌晨 2 点执行 |
| `0 */6 * * *` | 每 6 小时执行一次 |
| `0 0 * * 0` | 每周日凌晨执行 |

## 常见问题

### 提示 "mysqldump" 命令不存在

确保 mysqldump 已添加到系统 PATH：
- 安装 MySQL 客户端工具
- 将 MySQL bin 目录添加到 PATH 环境变量

### 程序提示已在运行

程序使用锁文件（`.backup.lock`）防止重复运行，如需强制启动：

```bash
# 删除锁文件后重新运行
rm .backup.lock
```

### 备份文件为空

检查 `info.log` 日志文件获取详细错误信息，常见原因：
- 数据库用户名或密码错误
- 数据库权限不足
- 网络连接问题

## 许可证

MIT License