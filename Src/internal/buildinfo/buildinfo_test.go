package buildinfo

import "testing"

func TestDefaults(t *testing.T) {
	if Version == "" || Commit == "" || Built == "" {
		t.Fatal("版本信息不应为空")
	}
}
