package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/shuanglong2/MClubQQBot/Src/internal/buildinfo"
	"github.com/shuanglong2/MClubQQBot/Src/internal/command"
	"github.com/shuanglong2/MClubQQBot/Src/internal/config"
	"github.com/shuanglong2/MClubQQBot/Src/internal/qq"
	"github.com/shuanglong2/MClubQQBot/Src/internal/store"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "version":
		fmt.Printf("qqbot %s %s %s\n", buildinfo.Version, buildinfo.Commit, buildinfo.Built)
	case "selftest":
		err = command.SelfTest()
		if err == nil {
			fmt.Println("selftest ok")
		}
	case "serve":
		err = cmdServe()
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		slog.Error("命令失败", "err", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `用法:
  qqbot serve       连接维修服务群
  qqbot selftest    在临时目录检查绑定和申请
  qqbot version     显示版本
`)
}

func cmdServe() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	slog.Info("数据库", "dir", cfg.DataDir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := qq.New(cfg.AppID, cfg.AppSecret)
	err = client.Run(ctx, func(ev qq.GroupMessage) (string, error) {
		reply, err := command.Handle(st, ev.UserOpenID, ev.Content)
		if err != nil {
			slog.Error("处理命令失败", "user", ev.UserOpenID, "err", err)
		}
		return reply, nil
	})
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
