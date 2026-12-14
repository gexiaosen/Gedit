// Gedit CLI v1: a command-line front end for a Gedit document library.
//
// It only reads internal/library and internal/docxml; it does not import
// the MyGo UI packages and does not depend on internal/search.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses argv, dispatches to one command and returns the process exit
// code: 0 success, 1 usage error or unsupported option, 2 document not
// found or already exists.
func run(argv []string, stdout, stderr io.Writer) int {
	lib, args, code := extractLibrary(argv, stderr)
	if code != 0 {
		return code
	}
	if lib == "" {
		lib = defaultLibrary()
	}

	if len(args) == 0 {
		printHelp(stderr)
		return 1
	}

	cmd, rest := args[0], args[1:]
	switch cmd {
	case "-h", "--help", "help":
		printHelp(stdout)
		return 0
	case "ls":
		return cmdLs(lib, rest, stdout, stderr)
	case "cat":
		return cmdCat(lib, rest, stdout, stderr)
	case "new":
		return cmdNew(lib, rest, stdout, stderr)
	case "search":
		return cmdSearch(lib, rest, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "未知命令: %s\n\n", cmd)
		printHelp(stderr)
		return 1
	}
}

// extractLibrary pulls the global --library flag out of argv. The flag
// may appear before or after the subcommand. GEDIT_LIBRARY is the
// environment fallback.
func extractLibrary(argv []string, stderr io.Writer) (string, []string, int) {
	lib := os.Getenv("GEDIT_LIBRARY")
	var rest []string
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case a == "--library":
			if i+1 >= len(argv) {
				fmt.Fprintln(stderr, "错误: --library 缺少目录参数")
				return "", nil, 1
			}
			lib = argv[i+1]
			i++
		case strings.HasPrefix(a, "--library="):
			lib = strings.TrimPrefix(a, "--library=")
		default:
			rest = append(rest, a)
		}
	}
	return lib, rest, 0
}

// defaultLibrary picks ~/Documents/Gedit when it exists, then a Quiet
// library, otherwise the current working directory.
func defaultLibrary() string {
	if home, err := os.UserHomeDir(); err == nil {
		for _, name := range []string{"Gedit", "Quiet Notes", "Quiet.md"} {
			p := filepath.Join(home, "Documents", name)
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				return p
			}
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `gedit — Gedit 文档库命令行工具 v1

用法:
  gedit [--library <目录>] <命令> [参数]

命令:
  ls [--all] [路径]      列出库内文档（按相对路径升序）；--all 显示不支持类型
  cat <相对路径>         输出文档内容：.md 原样，.xml 转为 Markdown
  new <相对路径> [--title T]
                         创建新 Markdown 文档，已存在时报错退出 2
  search <关键词> [--regex]
                         按标题 / 路径 / 正文搜索（忽略大小写）

公共参数:
  --library <目录>       文档库目录（或环境变量 GEDIT_LIBRARY）；
                         默认 ~/Documents/Gedit，不存在时用当前目录
  -h, --help            打印帮助

退出码:
  0 成功；1 用法错误或未支持选项；2 文档未找到或已存在。
  结果输出到 stdout，错误输出到 stderr。

用 "gedit <命令> -h" 查看子命令帮助。
`)
}
