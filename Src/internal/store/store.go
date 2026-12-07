// Package store 把访客绑定和维修申请放在程序目录的三个 SQLite 文件里.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const (
	// ArchiveDeleted 是访客取消的申请.
	ArchiveDeleted = 0
	// ArchiveDone 是访客确认完成的申请.
	ArchiveDone = 1
)

var (
	// ErrNotBound 表示这个账号还没有绑定.
	ErrNotBound = errors.New("not bound")
	// ErrBanned 表示 Enable 为不可用.
	ErrBanned = errors.New("banned")
	// ErrNotFound 表示进行中的申请里没有这个编号.
	ErrNotFound = errors.New("not found")
	// ErrNotOwner 表示编号不属于这个账号.
	ErrNotOwner = errors.New("not owner")
	// ErrClosed 表示编号已经进了归档.
	ErrClosed = errors.New("closed")
)

// User 是 Users.db 里的一行.
type User struct {
	QQID   string
	NNUID  string
	Name   string
	Enable bool
	Total  int
	Durs   int
}

// Job 是 Jobs.db 里的一行.
type Job struct {
	UUID   string
	QQID   string
	NNUID  string
	Name   string
	Data   string
	Member string
	Taken  bool
}

// Store 同时打开三份库, 写入用同一个连接上的事务.
type Store struct {
	db *sql.DB
}

// Open 在 dir 下创建或打开 Users.db, Jobs.db, Archive.db.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	users := filepath.Join(dir, "Users.db")
	db, err := sql.Open("sqlite", sqliteDSN(users))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.attach(dir); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) attach(dir string) error {
	jobs := filepath.Join(dir, "Jobs.db")
	archive := filepath.Join(dir, "Archive.db")
	if _, err := s.db.Exec(`ATTACH DATABASE ? AS jobsdb`, jobs); err != nil {
		return fmt.Errorf("attach jobs: %w", err)
	}
	if _, err := s.db.Exec(`ATTACH DATABASE ? AS archivedb`, archive); err != nil {
		return fmt.Errorf("attach archive: %w", err)
	}
	return nil
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
  QQID TEXT PRIMARY KEY,
  NNUID TEXT NOT NULL,
  Name TEXT NOT NULL,
  Enable INTEGER NOT NULL DEFAULT 1,
  Total INTEGER NOT NULL DEFAULT 0,
  Durs INTEGER NOT NULL DEFAULT 0
)`,
		`CREATE TABLE IF NOT EXISTS jobsdb.jobs (
  UUID TEXT PRIMARY KEY,
  QQID TEXT NOT NULL,
  NNUID TEXT NOT NULL,
  Name TEXT NOT NULL,
  Data TEXT NOT NULL,
  Member TEXT NOT NULL DEFAULT '',
  Taken INTEGER NOT NULL DEFAULT 0
)`,
		`CREATE INDEX IF NOT EXISTS jobsdb.jobs_qqid ON jobsdb.jobs (QQID)`,
		`CREATE TABLE IF NOT EXISTS archivedb.archive (
  UUID TEXT PRIMARY KEY,
  QQID TEXT NOT NULL,
  NNUID TEXT NOT NULL,
  Name TEXT NOT NULL,
  Data TEXT NOT NULL,
  Member TEXT NOT NULL DEFAULT '',
  Type INTEGER NOT NULL
)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// DB 返回底层连接. 测试用来模拟网站写入 Taken 和 Member.
func (s *Store) DB() *sql.DB {
	return s.db
}

// Bind 写入或更新姓名和学号. 已停用的账号不能改.
func (s *Store) Bind(qqid, name, nnuid string) (created bool, err error) {
	var enable int
	err = s.db.QueryRow(`SELECT Enable FROM users WHERE QQID = ?`, qqid).Scan(&enable)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = s.db.Exec(`INSERT INTO users (QQID, NNUID, Name, Enable, Total, Durs) VALUES (?, ?, ?, 1, 0, 0)`, qqid, nnuid, name)
		return true, err
	}
	if err != nil {
		return false, err
	}
	if enable == 0 {
		return false, ErrBanned
	}
	_, err = s.db.Exec(`UPDATE users SET NNUID = ?, Name = ? WHERE QQID = ?`, nnuid, name, qqid)
	return false, err
}

// User 读取绑定. 没有记录时返回 ErrNotBound.
func (s *Store) User(qqid string) (User, error) {
	var u User
	var enable int
	err := s.db.QueryRow(`SELECT QQID, NNUID, Name, Enable, Total, Durs FROM users WHERE QQID = ?`, qqid).
		Scan(&u.QQID, &u.NNUID, &u.Name, &enable, &u.Total, &u.Durs)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotBound
	}
	if err != nil {
		return User{}, err
	}
	u.Enable = enable != 0
	return u, nil
}

// Apply 新增一条未接取的申请, 并增加总任务数和未完成数.
func (s *Store) Apply(qqid, id, data string) error {
	u, err := s.User(qqid)
	if err != nil {
		return err
	}
	if !u.Enable {
		return ErrBanned
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`INSERT INTO jobsdb.jobs (UUID, QQID, NNUID, Name, Data, Member, Taken) VALUES (?, ?, ?, ?, ?, '', 0)`,
		id, u.QQID, u.NNUID, u.Name, data); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE users SET Total = Total + 1, Durs = Durs + 1 WHERE QQID = ?`, u.QQID); err != nil {
		return err
	}
	return tx.Commit()
}

// OpenJobs 返回这个账号还未归档的申请, 后提交的在前.
func (s *Store) OpenJobs(qqid string) ([]Job, error) {
	u, err := s.User(qqid)
	if err != nil {
		return nil, err
	}
	if !u.Enable {
		return nil, ErrBanned
	}
	rows, err := s.db.Query(`SELECT UUID, QQID, NNUID, Name, Data, Member, Taken FROM jobsdb.jobs WHERE QQID = ? ORDER BY rowid DESC`, qqid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Job
	for rows.Next() {
		var job Job
		var taken int
		if err := rows.Scan(&job.UUID, &job.QQID, &job.NNUID, &job.Name, &job.Data, &job.Member, &taken); err != nil {
			return nil, err
		}
		job.Taken = taken != 0
		out = append(out, job)
	}
	return out, rows.Err()
}

// CloseJob 把进行中的申请移到归档. typ 用 ArchiveDone 或 ArchiveDeleted.
func (s *Store) CloseJob(qqid, id string, typ int) error {
	u, err := s.User(qqid)
	if err != nil {
		return err
	}
	if !u.Enable {
		return ErrBanned
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var job Job
	err = tx.QueryRow(`SELECT UUID, QQID, NNUID, Name, Data, Member FROM jobsdb.jobs WHERE UUID = ?`, id).
		Scan(&job.UUID, &job.QQID, &job.NNUID, &job.Name, &job.Data, &job.Member)
	if errors.Is(err, sql.ErrNoRows) {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM archivedb.archive WHERE UUID = ?`, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrClosed
		}
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if job.QQID != qqid {
		return ErrNotOwner
	}
	if _, err := tx.Exec(`INSERT INTO archivedb.archive (UUID, QQID, NNUID, Name, Data, Member, Type) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		job.UUID, job.QQID, job.NNUID, job.Name, job.Data, job.Member, typ); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM jobsdb.jobs WHERE UUID = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE users SET Durs = Durs - 1 WHERE QQID = ? AND Durs > 0`, qqid); err != nil {
		return err
	}
	return tx.Commit()
}

func sqliteDSN(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	slash := filepath.ToSlash(abs)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{
		Scheme:   "file",
		Path:     slash,
		RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
	}).String()
}
