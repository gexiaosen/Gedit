# SQLite 数据表与文档内嵌数据库（SQLITE-TABLES）

本文记录 Gedit 0.2.1 为数据表补齐的 SQLite 后端：存储抽象、CSV/SQLite 双后端、
CSV → SQLite 迁移与回退、SQL 下推查询、Markdown 文档内嵌查询块、只读 SQL CLI。

## 1. 选型结论

| 项 | 结论 |
| --- | --- |
| 驱动 | **纯 Go** `modernc.org/sqlite` v1.64.0（非 cgo 的 `mattn/go-sqlite3`） |
| 原因 | CI 与出包要求 `CGO_ENABLED=0` 交叉编译 macOS arm64 / x86_64；纯 Go 驱动不依赖 gcc，
  同一套 Go 工具链可产出双架构二进制；cgo 方案在无交叉 C 工具链的环境里不可用 |
| 构建方式 | SQLite 后端在**可选构建标签** `sqlite` 之后；默认构建仍是零 SQLite 依赖的 CSV 后端 |
| 默认构建 | `go build ./...`、`go test ./...`、`GOOS=darwin GOARCH=arm64|amd64 CGO_ENABLED=0 go build ./...`
  均不链接 SQLite，行为与基线 864c8bd 完全一致 |
| 带 SQLite 构建 | `go build -tags sqlite ./...`、`go test -tags sqlite ./...`、`go test -tags sqlite -bench . -benchmem ./internal/datatable` |

### 二进制体积与交叉编译（本机测量，静态链接）

| 构建 | linux/amd64 | darwin/arm64 | darwin/x86_64 |
| --- | --- | --- | --- |
| 默认（CSV） | 23.7 MB | 23.6 MB | 25.3 MB |
| `-tags sqlite` | 29.9 MB | 29.7 MB | 31.6 MB |

SQLite 后端增量约 **+6.1 ~ 6.3 MB**（modernc.org/sqlite 纯 Go 翻译 + 依赖）。
`GOOS=darwin GOARCH=arm64|amd64 CGO_ENABLED=0 go build -tags sqlite ./...` 均通过，
不依赖交叉 C 工具链；默认构建不链接 SQLite，体积与基线一致。

默认保留 CSV 真源语义：字段类型推断、视图、公式列、关联列、10 万行虚拟化、现有 CSV
测试一条不改。SQLite 是**行存储后端**，不是新的表格模型。

## 2. 磁盘布局

```
<库>/
├─ <文档>.csv                         # CSV 真源 / SQLite 迁移后的只读后备副本
├─ .gedit/
│  ├─ datatable/<sha256(rel)[:16]>.json   # 元数据：字段、视图、公式表达式、backend 标记
│  ├─ tables/<sha256(rel)[:16]>.db          # SQLite 数据库（WAL）
│  ├─ tables/<sha256(rel)[:16]>.db-wal/-shm
│  └─ migrate-backup-<unixnano>/           # 迁移 / 回退前的 CSV、元数据与数据库备份
└─ <其他文档>
```

表 ID 与元数据 JSON 同名：`sha256(库相对路径)[:16]`，与文档名称、目录布局无关。

## 3. 数据库 schema

一张物理表 `rows` 对应一个数据表文档；公式列不入库，加载时按元数据里的表达式重算。

```sql
CREATE TABLE rows (
    __id       INTEGER PRIMARY KEY AUTOINCREMENT,
    __created  TEXT NOT NULL,          -- RFC3339 UTC
    __updated  TEXT NOT NULL,          -- RFC3339 UTC，每次写入刷新
    c0         TEXT,                  -- 物理列，列名 c<物理列序号>
    c1         TEXT,
    ...
);
CREATE TABLE meta (k TEXT PRIMARY KEY, v TEXT);  -- schema JSON 等内部状态
```

类型映射（写入值仍保留 CSV 原始字符串，类型信息存 schema JSON，SQL 比较时按类型转换）：

| 字段类型 | SQLite 亲和 / 表达式 | 说明 |
| --- | --- | --- |
| text | TEXT | 原始字符串，大小写不敏感比较用 `LOWER()` |
| number | TEXT + `CAST(cN AS REAL)` | 数值筛选 / 排序走 REAL 转换 |
| date | TEXT + `date(cN)` | 日期按 ISO 日期比较 |
| checkbox | TEXT | 真值集合 `true/yes/1/是`，与 `BoolValue` 一致 |
| select | TEXT | 选项存元数据，列值为原始字符串 |
| formula | **不入库** | 加载后 `EvalFormula` 计算，与 CSV 后端一致 |
| relation | TEXT | 存关联键原始文本，解析走现有 `ResolveRelation` |

## 4. 存储抽象

`internal/datatable` 新增：

- `Store`：`Kind / Exists / Load / Save / Rows / Schema`，CSV 与 SQLite 各一套实现；
- `SQLQuerier`：可选的 SQL 下推能力（`Query / Count`）；
- `RawSQLRunner`：可选的只读原生 SELECT 能力；
- `NewStore(root, rel)` 按元数据 `backend` 标记选择后端；标记为 SQLite 但当前构建未带
  `sqlite` 标签时，回退 CSV 后备副本打开，旧库不会打不开。

CSV store 只是对现有 `Load / SerializeCSV / SaveMeta` 路径的包装：读写语义、原子写、
元数据回退规则与基线一致。

## 5. 迁移与回退

命令行：

```
gedit table migrate-sqlite <路径> [--dry-run] [--revert]
```

迁移流程（apply）：

1. `safety.Store.Snapshot` 把当前 CSV 写入版本历史；
2. 复制 CSV 与元数据 JSON 到 `.gedit/migrate-backup-<ts>/`；
3. 在事务内把物理行写入 SQLite，写入 schema JSON；
4. 元数据标记 `backend=sqlite`；CSV 文件保留为只读后备副本，不删除、不覆盖删除。

回退（`--revert` 或 UI「存储… → 回退到 CSV 后端」）：

1. 数据库文件先备份到同一备份目录；
2. 从 SQLite 读出最新行，原子回写 CSV；
3. 元数据标记翻回 `backend=csv`；数据库文件保留在原地，**不执行 DROP TABLE / 删除文件**。

### 快照一致性

- 单库单实例锁前提下，所有行写入在一个数据库事务内提交：要么整批行 + schema 一起落盘，
  要么全部回滚，崩溃不留半行；
- CSV 与元数据走 `safety.WriteFileAtomic`（兄弟临时文件 + 原子 rename）；
- 迁移前的 CSV 快照与备份目录是回退依据；回退前再备份一次数据库文件；
- SQLite 打开即 `PRAGMA journal_mode=WAL`、`busy_timeout=5000`、`synchronous=NORMAL`，
  提交后 `wal_checkpoint(TRUNCATE)`，文件级备份 / 快照复制到的是 checkpoint 后的完整数据库。

## 6. 查询下推

SQLite 后端实现 `SQLQuerier`：

- 筛选条件翻译为 `WHERE`（eq / notEqual / contains / gt / lt / empty / notEmpty），
  列名只允许解析到现有物理列，参数全部绑定，不拼接用户值；
- 排序翻译为 `ORDER BY`（number 走 REAL，date 走 `date()`）；
- 分组保留在内存层统计；`LIMIT` 下推；
- 公式列条件不进 SQL，由调用方按内存语义补齐。

CSV 后端没有下推，走现有 `filterRows / sortRows` 内存管线，语义不变。

### Benchmark（10 万行，`-tags sqlite -benchmem -benchtime 20x`）

> 环境：云主机 linux/amd64，Intel Xeon 6759P-C；`BenchmarkMemoryFilterSort100k` 走 CSV 后端
> 现有 `filterRows / sortRows` 内存管线，`BenchmarkSQLitePushdownFilterSort100k` 走 SQLite
> `WHERE` + `ORDER BY` 下推。筛选命中约 5 万行，按日期列排序后取全部。CSV 内存基线参照
> 现有 `RenderView` 216ms 与 `TestDatatable100kPerformance` 241.7ms。

| 指标 | CSV 内存全扫 | SQLite SQL 下推 |
| --- | --- | --- |
| 耗时 | 192.3 ms/op | 144.4 ms/op |
| 堆内存 | 35.2 MB/op | 46.2 MB/op |
| 分配次数 | 300,005 allocs/op | 700,156 allocs/op |

说明：下推把筛选与排序交给 SQLite 引擎，Go 侧不再为全部 10 万行构造 `ViewRow` 与计算
单元；本场景命中 5 万行，墙钟约 1.33×。SQLite 侧分配较高来自 `database/sql` 逐行扫描与
字符串绑定；命中行数越少，下推需要传输和构造的行越少，优势越大。

## 7. 文档内嵌查询块

Markdown 文档中用 `query` 代码块声明只读视图：

````
```query
table: tasks
filter: status = open
columns: title, due, owner
sort: due asc
group: owner
limit: 20
```
````

- `table`：表相对路径或裸表名（按文件名 stem 在库内解析）；
- `filter`：`列 = 值` / `列 != 值` / `列 contains 值` / `列 > 值` / `列 < 值`；
- `columns`：投影列，省略为全部；`sort`：`列 asc|desc`；`group`：分组列；`limit`：行数上限；
- 渲染为只读表格，上方显示 `N 行 · 来源 <表名>`；命中 SQLite 后端走 SQL，CSV 后端走内存过滤；
- CLI：`gedit table query <文档路径>`，`--json` 输出 `QueryResult` 数组。

DocxXML：本版本**只做 Markdown**。`<query>` 标签需要在 `internal/docxml` 渲染链路新增节点，
按“不动 docxml 已有渲染语义、只做新增”的约束暂缓，列入后续迭代。

## 8. SQL CLI 与导出

```
gedit table sql <路径> "<SELECT>"        # 只读 SELECT，白名单校验
gedit table export-sqlite <路径> --out <文件>
```

`sql` 白名单：单条语句、首关键字必须 `SELECT`；拒绝 ATTACH / DETACH / PRAGMA /
INSERT / UPDATE / DELETE / DROP / CREATE / ALTER / REPLACE / TRUNCATE / 事务控制 /
多语句与语句内分号。结果与 `--json` 同为结构化输出。

`export-sqlite` 把任意后端的数据表写为独立 SQLite 数据库文件（含 schema 与行）。

## 9. 已知限制

- 构建不带 `sqlite` 标签时，迁移 / SQL / 导出命令返回明确错误，CSV 后备副本仍可用；
- 关联列、公式列的 SQL 下推只覆盖文本键；公式值永远在加载后计算；
- 复选框、日期的 SQL 比较为近似语义，与内存 `Compare` 的边角差异（无法解析的混合值）
  以内存管线为准；
- 分组统计目前在内存层完成，未下推 `GROUP BY`；
- DocxXML 内嵌查询块暂不支持；
- 数据库文件不做跨设备 / 跨库同步，备份策略沿用库内 `.gedit` 快照与迁移备份目录。
