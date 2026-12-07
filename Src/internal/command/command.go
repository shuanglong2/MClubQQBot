// Package command 处理访客在群里发出的斜杠命令.
package command

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/shuanglong2/MClubQQBot/Src/internal/store"
)

const helpText = `维修服务

先绑定姓名, 学号和 QQ 号, 再提交申请. 社团成员在网站上接取, 这里只管理你自己的申请.

/help
  查看命令和流程
/bind 姓名 学号 QQ号
  绑定当前账号. 学号是 6 到 15 位数字, QQ 号是 7 到 15 位数字
/apply 故障描述
  提交申请
/check
  查看未完成的申请, 编号在查询结果里
/done 编号
  确认自己的申请已完成
/delete 编号
  取消自己的申请

流程: 绑定, 申请, 等待接取, 维修完成后 /done. 还未完成时也可以 /delete 取消.`

const checkRule = "────────"

// Handle 根据发言返回要回复的文本. openid 是平台下发的用户标识, 不是 QQ 号.
// 数据库出错时 reply 仍可发给用户, err 供日志使用.
func Handle(st *store.Store, openid, text string) (string, error) {
	cmd, rest := split(text)
	switch cmd {
	case "":
		return "发送 /help 查看用法.", nil
	case "help":
		return helpText, nil
	case "bind":
		return bind(st, openid, rest)
	case "apply":
		return apply(st, openid, rest)
	case "check":
		return check(st, openid)
	case "done":
		return closeJob(st, openid, rest, store.ArchiveDone, "已标记完成")
	case "delete":
		return closeJob(st, openid, rest, store.ArchiveDeleted, "已取消")
	default:
		return "没有这个命令. 发送 /help 查看用法.", nil
	}
}

// SelfTest 在临时目录跑一遍访客流程, 供下载下来的程序自检.
func SelfTest() error {
	dir, err := os.MkdirTemp("", "qqbot-selftest-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	st, err := store.Open(dir)
	if err != nil {
		return err
	}
	defer st.Close()
	const openid = "selftest-user"
	reply, err := Handle(st, openid, "/apply 屏幕不亮")
	if err != nil || !strings.Contains(reply, "请先使用 /bind") {
		return fmt.Errorf("未绑定申请: %s %v", reply, err)
	}
	reply, err = Handle(st, openid, "/bind 张三 20210001 10000001")
	if err != nil || !strings.Contains(reply, "已绑定") {
		return fmt.Errorf("绑定: %s %v", reply, err)
	}
	reply, err = Handle(st, openid, "/apply 屏幕不亮")
	if err != nil || reply != "添加成功." {
		return fmt.Errorf("申请: %s %v", reply, err)
	}
	id, err := latestID(st, openid)
	if err != nil {
		return err
	}
	reply, err = Handle(st, openid, "/check")
	if err != nil || !strings.Contains(reply, "未接取") || !strings.Contains(reply, id) || !strings.Contains(reply, checkRule) {
		return fmt.Errorf("查询: %s %v", reply, err)
	}
	reply, err = Handle(st, "other", "/done "+id)
	if err != nil || !strings.Contains(reply, "请先使用 /bind") {
		return fmt.Errorf("他人未绑定: %s %v", reply, err)
	}
	if _, err := Handle(st, "other", "/bind 李四 20210002 10000002"); err != nil {
		return err
	}
	reply, err = Handle(st, "other", "/done "+id)
	if err != nil || !strings.Contains(reply, "只能处理自己提交的申请") {
		return fmt.Errorf("他人完成: %s %v", reply, err)
	}
	reply, err = Handle(st, openid, "/done "+id)
	if err != nil || !strings.Contains(reply, "已标记完成") {
		return fmt.Errorf("完成: %s %v", reply, err)
	}
	reply, err = Handle(st, openid, "/apply 键盘失灵")
	if err != nil || reply != "添加成功." {
		return fmt.Errorf("再次申请: %s %v", reply, err)
	}
	id, err = latestID(st, openid)
	if err != nil {
		return err
	}
	reply, err = Handle(st, openid, "/delete "+id)
	if err != nil || !strings.Contains(reply, "已取消") {
		return fmt.Errorf("取消: %s %v", reply, err)
	}
	reply, err = Handle(st, openid, "/check")
	if err != nil || !strings.Contains(reply, "没有未完成的申请") {
		return fmt.Errorf("清空后查询: %s %v", reply, err)
	}
	return nil
}

func latestID(st *store.Store, openid string) (string, error) {
	jobs, err := st.OpenJobs(openid)
	if err != nil || len(jobs) == 0 {
		return "", fmt.Errorf("没有申请: %v", err)
	}
	return jobs[0].UUID, nil
}

func bind(st *store.Store, openid, rest string) (string, error) {
	name, nnuid, qqid, ok := splitBind(rest)
	if !ok {
		return "用法: /bind 姓名 学号 QQ号", nil
	}
	created, err := st.Bind(openid, qqid, name, nnuid)
	if errors.Is(err, store.ErrBanned) {
		return bannedText(), nil
	}
	if errors.Is(err, store.ErrQQUsed) {
		return "这个 QQ 号已经绑定在别的账号上.", nil
	}
	if err != nil {
		return failText(), err
	}
	if created {
		return fmt.Sprintf("已绑定 %s, 学号 %s, QQ %d.", name, nnuid, qqid), nil
	}
	return fmt.Sprintf("已更新绑定 %s, 学号 %s, QQ %d.", name, nnuid, qqid), nil
}

func apply(st *store.Store, openid, rest string) (string, error) {
	data := strings.TrimSpace(rest)
	if data == "" || utf8.RuneCountInString(data) > 500 {
		return "用法: /apply 故障描述", nil
	}
	id, err := newUUID()
	if err != nil {
		return failText(), err
	}
	err = st.Apply(openid, id, data)
	if errors.Is(err, store.ErrNotBound) {
		return needBindText(), nil
	}
	if errors.Is(err, store.ErrBanned) {
		return bannedText(), nil
	}
	if err != nil {
		return failText(), err
	}
	return "添加成功.", nil
}

func check(st *store.Store, openid string) (string, error) {
	jobs, err := st.OpenJobs(openid)
	if errors.Is(err, store.ErrNotBound) {
		return needBindText(), nil
	}
	if errors.Is(err, store.ErrBanned) {
		return bannedText(), nil
	}
	if err != nil {
		return failText(), err
	}
	if len(jobs) == 0 {
		return "没有未完成的申请.", nil
	}
	if len(jobs) > 10 {
		jobs = jobs[:10]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "未完成 %d 条", len(jobs))
	for _, job := range jobs {
		status := "未接取"
		if job.Taken {
			status = "进行中"
		}
		fmt.Fprintf(&b, "\n%s\n编号: %s\n状态: %s", checkRule, job.UUID, status)
		if job.Member != "" {
			fmt.Fprintf(&b, "\n接取人: %s", job.Member)
		}
		fmt.Fprintf(&b, "\n内容: %s", shorten(job.Data, 80))
	}
	fmt.Fprintf(&b, "\n%s", checkRule)
	return b.String(), nil
}

func closeJob(st *store.Store, openid, rest string, typ int, verb string) (string, error) {
	id := strings.TrimSpace(rest)
	if !validUUID(id) {
		return "用法: 命令后面跟申请编号.", nil
	}
	err := st.CloseJob(openid, id, typ)
	switch {
	case errors.Is(err, store.ErrNotBound):
		return needBindText(), nil
	case errors.Is(err, store.ErrBanned):
		return bannedText(), nil
	case errors.Is(err, store.ErrNotOwner):
		return "只能处理自己提交的申请.", nil
	case errors.Is(err, store.ErrNotFound):
		return "没有这条申请.", nil
	case errors.Is(err, store.ErrClosed):
		return "这条申请已经结束.", nil
	case err != nil:
		return failText(), err
	default:
		return fmt.Sprintf("%s\n编号: %s", verb, id), nil
	}
}

func split(text string) (string, string) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\u3000", " "))
	if strings.HasPrefix(text, "／") {
		text = "/" + strings.TrimPrefix(text, "／")
	}
	if !strings.HasPrefix(text, "/") {
		return "", text
	}
	body := strings.TrimSpace(text[1:])
	cmd, rest, _ := strings.Cut(body, " ")
	return strings.ToLower(cmd), strings.TrimSpace(rest)
}

func splitBind(rest string) (name, nnuid string, qqid int64, ok bool) {
	parts := strings.Fields(rest)
	if len(parts) < 3 {
		return "", "", 0, false
	}
	qqid, ok = validQQ(parts[len(parts)-1])
	if !ok {
		return "", "", 0, false
	}
	nnuid = parts[len(parts)-2]
	name = strings.Join(parts[:len(parts)-2], " ")
	if !validName(name) || !validNNUID(nnuid) {
		return "", "", 0, false
	}
	return name, nnuid, qqid, true
}

func validName(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 1 && n <= 32 && !strings.ContainsAny(name, "\r\n")
}

func validNNUID(id string) bool {
	return digits(id, 6, 15)
}

func validQQ(id string) (int64, bool) {
	if len(id) < 7 || len(id) > 15 || id[0] == '0' || !digits(id, 7, 15) {
		return 0, false
	}
	var n int64
	for _, r := range id {
		n = n*10 + int64(r-'0')
	}
	return n, true
}

func digits(id string, min, max int) bool {
	if len(id) < min || len(id) > max {
		return false
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func validUUID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, r := range id {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
				return false
			}
		}
	}
	return true
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func shorten(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "..."
}

func needBindText() string { return "请先使用 /bind 姓名 学号 QQ号 绑定." }

func bannedText() string { return "这个账号已停用, 不能提交或管理申请." }

func failText() string { return "暂时无法处理, 请稍后再试." }

