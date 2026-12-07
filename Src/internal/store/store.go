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
	// ErrQQUsed 表示这个 QQ 号已经绑在别的 openid 上.
	ErrQQUsed = errors.New("qq used")
)

// User 是 Users.db 里的一行.
type User struct {
	QQID   int64
	NNUID  string
	Name   string
	OpenID string
	Enable bool
	Total  int
	Durs   int
}

// Job 是 Jobs.db 里的一行.
type Job struct {
	UUID   string
	QQID   int64
	NNUID  string
	Name   string
	Data   string
	Member string
	Taken  bool
}

// Store 打开 Users.db, Jobs.db 和 Archive.db.
type Store struct {
	users   *sql.DB
	jobs    *sql.DB
	archive *sql.DB
}

// Open 在 dir 下创建或打开三份库.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	users, err := openDB(filepath.Join(dir, "Users.db"), `CREATE TABLE IF NOT EXISTS users (
  QQID INTEGER PRIMARY KEY,
  NNUID TEXT NOT NULL,
  Name TEXT NOT NULL,
  OpenID TEXT NOT NULL UNIQUE,
  Enable INTEGER NOT NULL DEFAULT 1,
  Total INTEGER NOT NULL DEFAULT 0,
  Durs INTEGER NOT NULL DEFAULT 0
)`)
	if err != nil {
		return nil, err
	}
	if err := requireInteger(users, "users", "QQID"); err != nil {
		_ = users.Close()
		return nil, err
	}
	jobs, err := openDB(filepath.Join(dir, "Jobs.db"), `CREATE TABLE IF NOT EXISTS jobs (
  UUID TEXT PRIMARY KEY,
  QQID INTEGER NOT NULL,
  NNUID TEXT NOT NULL,
  Name TEXT NOT NULL,
  Data TEXT NOT NULL,
  Member TEXT NOT NULL DEFAULT '',
  Taken INTEGER NOT NULL DEFAULT 0
)`)
	if err != nil {
		_ = users.Close()
		return nil, err
	}
	if err := requireInteger(jobs, "jobs", "QQID"); err != nil {
		_ = jobs.Close()
		_ = users.Close()
		return nil, err
	}
	if _, err := jobs.Exec(`CREATE INDEX IF NOT EXISTS jobs_qqid ON jobs (QQID)`); err != nil {
		_ = jobs.Close()
		_ = users.Close()
		return nil, err
	}
	archive, err := openDB(filepath.Join(dir, "Archive.db"), `CREATE TABLE IF NOT EXISTS archive (
  UUID TEXT PRIMARY KEY,
  QQID INTEGER NOT NULL,
  NNUID TEXT NOT NULL,
  Name TEXT NOT NULL,
  Data TEXT NOT NULL,
  Member TEXT NOT NULL DEFAULT '',
  Type INTEGER NOT NULL
)`)
	if err != nil {
		_ = jobs.Close()
		_ = users.Close()
		return nil, err
	}
	if err := requireInteger(archive, "archive", "QQID"); err != nil {
		_ = archive.Close()
		_ = jobs.Close()
		_ = users.Close()
		return nil, err
	}
	return &Store{users: users, jobs: jobs, archive: archive}, nil
}

func openDB(path, ddl string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", sqliteDSN(path))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(ddl); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func (s *Store) Close() error {
	return errors.Join(s.users.Close(), s.jobs.Close(), s.archive.Close())
}

// Bind 把 openid 和访客填写的 QQ 号绑在一起, 并写入姓名和学号. 已停用的账号不能改.
// 同一个 openid 再次绑定时可以更换 QQ 号, 未完成申请的 QQID 跟着改. 已归档的不改.
func (s *Store) Bind(openid string, qqid int64, name, nnuid string) (created bool, err error) {
	var oldQQ int64
	var enable int
	err = s.users.QueryRow(`SELECT QQID, Enable FROM users WHERE OpenID = ?`, openid).Scan(&oldQQ, &enable)
	if errors.Is(err, sql.ErrNoRows) {
		if err := s.qqFree(qqid); err != nil {
			return false, err
		}
		_, err = s.users.Exec(`INSERT INTO users (QQID, NNUID, Name, OpenID, Enable, Total, Durs) VALUES (?, ?, ?, ?, 1, 0, 0)`, qqid, nnuid, name, openid)
		return true, err
	}
	if err != nil {
		return false, err
	}
	if enable == 0 {
		return false, ErrBanned
	}
	if oldQQ != qqid {
		if err := s.qqFree(qqid); err != nil {
			return false, err
		}
		if _, err := s.jobs.Exec(`UPDATE jobs SET QQID = ? WHERE QQID = ?`, qqid, oldQQ); err != nil {
			return false, err
		}
		_, err = s.users.Exec(`UPDATE users SET QQID = ?, NNUID = ?, Name = ? WHERE OpenID = ?`, qqid, nnuid, name, openid)
		return false, err
	}
	_, err = s.users.Exec(`UPDATE users SET NNUID = ?, Name = ? WHERE OpenID = ?`, nnuid, name, openid)
	return false, err
}

func (s *Store) qqFree(qqid int64) error {
	var n int
	if err := s.users.QueryRow(`SELECT COUNT(*) FROM users WHERE QQID = ?`, qqid).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrQQUsed
	}
	return nil
}

// User 按平台 openid 读取绑定. 没有记录时返回 ErrNotBound.
func (s *Store) User(openid string) (User, error) {
	var u User
	var enable int
	err := s.users.QueryRow(`SELECT QQID, NNUID, Name, OpenID, Enable, Total, Durs FROM users WHERE OpenID = ?`, openid).
		Scan(&u.QQID, &u.NNUID, &u.Name, &u.OpenID, &enable, &u.Total, &u.Durs)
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
func (s *Store) Apply(openid, id, data string) error {
	u, err := s.User(openid)
	if err != nil {
		return err
	}
	if !u.Enable {
		return ErrBanned
	}
	if _, err := s.jobs.Exec(`INSERT INTO jobs (UUID, QQID, NNUID, Name, Data, Member, Taken) VALUES (?, ?, ?, ?, ?, '', 0)`,
		id, u.QQID, u.NNUID, u.Name, data); err != nil {
		return err
	}
	_, err = s.users.Exec(`UPDATE users SET Total = Total + 1, Durs = Durs + 1 WHERE QQID = ?`, u.QQID)
	return err
}

// OpenJobs 返回这个账号还未归档的申请, 后提交的在前.
func (s *Store) OpenJobs(openid string) ([]Job, error) {
	u, err := s.User(openid)
	if err != nil {
		return nil, err
	}
	if !u.Enable {
		return nil, ErrBanned
	}
	rows, err := s.jobs.Query(`SELECT UUID, QQID, NNUID, Name, Data, Member, Taken FROM jobs WHERE QQID = ? ORDER BY rowid DESC`, u.QQID)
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
// 只有申请上的 QQ 号等于这个 openid 当前绑定的 QQ 号时才能操作.
func (s *Store) CloseJob(openid, id string, typ int) error {
	u, err := s.User(openid)
	if err != nil {
		return err
	}
	if !u.Enable {
		return ErrBanned
	}
	var job Job
	err = s.jobs.QueryRow(`SELECT UUID, QQID, NNUID, Name, Data, Member FROM jobs WHERE UUID = ?`, id).
		Scan(&job.UUID, &job.QQID, &job.NNUID, &job.Name, &job.Data, &job.Member)
	if errors.Is(err, sql.ErrNoRows) {
		var n int
		if err := s.archive.QueryRow(`SELECT COUNT(*) FROM archive WHERE UUID = ?`, id).Scan(&n); err != nil {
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
	if job.QQID != u.QQID {
		return ErrNotOwner
	}
	if _, err := s.archive.Exec(`INSERT INTO archive (UUID, QQID, NNUID, Name, Data, Member, Type) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		job.UUID, job.QQID, job.NNUID, job.Name, job.Data, job.Member, typ); err != nil {
		return err
	}
	if _, err := s.jobs.Exec(`DELETE FROM jobs WHERE UUID = ?`, id); err != nil {
		return err
	}
	_, err = s.users.Exec(`UPDATE users SET Durs = Durs - 1 WHERE QQID = ? AND Durs > 0`, u.QQID)
	return err
}

// SetTaken 把申请标成已接取. 正式接取由网站写 Jobs.db, 这里给测试用.
func (s *Store) SetTaken(uuid, member string) error {
	_, err := s.jobs.Exec(`UPDATE jobs SET Taken = 1, Member = ? WHERE UUID = ?`, member, uuid)
	return err
}

func requireInteger(db *sql.DB, table, column string) error {
	rows, err := db.Query(`SELECT name, type FROM pragma_table_info('` + table + `')`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			return err
		}
		if name == column {
			if !strings.EqualFold(typ, "INTEGER") {
				return fmt.Errorf("%s.%s 不是整数, 请删除旧的 Users.db, Jobs.db 和 Archive.db 后再启动", table, column)
			}
			return rows.Err()
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return fmt.Errorf("%s 缺少 %s", table, column)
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
