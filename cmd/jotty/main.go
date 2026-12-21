// Command jotty is the single-binary Jotty（小记）server and management CLI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/ops"
	"github.com/Linyumoe/jotty/internal/server"
)

// Version is injected at build time via -ldflags "-X main.Version=v1.0-m1".
var Version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

// run is the CLI entry point wired to the process streams. Tests call
// runWithIO directly so they can assert stdout/stderr and exit codes without
// touching the real terminal.
func run(args []string) int {
	return runWithIO(args, os.Stdout, os.Stderr)
}

func defaultDataDir() string {
	if v := strings.TrimSpace(os.Getenv("JOTTY_DATA_DIR")); v != "" {
		return v
	}
	return "./data"
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `Jotty（小记） v%s — 自托管碎片笔记站

用法：
  jotty [serve] [--data-dir DIR] [--listen HOST:PORT]   启动服务（默认子命令）
  jotty init    --data-dir DIR --listen HOST:PORT --site-url URL
                --username NAME --password PASS [--display-name NAME]
                                                        无头初始化（写 config.json、建库、创建 owner）
  jotty passwd  --data-dir DIR --username NAME --password PASS
                                                        重置用户密码并吊销该用户全部会话
  jotty backup  --data-dir DIR --out FILE.zip           一致性备份 data/（在线 SQLite 快照 + 文件）
  jotty restore --data-dir DIR --from FILE.zip          从备份还原（请先停止服务）
  jotty version                                         显示版本
  jotty help                                            显示帮助

环境变量：JOTTY_DATA_DIR 可替代 --data-dir（默认 ./data）。
`, Version)
}

func runWithIO(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		args = []string{"serve"}
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "serve":
		return cmdServe(rest, stdout, stderr)
	case "init":
		return cmdInit(rest, stdout, stderr)
	case "passwd":
		return cmdPasswd(rest, stdout, stderr)
	case "backup":
		return cmdBackup(rest, stdout, stderr)
	case "restore":
		return cmdRestore(rest, stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "jotty %s\n", Version)
		return 0
	case "help", "--help", "-h":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "jotty: 未知命令 %q\n\n", cmd)
		printUsage(stderr)
		return 2
	}
}

func newFS(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func cmdServe(args []string, stdout, stderr io.Writer) int {
	fs := newFS("serve", stderr)
	dataDir := fs.String("data-dir", defaultDataDir(), "数据目录（默认 ./data）")
	listen := fs.String("listen", "", "监听地址（覆盖 config.json 的 listen_addr）")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	app, err := server.New(*dataDir, Version, *listen)
	if err != nil {
		fmt.Fprintf(stderr, "jotty: %v\n", err)
		return 1
	}
	addr := strings.TrimSpace(*listen)
	if addr == "" {
		if cfg := app.Config(); cfg != nil {
			addr = cfg.ListenAddr
		} else {
			addr = config.DefaultListen
		}
	}
	if err := app.Start(addr); err != nil {
		fmt.Fprintf(stderr, "jotty: 无法监听 %s: %v\n", addr, err)
		return 1
	}
	slog.Info("jotty started", "version", Version, "url", "http://"+app.ActiveListen(), "data_dir", app.DataDir())
	if !app.Installed() {
		local := app.ActiveListen()
		if strings.HasPrefix(local, "0.0.0.0:") || strings.HasPrefix(local, "[::]:") {
			local = "127.0.0.1:" + local[strings.LastIndex(local, ":")+1:]
		}
		slog.Info("jotty is not installed yet: open the URL for the web installer or run `jotty init`", "url", "http://"+local)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	slog.Info("jotty shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = app.Shutdown(shutdownCtx)
	return 0
}

func cmdInit(args []string, stdout, stderr io.Writer) int {
	fs := newFS("init", stderr)
	dataDir := fs.String("data-dir", defaultDataDir(), "数据目录")
	listen := fs.String("listen", config.DefaultListen, "监听地址")
	siteURL := fs.String("site-url", "", "站点地址，例如 http://203.0.113.10:20001")
	username := fs.String("username", "", "owner 用户名（2–20 字符）")
	password := fs.String("password", "", "owner 密码（8–72 字符）")
	displayName := fs.String("display-name", "", "显示名（可选，默认同用户名）")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if strings.TrimSpace(*siteURL) == "" {
		host, port, err := config.SplitListen(*listen)
		if err != nil {
			fmt.Fprintf(stderr, "jotty init: %v\n", err)
			return 1
		}
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		*siteURL = fmt.Sprintf("http://%s:%d", host, port)
	}
	u, err := ops.Init(*dataDir, *listen, *siteURL, *username, *password, *displayName)
	if err != nil {
		fmt.Fprintf(stderr, "jotty init: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "初始化完成：owner=%s（ID %d），监听 %s，站点地址 %s\n", u.Username, u.ID, *listen, *siteURL)
	return 0
}

func cmdPasswd(args []string, stdout, stderr io.Writer) int {
	fs := newFS("passwd", stderr)
	dataDir := fs.String("data-dir", defaultDataDir(), "数据目录")
	username := fs.String("username", "", "用户名")
	password := fs.String("password", "", "新密码（8–72 字符）")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if err := ops.Passwd(*dataDir, *username, *password); err != nil {
		fmt.Fprintf(stderr, "jotty passwd: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "已重置 %s 的密码，并吊销其全部会话\n", *username)
	return 0
}

func cmdBackup(args []string, stdout, stderr io.Writer) int {
	fs := newFS("backup", stderr)
	dataDir := fs.String("data-dir", defaultDataDir(), "数据目录")
	out := fs.String("out", "", "备份 zip 输出路径（必须在数据目录之外）")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	path, err := ops.Backup(*dataDir, *out)
	if err != nil {
		fmt.Fprintf(stderr, "jotty backup: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "备份完成：%s\n", path)
	return 0
}

func cmdRestore(args []string, stdout, stderr io.Writer) int {
	fs := newFS("restore", stderr)
	dataDir := fs.String("data-dir", defaultDataDir(), "数据目录")
	from := fs.String("from", "", "备份 zip 路径")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if strings.TrimSpace(*from) == "" {
		fmt.Fprintln(stderr, "jotty restore: 缺少 --from 参数")
		return 2
	}
	if err := ops.Restore(*dataDir, *from); err != nil {
		fmt.Fprintf(stderr, "jotty restore: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "恢复完成：%s\n", *dataDir)
	return 0
}
