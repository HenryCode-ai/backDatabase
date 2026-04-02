package logger

import (
	cf "BackupDatabase/internal/config"
	"os"

	"github.com/natefinch/lumberjack"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var logger *zap.Logger

func Init() error {
	conf := cf.Get()
	writeSyncer := getLogSyncer(conf.Log.Filename, conf.Log.MaxSize, conf.Log.MaxAge, conf.Log.MaxBackups)
	encode := getEncode()

	var level zapcore.Level
	if err := level.UnmarshalText([]byte(conf.Log.Level)); err != nil {
		level = zapcore.InfoLevel
	}

	var core zapcore.Core
	if conf.Log.Level == "debug" {
		core = zapcore.NewTee(
			zapcore.NewCore(encode, writeSyncer, level),
			zapcore.NewCore(encode, zapcore.Lock(os.Stdout), level),
		)
	} else {
		core = zapcore.NewCore(encode, writeSyncer, level)
	}

	logger = zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))
	zap.ReplaceGlobals(logger)
	return nil
}

func getEncode() zapcore.Encoder {
	config := zapcore.EncoderConfig{
		TimeKey:        "ts",
		LevelKey:       "level",
		NameKey:        "logger",
		CallerKey:      "caller",
		FunctionKey:    zapcore.OmitKey,
		MessageKey:     "msg",
		StacktraceKey:  "stacktrace",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.LowercaseLevelEncoder,
		EncodeTime:     zapcore.TimeEncoderOfLayout("2006-01-02 15:04:05.000"),
		EncodeDuration: zapcore.SecondsDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}
	return zapcore.NewJSONEncoder(config)
}

func getLogSyncer(filename string, maxSize, maxAge, maxBackups int) zapcore.WriteSyncer {
	lumberjackLogger := &lumberjack.Logger{
		Filename:   filename,
		MaxSize:    maxSize,
		MaxAge:     maxAge,
		MaxBackups: maxBackups,
		Compress:   false,
	}
	return zapcore.AddSync(lumberjackLogger)
}

func Sync() {
	if logger != nil {
		logger.Sync()
	}
}
