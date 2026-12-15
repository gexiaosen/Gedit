// Gedit CLI v2: a scriptable command-line front end for a Gedit document
// library. It only reads and writes through the internal packages; it does
// not import the MyGo UI packages.
//
// Every command supports --json for machine-readable output, and the whole
// CLI honors --library/-L (or GEDIT_LIBRARY) to choose the library root.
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
// code: 0 success, 1 business failure, 2 usage error.
func run(argv []string, stdout, stderr io.Writer) int {
	lib, asJSON, rest, code := extractGlobals(argv, stderr)
	if code != 0 {
		return code
	}
	if lib == "" {
		lib = defaultLibrary()
	}
	c := &cli{root: lib, json: asJSON, stdout: stdout, stderr: stderr}

	if len(rest) == 0 {
		printHelp(stderr)
		return exitUsage
	}

	cmd, args := rest[0], rest[1:]
	switch cmd {
	case "-h", "--help", "help":
		printHelp(stdout)
		return exitOK
	case "ls":
		return c.cmdLs(args)
	case "cat":
		return c.cmdCat(args)
	case "new":
		return c.cmdNew(args)
	case "search":
		return c.cmdSearch(args)
	case "outline":
		return c.cmdOutline(args)
	case "recent":
		return c.cmdRecent(args)
	case "backlinks":
		return c.cmdBacklinks(args)
	case "tags":
		return c.cmdTags(args)
	case "props":
		return c.cmdProps(args)
	case "mv":
		return c.cmdMv(args)
	case "rm":
		return c.cmdRm(args)
	case "trash":
		return c.cmdTrash(args)
	case "export":
		return c.cmdExport(args)
	case "version":
		return c.cmdVersion(args)
	case "open":
		return c.cmdOpen(args)
	case "table":
		return c.cmdTable(args)
	case "migrate":
		return c.cmdMigrate(args)
	case "mcp":
		return c.cmdMcp(args)
	case "agent":
		return c.cmdAgent(args)
	case "attachments":
		return c.cmdAttachments(args)
	default:
		fmt.Fprintf(stderr, "未知命令: %s\n\n", cmd)
		printHelp(stderr)
		return exitUsage
	}
}

// extractGlobals pulls the global flags out of argv. The flags may appear
// before or after the subcommand, like common CLIs. --library/-L names the
// library directory; GEDIT_LIBRARY is the environment fallback; --json
// switches every command to machine-readable output.
func extractGlobals(argv []string, stderr io.Writer) (lib string, asJSON bool, rest []string, code int) {
	lib = os.Getenv("GEDIT_LIBRARY")
	code = exitOK
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case a == "--library" || a == "-L":
			if i+1 >= len(argv) {
				fmt.Fprintln(stderr, "错误: --library 缺少目录参数")
				return "", false, nil, exitUsage
			}
			lib = argv[i+1]
			i++
		case strings.HasPrefix(a, "--library="):
			lib = strings.TrimPrefix(a, "--library=")
		case a == "--json":
			asJSON = true
		default:
			rest = append(rest, a)
		}
	}
	return lib, asJSON, rest, code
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
	fmt.Fprint(w, `gedit — Gedit 文档库命令行工具 v2

用法:
  gedit [--library <目录>] [--json] <命令> [参数]

命令:
  ls [--all] [路径]            列出库内文档（按相对路径升序）；--all 显示不支持类型
  cat <相对路径>               输出文档内容：.md 原样，.xml 转为 Markdown
  new <相对路径> [--title T]   创建新 Markdown 文档，已存在时报错
  search <关键词> [--regex] [--pinyin] [--lines]
                               按标题 / 路径 / 正文搜索（忽略大小写）；--lines 输出逐行命中元信息
  outline <相对路径>           按标题层级输出大纲（缩进 + 行号）
  recent [--json]             列出最近打开的文档（跨库）；--json 输出 id/title/library/path/openedAt 数组
  backlinks <相对路径>         列出库内引用该文档的来源文档
  tags [--list] [相对路径]     读取文档标签；--list 汇总全库标签及计数
  props <相对路径>             读取文档 front matter（标签 / 别名 / 图标 / 封面 / 日期）
  mv <来源> <目标>             重命名或移动文档，保留扩展名；目标存在则报错
  rm <相对路径> [--permanent]  移到库内回收站；--permanent 彻底删除
  trash list                   列出回收站项目（与 GUI 回收站同一份数据）
  trash restore <id|路径>      从回收站恢复一个项目
  trash purge [--all] [id]     彻底删除回收站项目；--all 清空回收站
  export <相对路径> --format html|md --out <文件>
                               导出独立 HTML，或规范化 Markdown 副本
  version list <相对路径>      列出文档的版本快照（0 为最新）
  version restore <相对路径> --index N
                               用第 N 份快照恢复文档内容
  open <相对路径>              打印文档绝对路径并提示用 GUI 打开（不启动图形界面）
  table list <相对路径>        打印数据表表头与前 10 行；--json 输出结构化结果
  table add-row <相对路径>     为数据表追加一行空记录
  table views <相对路径>       列出已保存的视图；--json 输出视图定义
  table view <相对路径> <名称> 按视图输出记录（分组、排序、公式值）；--json 结构化输出
  table page <相对路径> [--view 名称] [--offset N] [--limit M]
                               分页取当前视图的一个窗口（虚拟化按需取行）
  table export-csv <相对路径> <输出.csv>    导出 CSV
  table export-xlsx <相对路径> <输出.xlsx>  导出单表 xlsx
  table import-xlsx <文件.xlsx> <目标.csv>  导入第一个工作表
  table migrate-sqlite <相对路径> [--dry-run|--revert]  在 CSV 与 SQLite 后端之间迁移
  table sql <相对路径> "<SELECT>"            只读 SELECT（白名单校验）
  table export-sqlite <相对路径> --out <文件> 导出独立 SQLite 数据库
  table query <文档路径>       执行文档中的 query 查询块并输出结果表
  migrate [--dry-run|--apply] 检查旧版库结构并输出迁移计划；--apply 先备份再原子改写
  mcp list                      列出 MCP 服务器、连接状态与工具数量
  mcp call <服务器> <工具> --args '<json>'
                                调用 MCP 服务器工具，返回结果文本
  agent run <动作> [--dry-run|--apply] [--args '<json>']
                                运行内置 Agent 动作；默认 dry-run 预览，--apply 落盘并写历史
  attachments unused            列出未被文档引用的附件（预览，不移动文件）
  attachments clean [--apply]   未引用附件移入附件回收站（默认 dry-run；--apply 执行，可撤销）
  attachments undo [名称]       撤销最近一次（或指定）附件清理
  attachments list              列出历史附件清理记录

全局参数:
  --library <目录>, -L <目录>  文档库目录（或环境变量 GEDIT_LIBRARY）；
                               默认 ~/Documents/Gedit，不存在时用当前目录
  --json                       机器可读输出：成功结果写 stdout 为 JSON，
                               错误写 stderr 为 {"error": ...}
  -h, --help                   打印帮助

退出码:
  0 成功；1 业务失败（找不到文件 / 校验或写入失败）；2 用法错误。
  正常输出写 stdout，错误信息写 stderr。

用 "gedit <命令> -h" 查看子命令帮助。
`)
}
