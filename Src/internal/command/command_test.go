package command

import (
	"strings"
	"testing"

	"github.com/shuanglong2/MClubQQBot/Src/internal/store"
)

func TestHandle(t *testing.T) {
	st := open(t)
	reply, err := Handle(st, "u1", "  你好  ")
	if err != nil || !strings.Contains(reply, "/help") {
		t.Fatalf("%s %v", reply, err)
	}
	reply, err = Handle(st, "u1", "/help")
	if err != nil || !strings.Contains(reply, "/apply") {
		t.Fatalf("help %s", reply)
	}
	reply, err = Handle(st, "u1", "/bind 张三")
	if err != nil || !strings.Contains(reply, "用法") {
		t.Fatalf("bind usage %s", reply)
	}
	reply, err = Handle(st, "u1", "/bind 张三 12")
	if err != nil || !strings.Contains(reply, "用法") {
		t.Fatalf("short id %s", reply)
	}
	reply, err = Handle(st, "u1", "/bind 张三 20210001")
	if err != nil || reply != "已绑定 张三, 学号 20210001." {
		t.Fatalf("bind %s %v", reply, err)
	}
	reply, err = Handle(st, "u1", "/check")
	if err != nil || reply != "没有未完成的申请." {
		t.Fatalf("empty %s", reply)
	}
	reply, err = Handle(st, "u1", "/apply 屏幕不亮")
	if err != nil || !strings.Contains(reply, "未接取") {
		t.Fatalf("apply %s %v", reply, err)
	}
	id := idFromReply(reply)
	reply, err = Handle(st, "u1", "/done not-a-uuid")
	if err != nil || !strings.Contains(reply, "用法") {
		t.Fatalf("bad uuid %s", reply)
	}
	reply, err = Handle(st, "u1", "/done "+id)
	if err != nil || !strings.Contains(reply, "已标记完成") {
		t.Fatalf("done %s %v", reply, err)
	}
	reply, err = Handle(st, "u1", "/delete "+id)
	if err != nil || !strings.Contains(reply, "已经结束") {
		t.Fatalf("again %s", reply)
	}
}

func TestCheckTaken(t *testing.T) {
	st := open(t)
	if _, err := Handle(st, "u1", "/bind 张三 20210001"); err != nil {
		t.Fatal(err)
	}
	reply, err := Handle(st, "u1", "/apply 屏幕不亮")
	if err != nil {
		t.Fatal(err)
	}
	id := idFromReply(reply)
	if _, err := st.DB().Exec(`UPDATE jobsdb.jobs SET Taken = 1, Member = ? WHERE UUID = ?`, "李四", id); err != nil {
		t.Fatal(err)
	}
	reply, err = Handle(st, "u1", "/check")
	if err != nil || !strings.Contains(reply, "进行中") || !strings.Contains(reply, "接取人: 李四") {
		t.Fatalf("check %s %v", reply, err)
	}
}

func TestSelfTest(t *testing.T) {
	if err := SelfTest(); err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}
