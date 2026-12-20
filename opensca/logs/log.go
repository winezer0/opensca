package logs

import (
	"fmt"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"runtime/debug"
	"sync"
)

type LogConfig struct {
	Trace bool `json:"trace"`
	Debug bool `json:"debug"`
	Info  bool `json:"info"`
	Warn  bool `json:"warn"`
	Error bool `json:"error"`
}

type Level int8

const (
	TRACE Level = iota
	DEBUG
	INFO
	WARN
	ERROR
)

var (
	prefix = map[Level]string{
		TRACE: "[TRACE] ",
		DEBUG: "[DEBUG] ",
		INFO:  "[INFO] ",
		WARN:  "[WARN] ",
		ERROR: "[ERROR] ",
	}
	config = LogConfig{
		Trace: false,
		Debug: true,
		Info:  true,
		Warn:  true,
		Error: true,
	}
)

func init() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lshortfile)
}

var configMu sync.RWMutex
var outMu sync.RWMutex

func SetLogConfig(fn func(n *LogConfig)) {
	configMu.Lock()
	defer configMu.Unlock()
	if fn != nil {
		fn(&config)
	}
}

var LogFilePath string

func CreateLog(logPath string) {

	if logPath == "" {
		Debug("create default log")
		createDefaultLog()
		return
	}

	os.MkdirAll(filepath.Dir(logPath), 0777)
	if f, err := os.Create(logPath); err != nil {
		Warnf("create log %s err: %s, create default log", logPath, err)
		createDefaultLog()
	} else {
		Debugf("log file: %s", logPath)
		LogFilePath = logPath
		log.SetOutput(f)
	}

}

func createDefaultLog() {

	const logname = "opensca.log"
	defaultLogPaths := []string{}

	// 在工作目录生成日志
	if p, err := os.Getwd(); err == nil {
		defaultLogPaths = append(defaultLogPaths, filepath.Join(p, logname))
	}

	// 在cli目录生成日志
	if execfile, err := os.Executable(); err == nil {
		defaultLogPaths = append(defaultLogPaths, filepath.Join(filepath.Dir(execfile), logname))
	}

	// 在用户目录生成日志
	if user, err := user.Current(); err == nil {
		defaultLogPaths = append(defaultLogPaths, filepath.Join(user.HomeDir, logname))
	}

	for _, p := range defaultLogPaths {
		f, err := os.Create(p)
		if err != nil {
			Warnf("create log %s err: %s", p, err)
		} else {
			Debugf("log file: %s", p)
			log.SetOutput(f)
			LogFilePath = p
			break
		}
	}

}

// RegisterOut 注册日志输出格式
func RegisterOut(outFunc func(level Level, format string, v ...any)) {
	outMu.Lock()
	defer outMu.Unlock()
	if outFunc != nil {
		out = outFunc
	}
}

func emit(level Level, format string, v ...any) {
	outMu.RLock()
	sink := out
	outMu.RUnlock()
	sink(level, format, v...)
}

var out = func(level Level, format string, v ...any) {
	configMu.RLock()
	defer configMu.RUnlock()
	if (level == TRACE && !config.Trace) ||
		(level == DEBUG && !config.Debug) ||
		(level == INFO && !config.Info) ||
		(level == WARN && !config.Warn) ||
		(level == ERROR && !config.Error) {
		return
	}

	if format == "" {
		log.Output(3, prefix[level]+fmt.Sprint(v...))
	} else {
		log.Output(3, prefix[level]+fmt.Sprintf(format, v...))
	}
}

func Trace(v ...any) {
	emit(TRACE, "%s", fmt.Sprint(v...))
}

func Tracef(format string, v ...any) {
	emit(TRACE, format, v...)
}

func Debug(v ...any) {
	emit(DEBUG, "%s", fmt.Sprint(v...))
}

func Debugf(format string, v ...any) {
	emit(DEBUG, format, v...)
}

func Info(v ...any) {
	emit(INFO, "%s", fmt.Sprint(v...))
}

func Infof(format string, v ...any) {
	emit(INFO, format, v...)
}

func Warn(v ...any) {
	emit(WARN, "%s", fmt.Sprint(v...))
}

func Warnf(format string, v ...any) {
	emit(WARN, format, v...)
}

func Error(v ...any) {
	emit(ERROR, "%s", fmt.Sprint(v...))
	emit(ERROR, "%s", string(debug.Stack()))
}

func Errorf(format string, v ...any) {
	emit(ERROR, format, v...)
	emit(ERROR, "%s", string(debug.Stack()))
}

func Recover() {
	if err := recover(); err != nil {
		log.Output(5, prefix[ERROR]+fmt.Sprint(err))
		log.Output(5, prefix[ERROR]+string(debug.Stack()))
	}
}
