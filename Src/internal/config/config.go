// Package config 读取机器人票据和数据库目录.
package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config 是运行 serve 需要的配置.
type Config struct {
	AppID     string
	AppSecret string
	DataDir   string
}

// Load 先读可执行文件旁边的 qqbot.env, 环境变量可以覆盖文件.
func Load() (Config, error) {
	exe, err := os.Executable()
	if err != nil {
		return Config{}, err
	}
	return load(filepath.Dir(exe), os.Getenv)
}

func load(dir string, getenv func(string) string) (Config, error) {
	vals := map[string]string{}
	if text, err := os.ReadFile(filepath.Join(dir, "qqbot.env")); err == nil {
		vals = parseEnv(string(text))
	}
	for _, key := range []string{"QQBOT_APP_ID", "QQBOT_APP_SECRET", "QQBOT_DATA_DIR"} {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			vals[key] = v
		}
	}
	cfg := Config{
		AppID:     vals["QQBOT_APP_ID"],
		AppSecret: vals["QQBOT_APP_SECRET"],
		DataDir:   vals["QQBOT_DATA_DIR"],
	}
	if cfg.DataDir == "" {
		cfg.DataDir = dir
	}
	cfg.DataDir = filepath.Clean(cfg.DataDir)
	if cfg.AppID == "" || cfg.AppSecret == "" {
		return Config{}, fmt.Errorf("缺少 QQBOT_APP_ID 或 QQBOT_APP_SECRET, 可写在 %s", filepath.Join(dir, "qqbot.env"))
	}
	return cfg, nil
}

func parseEnv(text string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		if key != "" {
			out[key] = val
		}
	}
	return out
}
