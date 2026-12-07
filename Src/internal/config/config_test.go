package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFileAndEnv(t *testing.T) {
	dir := t.TempDir()
	body := "# 注释\nQQBOT_APP_ID=app\nQQBOT_APP_SECRET=sec\nQQBOT_DATA_DIR=\n"
	if err := os.WriteFile(filepath.Join(dir, "qqbot.env"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := load(dir, func(key string) string {
		if key == "QQBOT_APP_SECRET" {
			return "from-env"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AppID != "app" || cfg.AppSecret != "from-env" || cfg.DataDir != dir {
		t.Fatalf("%+v", cfg)
	}
}
