package config

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"

	"github.com/titanous/json5"

	"github.com/winezer0/opensca/v3/internal/versionaudit"
	"github.com/winezer0/opensca/v3/opensca/common"
	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/sca/java"
	"github.com/winezer0/opensca/v3/opensca/settings"
)

type Config struct {
	VersionAudit versionaudit.Settings `json:"version_audit"`
	BaseConfig
	Offline          bool                `json:"offline"`
	InputType        string              `json:"input_type"`
	CacheDir         string              `json:"cache_dir"`
	Java             java.Config         `json:"java"`
	DependenciesOnly bool                `json:"deps_only"`
	Optional         OptionalConfig      `json:"optional"`
	Repo             common.Repositories `json:"repo"`
	Origin           OriginConfig        `json:"origin"`
}

type BaseConfig struct {
	Path    string `json:"path"`
	Output  string `json:"out"`
	LogFile string `json:"log"`
}

type OriginConfig struct {
	Url    string    `json:"url"`
	Token  string    `json:"token"`
	Proj   *string   `json:"proj"`
	Json   string    `json:"json"`
	Mysql  SqlOrigin `json:"mysql"`
	Sqlite SqlOrigin `json:"sqlite"`
}

type OptionalConfig struct {
	UI          bool `json:"ui"`
	Dedup       bool `json:"dedup"`
	DirOnly     bool `json:"dir"`
	VulnOnly    bool `json:"vuln"`
	SaveDev     bool `json:"dev"`
	ProgressBar bool `json:"progress"`
	common.ExecutionOptions
	Ignore []string `json:"ignore"`
}

// UnmarshalJSON rejects unknown execution options instead of silently enabling
// the default auto policy when an obsolete build-control key is supplied.
func (o *OptionalConfig) UnmarshalJSON(data []byte) error {
	type plain OptionalConfig
	next := plain(*o)
	var fields map[string]json.RawMessage
	if err := json5.Unmarshal(data, &fields); err != nil {
		return err
	}
	normalized, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(normalized))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&next); err != nil {
		return err
	}
	*o = OptionalConfig(next)
	return nil
}

type SqlOrigin struct {
	Dsn   string `json:"dsn"`
	Table string `json:"table"`
}

var _config *Config = &Config{}

func Conf() *Config {
	return _config
}

// WriteConfig 写入配置
func WriteConfig(write func(config *Config)) {
	if write != nil {
		write(_config)
	}
}

// loadDefaultConfig 加载默认配置 返回使用的配置文件
func loadDefaultConfig() (string, error) {

	var defaultConfigPaths []string

	// 读取工作目录的 config.json
	if p, err := os.Getwd(); err == nil {
		defaultConfigPaths = append(defaultConfigPaths, filepath.Join(p, "config.json"))
	}

	// 读取用户目录下的 opensca_config.json
	if currenUser, err := user.Current(); err == nil {
		defaultConfigPaths = append(defaultConfigPaths, filepath.Join(currenUser.HomeDir, "opensca_config.json"))
	}

	// 读取 opensca-cli 所在目录下的 config.json
	if p, err := os.Executable(); err == nil {
		defaultConfigPaths = append(defaultConfigPaths, filepath.Join(filepath.Dir(p), "config.json"))
	}

	for _, path := range defaultConfigPaths {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return path, fmt.Errorf(readConfigError, err)
		}
		return path, decodeConfig(data)
	}

	return "", nil
}

const readConfigError = "read configuration: %w"
const parseConfigError = "parse configuration: %w"

// LoadConfig loads JSON5 atomically and returns its path and validation error.
// Invalid input never partially updates the process's CLI configuration.
func LoadConfig(filepath string) (string, error) {

	if filepath == "" {
		logs.Debug("use default config")
		return loadDefaultConfig()
	}

	if _, err := os.Stat(filepath); os.IsNotExist(err) {
		logs.Debugf("%s not exist, create default config file", filepath)
		if err := CreateConfigFile(filepath); err != nil {
			return filepath, err
		}
	}

	data, err := os.ReadFile(filepath)
	if err != nil {
		return filepath, fmt.Errorf(readConfigError, err)
	}
	return filepath, decodeConfig(data)
}

func decodeConfig(data []byte) error {
	base, err := json.Marshal(_config)
	if err != nil {
		return err
	}
	var next Config
	if err := json.Unmarshal(base, &next); err != nil {
		return err
	}
	if err := json5.Unmarshal(data, &next); err != nil {
		return fmt.Errorf(parseConfigError, err)
	}
	_, closeResources, err := settings.Assemble(context.Background(), next.ScanConfig())
	if err != nil {
		return err
	}
	closeResources()
	*_config = next
	return nil
}

var defalutConfigJson []byte

func RegisterDefaultConfig(data []byte) error {
	defalutConfigJson = data
	return decodeConfig(data)
}

// CreateConfigFile 生成配置文件
func CreateConfigFile(filepath string) error {
	return os.WriteFile(filepath, defalutConfigJson, 0600)
}

// ScanConfig converts file and CLI options into the shared scan configuration.
func (c Config) ScanConfig() settings.Config {
	return settings.Config{Offline: c.Offline, CacheDir: c.CacheDir, Java: c.Java, Optional: c.Optional.ExecutionOptions, Repo: c.Repo, VersionAudit: c.VersionAudit}
}
