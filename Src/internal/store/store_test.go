package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestVisitorFlow(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for _, name := range []string{"Users.db", "Jobs.db", "Archive.db"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := s.User("u1"); !errors.Is(err, ErrNotBound) {
		t.Fatalf("未绑定: %v", err)
	}
	created, err := s.Bind("u1", "张三", "20210001")
	if err != nil || !created {
		t.Fatalf("bind created=%v err=%v", created, err)
	}
	created, err = s.Bind("u1", "张三丰", "20210009")
	if err != nil || created {
		t.Fatalf("rebind created=%v err=%v", created, err)
	}
	u, err := s.User("u1")
	if err != nil {
		t.Fatal(err)
	}
	if !u.Enable || u.Name != "张三丰" || u.NNUID != "20210009" || u.Total != 0 || u.Durs != 0 {
		t.Fatalf("user %+v", u)
	}

	if err := s.Apply("missing", "11111111-1111-4111-8111-111111111111", "x"); !errors.Is(err, ErrNotBound) {
		t.Fatalf("apply unbound: %v", err)
	}
	id := "11111111-1111-4111-8111-111111111111"
	if err := s.Apply("u1", id, "屏幕不亮"); err != nil {
		t.Fatal(err)
	}
	u, err = s.User("u1")
	if err != nil {
		t.Fatal(err)
	}
	if u.Total != 1 || u.Durs != 1 {
		t.Fatalf("counts %+v", u)
	}
	jobs, err := s.OpenJobs("u1")
	if err != nil || len(jobs) != 1 || jobs[0].Taken || jobs[0].Data != "屏幕不亮" {
		t.Fatalf("jobs %+v err %v", jobs, err)
	}
	if _, err := s.db.Exec(`UPDATE jobsdb.jobs SET Taken = 1, Member = ? WHERE UUID = ?`, "李四", id); err != nil {
		t.Fatal(err)
	}
	jobs, err = s.OpenJobs("u1")
	if err != nil || !jobs[0].Taken || jobs[0].Member != "李四" {
		t.Fatalf("taken %+v err %v", jobs, err)
	}

	if _, err := s.Bind("u2", "王五", "20210002"); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseJob("u2", id, ArchiveDone); !errors.Is(err, ErrNotOwner) {
		t.Fatalf("owner: %v", err)
	}
	if err := s.CloseJob("u1", id, ArchiveDone); err != nil {
		t.Fatal(err)
	}
	u, err = s.User("u1")
	if err != nil {
		t.Fatal(err)
	}
	if u.Total != 1 || u.Durs != 0 {
		t.Fatalf("after done %+v", u)
	}
	jobs, err = s.OpenJobs("u1")
	if err != nil || len(jobs) != 0 {
		t.Fatalf("left %+v %v", jobs, err)
	}
	if err := s.CloseJob("u1", id, ArchiveDeleted); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed: %v", err)
	}

	id2 := "22222222-2222-4222-8222-222222222222"
	if err := s.Apply("u1", id2, "键盘失灵"); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseJob("u1", id2, ArchiveDeleted); err != nil {
		t.Fatal(err)
	}
	var typ int
	if err := s.db.QueryRow(`SELECT Type FROM archivedb.archive WHERE UUID = ?`, id2).Scan(&typ); err != nil {
		t.Fatal(err)
	}
	if typ != ArchiveDeleted {
		t.Fatalf("type %d", typ)
	}

	if _, err := s.db.Exec(`UPDATE users SET Enable = 0 WHERE QQID = ?`, "u1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Bind("u1", "张三", "20210001"); !errors.Is(err, ErrBanned) {
		t.Fatalf("banned bind: %v", err)
	}
	if _, err := s.OpenJobs("u1"); !errors.Is(err, ErrBanned) {
		t.Fatalf("banned list: %v", err)
	}
}
