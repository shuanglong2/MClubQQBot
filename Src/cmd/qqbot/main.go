package main

import (
	"fmt"
	"os"

	"github.com/shuanglong2/MClubQQBot/Src/internal/buildinfo"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version":
		fmt.Printf("qqbot %s %s %s\n", buildinfo.Version, buildinfo.Commit, buildinfo.Built)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `用法:
  qqbot version    显示版本
`)
}
