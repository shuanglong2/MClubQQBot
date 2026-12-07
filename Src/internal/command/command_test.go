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
	reply, err = Handle(st, "u1", "/bind 张三 20210001 123456")
	if err != nil || !strings.Contains(reply, "用法") {
		t.Fatalf("short qq %s", reply)
	}
	reply, err = Handle(st, "u1", "/bind 张三 2021ab 10000001")
	if err != nil || !strings.Contains(reply, "用法") {
		t.Fatalf("letter id %s", reply)
	}
	reply, err = Handle(st, "u1", "/bind 张三 20210001 10000001")
	if err != nil || reply != "已绑定 张三, 学号 20210001, QQ 10000001." {
		t.Fatalf("bind %s %v", reply, err)
	}
	reply, err = Handle(st, "u1", "/check")
	if err != nil || reply != "没有未完成的申请." {
		t.Fatalf("empty %s", reply)
	}
	reply, err = Handle(st, "u1", "/apply 屏幕不亮")
	if err != nil || reply != "添加成功." {
		t.Fatalf("apply %s %v", reply, err)
	}
	id := jobID(t, st, "u1")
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
	if _, err := Handle(st, "u1", "/bind 张三 20210001 10000001"); err != nil {
		t.Fatal(err)
	}
	if _, err := Handle(st, "u1", "/apply 屏幕不亮"); err != nil {
		t.Fatal(err)
	}
	if _, err := Handle(st, "u1", "/apply 键盘失灵"); err != nil {
		t.Fatal(err)
	}
	id := jobID(t, st, "u1")
	if err := st.SetTaken(id, "李四"); err != nil {
		t.Fatal(err)
	}
	reply, err := Handle(st, "u1", "/check")
	if err != nil || !strings.Contains(reply, "进行中") || !strings.Contains(reply, "接取人: 李四") || !strings.Contains(reply, "未接取") {
		t.Fatalf("check %s %v", reply, err)
	}
	parts := strings.Split(reply, checkRule)
	if len(parts) != 4 {
		t.Fatalf("rules %d\n%s", len(parts), reply)
	}
}

func TestSelfTest(t *testing.T) {
	if err := SelfTest(); err != nil {
		t.Fatal(err)
	}
}

func jobID(t *testing.T, st *store.Store, openid string) string {
	t.Helper()
	jobs, err := st.OpenJobs(openid)
	if err != nil || len(jobs) == 0 {
		t.Fatalf("jobs %v %v", jobs, err)
	}
	return jobs[0].UUID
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
