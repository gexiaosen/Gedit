# I18N 残留字面量巡检与补齐审计（feat/i18n-residue）

- 基线提交：`src/master` @ `7b93941f853abc7d39253da00aca91658e5d9d02`（`7b93941`，主线并入 5 个分支后的 HEAD）
- 工作副本：`/home/user/work/i18n/gedit`，分支 `feat/i18n-residue`；未 push 远程
- 模块路径：`github.com/gexiaosen/gedit`（已 grep 确认无 `github.com/eason/gedit` 残留）
- 审计日期：2026-12-15（Asia/Shanghai）
- **每语言 key 数：zh-Hans 608 / en 608 / ja 608 / ar 608；四语言 key 集合一致、占位符名一致**（`ar` 的 `library.items#one/#two` 复数占位符差异为基线既有，非本次引入）
- 基线 key 数 496 → 本次净增 112；相对 `7b93941` 基线无删除 key（四语言同增同减）

## 1. 实现方式

- 完全复用既有 `internal/i18n` 机制：未改 i18n 包、未加第三方依赖；GUI 走 `i18n.T(key, map[string]any{...})`，CLI 走 `cli.helpText(key)`（`cmd/gedit/output.go`）查找 `cli.help.*`。
- 语言解析与 GUI 一致：`--lang` > 偏好 `prefs.Language` > `LANG`/`LC_ALL` > 默认 `zh-Hans`；`--json` 机器可读路径未改动。
- 原 Go 侧 CLI help 常量删除，改为 locale 查找；`theme` 子命令补 `helpWanted` 分支与 `cli.help.theme`。
- 新增 CLI 子命令帮助（与代码实现为准）：`comment list|add|reply|resolve|reopen|delete|react`、`template list|save|new`、`prefs get|set`、`theme list|apply|path`、`import siyuan`、`font list|download`、`plugin install`、`backup mirror|git`、`mcp serve`，四语言同序补齐。

## 2. 已绑定调用点清单（文件:行 → key）

| 文件 | 行 | key |
| --- | --- | --- |
| `agentpanel.go` | 358 | `ap.files` |
| `app.go` | 778 | `app.xmlParseFailed` |
| `app.go` | 795 | `app.dtOpenFailed` |
| `app.go` | 1315 | `app.dtReloaded` |
| `app.go` | 1398 | `app.xmlParseFailed` |
| `app.go` | 1481 | `app.historyLoadFailed` |
| `app.go` | 1496 | `app.snapshotReadFailed` |
| `app.go` | 1511 | `app.restoreConfirmMessage` |
| `app.go` | 1519 | `app.confirmFailed` |
| `app.go` | 1534 | `app.restoreSaveFailed` |
| `app.go` | 1539 | `app.snapshotReadFailed` |
| `app.go` | 1548 | `app.restoreFailed` |
| `app.go` | 1568 | `versions.restored` |
| `app.go` | 1889 | `app.openFolderTitle` |
| `app.go` | 1891 | `app.openButton` |
| `app.go` | 1917 | `app.exportHTMLTitle` |
| `app.go` | 1919 | `dp.exportFailed` |
| `app.go` | 1926 | `dp.exportFailed` |
| `app.go` | 1929 | `app.exportedHTML` |
| `app.go` | 1945 | `app.countDocs` |
| `app.go` | 1947 | `app.countResults` |
| `app.go` | 2342 | `table.mergeCells` |
| `app.go` | 2345 | `table.splitCells` |
| `app.go` | 2349 | `table.colWidthPlus` |
| `app.go` | 2352 | `table.colWidthMinus` |
| `app.go` | 2386 | `table.noTable` |
| `app.go` | 2392 | `table.noTable` |
| `app.go` | 2402 | `table.rowInserted` |
| `app.go` | 2404 | `table.rowDeleted` |
| `app.go` | 2406 | `table.colInserted` |
| `app.go` | 2408 | `table.colDeleted` |
| `app.go` | 2475 | `app.noMatch` |
| `app.go` | 2514 | `app.regexError` |
| `app.go` | 2539 | `app.noMatch` |
| `app.go` | 2544 | `app.noMatch` |
| `app.go` | 2623 | `app.findPlaceholder` |
| `app.go` | 2631 | `app.findRegexLabel` |
| `app.go` | 2645 | `app.replacePlaceholder` |
| `app.go` | 2669 | `app.mdSourceReadonly` |
| `app.go` | 2671 | `app.mdSourceEditing` |
| `app.go` | 2733 | `table.rowBelow` |
| `app.go` | 2736 | `table.rowDelete` |
| `app.go` | 2739 | `table.colRight` |
| `app.go` | 2742 | `table.colDelete` |
| `app.go` | 2893 | `state.saveFailed` |
| `app.go` | 2896 | `state.unsaved` |
| `app.go` | 2899 | `state.sourceEditingSaved` |
| `app.go` | 2901 | `state.editingSaved` |
| `app.go` | 2904 | `state.saveFailed` |
| `app.go` | 2909 | `state.editable` |
| `app.go` | 2913 | `state.saveFailed` |
| `app.go` | 2916 | `state.unsaved` |
| `app.go` | 2919 | `state.structuredEditingSaved` |
| `app.go` | 2921 | `state.sourceEditingSaved` |
| `app.go` | 2924 | `state.saveFailed` |
| `app.go` | 2930 | `state.structuredReading` |
| `app.go` | 2932 | `state.reading` |
| `app.go` | 2935 | `state.saveFailed` |
| `app.go` | 2938 | `state.unsaved` |
| `app.go` | 2943 | `state.dtSaved` |
| `app.go` | 2981 | `app.outlineCollapse` |
| `app.go` | 2987 | `cm.badge` |
| `app.go` | 2988 | `cm.summary` |
| `app.go` | 3001 | `split.toggle` |
| `app.go` | 3003 | `split.close` |
| `app.go` | 3005 | `split.tooltip` |
| `app.go` | 3009 | `split.orientStacked` |
| `app.go` | 3011 | `split.orientSide` |
| `app.go` | 3013 | `split.orientTooltip` |
| `app.go` | 3039 | `app.edit` |
| `app.go` | 3041 | `app.done` |
| `app.go` | 3049 | `state.reading` |
| `app.go` | 3056 | `app.edit` |
| `app.go` | 3058 | `app.done` |
| `app.go` | 3066 | `state.reading` |
| `appearance.go` | 23 | `gal.themeLight` |
| `appearance.go` | 278 | `ap.codeHighlight` |
| `cmd/gedit/agent.go` | 14 | `cli.help.agent` |
| `cmd/gedit/agent.go` | 24 | `cli.help.agent` |
| `cmd/gedit/attachments.go` | 28 | `cli.help.attachments` |
| `cmd/gedit/attachments.go` | 58 | `cli.help.attachments` |
| `cmd/gedit/attachments.go` | 90 | `cli.help.attachments` |
| `cmd/gedit/attachments.go` | 127 | `cli.help.attachments` |
| `cmd/gedit/attachments.go` | 153 | `cli.help.attachments` |
| `cmd/gedit/backup.go` | 12 | `cli.help.backup` |
| `cmd/gedit/backup.go` | 30 | `cli.help.backup` |
| `cmd/gedit/backup.go` | 33 | `cli.help.backup` |
| `cmd/gedit/backup.go` | 78 | `cli.help.backup` |
| `cmd/gedit/backup.go` | 81 | `cli.help.backup` |
| `cmd/gedit/cli_v2.go` | 32 | `cli.help.outline` |
| `cmd/gedit/cli_v2.go` | 35 | `cli.help.outline` |
| `cmd/gedit/cli_v2.go` | 84 | `cli.help.backlinks` |
| `cmd/gedit/cli_v2.go` | 87 | `cli.help.backlinks` |
| `cmd/gedit/cli_v2.go` | 125 | `cli.help.tags` |
| `cmd/gedit/cli_v2.go` | 128 | `cli.help.tags` |
| `cmd/gedit/cli_v2.go` | 205 | `cli.help.props` |
| `cmd/gedit/cli_v2.go` | 208 | `cli.help.props` |
| `cmd/gedit/cli_v2.go` | 242 | `cli.help.mv` |
| `cmd/gedit/cli_v2.go` | 245 | `cli.help.mv` |
| `cmd/gedit/cli_v2.go` | 300 | `cli.help.rm` |
| `cmd/gedit/cli_v2.go` | 303 | `cli.help.rm` |
| `cmd/gedit/cli_v2.go` | 355 | `cli.help.trash` |
| `cmd/gedit/cli_v2.go` | 375 | `cli.help.trash` |
| `cmd/gedit/cli_v2.go` | 400 | `cli.help.trash` |
| `cmd/gedit/cli_v2.go` | 433 | `cli.help.trash` |
| `cmd/gedit/cli_v2.go` | 480 | `cli.help.export` |
| `cmd/gedit/cli_v2.go` | 483 | `cli.help.export` |
| `cmd/gedit/cli_v2.go` | 539 | `cli.help.version` |
| `cmd/gedit/cli_v2.go` | 557 | `cli.help.version` |
| `cmd/gedit/cli_v2.go` | 589 | `cli.help.version` |
| `cmd/gedit/cli_v2.go` | 659 | `cli.help.open` |
| `cmd/gedit/cli_v2.go` | 662 | `cli.help.open` |
| `cmd/gedit/commands.go` | 180 | `cli.help.ls` |
| `cmd/gedit/commands.go` | 183 | `cli.help.ls` |
| `cmd/gedit/commands.go` | 222 | `cli.help.cat` |
| `cmd/gedit/commands.go` | 225 | `cli.help.cat` |
| `cmd/gedit/commands.go` | 272 | `cli.help.new` |
| `cmd/gedit/commands.go` | 275 | `cli.help.new` |
| `cmd/gedit/commands.go` | 341 | `cli.help.search` |
| `cmd/gedit/commands.go` | 344 | `cli.help.search` |
| `cmd/gedit/commands.go` | 427 | `cli.help.recent` |
| `cmd/gedit/commands.go` | 430 | `cli.help.recent` |
| `cmd/gedit/comment.go` | 70 | `cli.help.comment` |
| `cmd/gedit/comment.go` | 245 | `cli.help.comment` |
| `cmd/gedit/comment.go` | 309 | `cli.help.comment` |
| `cmd/gedit/comment.go` | 390 | `cli.help.comment` |
| `cmd/gedit/comment.go` | 436 | `cli.help.comment` |
| `cmd/gedit/comment.go` | 483 | `cli.help.comment` |
| `cmd/gedit/comment.go` | 540 | `cli.help.comment` |
| `cmd/gedit/font.go` | 16 | `cli.help.font` |
| `cmd/gedit/font.go` | 33 | `cli.help.font` |
| `cmd/gedit/font.go` | 60 | `cli.help.font` |
| `cmd/gedit/import.go` | 13 | `cli.help.import` |
| `cmd/gedit/import.go` | 29 | `cli.help.import` |
| `cmd/gedit/import.go` | 32 | `cli.help.import` |
| `cmd/gedit/mcp.go` | 16 | `cli.help.mcp` |
| `cmd/gedit/mcp.go` | 37 | `cli.help.mcp` |
| `cmd/gedit/mcp.go` | 47 | `cli.help.mcp` |
| `cmd/gedit/mcp.go` | 83 | `cli.help.mcp` |
| `cmd/gedit/migrate.go` | 14 | `cli.help.migrate` |
| `cmd/gedit/migrate.go` | 17 | `cli.help.migrate` |
| `cmd/gedit/plugin.go` | 16 | `cli.help.plugin` |
| `cmd/gedit/plugin.go` | 32 | `cli.help.plugin` |
| `cmd/gedit/plugin.go` | 35 | `cli.help.plugin` |
| `cmd/gedit/prefs.go` | 62 | `cli.help.prefs` |
| `cmd/gedit/table.go` | 32 | `cli.help.table` |
| `cmd/gedit/table.go` | 70 | `cli.help.table` |
| `cmd/gedit/table.go` | 123 | `cli.help.table` |
| `cmd/gedit/table.go` | 180 | `cli.help.table` |
| `cmd/gedit/table.go` | 244 | `cli.help.table` |
| `cmd/gedit/table.go` | 372 | `cli.help.table` |
| `cmd/gedit/table.go` | 451 | `cli.help.table` |
| `cmd/gedit/table.go` | 482 | `cli.help.table` |
| `cmd/gedit/table.go` | 510 | `cli.help.table` |
| `cmd/gedit/table.go` | 589 | `cli.help.table` |
| `cmd/gedit/table.go` | 644 | `cli.help.table` |
| `cmd/gedit/table.go` | 678 | `cli.help.table` |
| `cmd/gedit/table.go` | 702 | `cli.help.table` |
| `cmd/gedit/template.go` | 19 | `cli.help.template` |
| `cmd/gedit/template.go` | 23 | `cli.help.template` |
| `cmd/gedit/template.go` | 40 | `cli.help.template` |
| `cmd/gedit/template.go` | 61 | `cli.help.template` |
| `cmd/gedit/template.go` | 126 | `cli.help.template` |
| `cmd/gedit/theme.go` | 20 | `cli.help.theme` |
| `cmd/gedit/theme.go` | 24 | `cli.help.theme` |
| `comments.go` | 37 | `cm.parseFailed` |
| `comments.go` | 485 | `cm.movedToWhole` |
| `comments.go` | 499 | `cm.quoteLocated` |
| `comments.go` | 528 | `cm.quoteLocated` |
| `comments.go` | 688 | `cm.solvedBy` |
| `datatable_view.go` | 66 | `dt.externalView` |
| `datatable_view.go` | 68 | `dt.problemCount` |
| `datatable_view.go` | 159 | `dt.filterPlaceholder` |
| `datatable_view.go` | 165 | `dt.externalPrefix` |
| `datatable_view.go` | 167 | `dt.externalPrefix` |
| `datatable_view.go` | 239 | `dt.storage` |
| `datatable_view.go` | 363 | `dt.colName` |
| `datatable_view.go` | 486 | `dt.rowCount` |
| `datatable_view.go` | 859 | `dt.wdSun` |
| `datatable_view.go` | 906 | `dt.rowCount` |
| `datatable_view.go` | 921 | `dt.rowCount` |
| `datatable_view.go` | 976 | `dt.formIndex` |
| `datatable_view.go` | 1078 | `dt.orphanRecord` |
| `datatable_view.go` | 1099 | `dt.relationMissing` |
| `doclinks.go` | 97 | `dl.missingChild` |
| `doclinks.go` | 150 | `dl.inserted` |
| `doclinks.go` | 156 | `dl.inserted` |
| `docprops.go` | 54 | `dp.propsSaveFailed` |
| `docprops.go` | 70 | `dp.propsSaved` |
| `docprops.go` | 248 | `dp.importFailed` |
| `docprops.go` | 256 | `dp.importFailed` |
| `docprops.go` | 274 | `dp.importFailed` |
| `docprops.go` | 282 | `dp.importFailed` |
| `docprops.go` | 300 | `dp.exportMDTitle` |
| `docprops.go` | 302 | `dp.exportFailed` |
| `docprops.go` | 309 | `dp.exportFailed` |
| `external.go` | 278 | `ext.openFileTitle` |
| `external.go` | 397 | `ext.overwriteMessage` |
| `files.go` | 527 | `fs.trashConfirmBody` |
| `files.go` | 545 | `fs.purgeBody` |
| `fonts.go` | 123 | `ap.followSystem` |
| `queryblock.go` | 21 | `qb.error` |
| `queryblock.go` | 28 | `qb.failed` |
| `spell_vim.go` | 247 | `sp.suspectTitle` |
| `spell_vim.go` | 344 | `spell.dictSaveFailed` |
| `spell_vim.go` | 381 | `sp.line` |
| `spell_vim.go` | 413 | `sp.userDict` |
| `tabs.go` | 154 | `tabs.pin` |
| `tabs.go` | 157 | `tabs.unpin` |
| `trash.go` | 137 | `trash.restoreFailed` |
| `trash.go` | 142 | `trash.restoredNote` |
| `trash.go` | 171 | `trash.purgeAllFailed` |
| `trash.go` | 176 | `trash.purgeFailed` |
| `trash.go` | 199 | `tr.note` |
| `trash.go` | 201 | `tr.noteExpired` |
| `trash.go` | 207 | `tr.keepDays` |
| `tree.go` | 143 | `tree.pinHeader` |
| `windows.go` | 519 | `win.noteSaveFailed` |
| `windows.go` | 544 | `win.noteAppendix` |
| `xmltable.go` | 48 | `xmltable.merged` |
| `xmltable.go` | 59 | `xmltable.split` |

## 3. 复用既有 key 清单（本次新增调用点，key 与译文均来自基线）

| key | 首个调用点 |
| --- | --- |
| `ap.files` | `agentpanel.go:358` |
| `ap.followSystem` | `fonts.go:123` |
| `cm.solvedBy` | `comments.go:688` |
| `cm.summary` | `app.go:2988` |
| `dl.inserted` | `doclinks.go:150` |
| `dl.missingChild` | `doclinks.go:97` |
| `dt.colName` | `datatable_view.go:363` |
| `dt.externalPrefix` | `datatable_view.go:165` |
| `dt.externalView` | `datatable_view.go:66` |
| `dt.formIndex` | `datatable_view.go:976` |
| `dt.problemCount` | `datatable_view.go:68` |
| `dt.rowCount` | `datatable_view.go:486` |
| `dt.storage` | `datatable_view.go:239` |
| `ext.openFileTitle` | `external.go:278` |
| `ext.overwriteMessage` | `external.go:397` |
| `fs.purgeBody` | `files.go:545` |
| `fs.trashConfirmBody` | `files.go:527` |
| `gal.themeLight` | `appearance.go:23` |
| `qb.error` | `queryblock.go:21` |
| `qb.failed` | `queryblock.go:28` |
| `sp.line` | `spell_vim.go:381` |
| `sp.suspectTitle` | `spell_vim.go:247` |
| `sp.userDict` | `spell_vim.go:413` |
| `table.noTable` | `app.go:2386` |
| `tr.keepDays` | `trash.go:207` |
| `tr.note` | `trash.go:199` |
| `tr.noteExpired` | `trash.go:201` |
| `versions.restored` | `app.go:1568` |
| `win.noteAppendix` | `windows.go:544` |

## 4. 新增 key 四语言取值（112 个）

| key | zh-Hans | en | ja | ar |
| --- | --- | --- | --- | --- |
| `ap.codeHighlight` | 代码高亮 | Syntax highlight | コードハイライト | تلوين التعليمات البرمجية |
| `ap.themeNight` | 夜色 | Night | 夜 | ليلي |
| `ap.themePaper` | 纸感 | Paper | 紙 | ورقي |
| `app.confirmFailed` | 确认失败：{{.Error}} | Confirmation failed: {{.Error}} | 確認失敗: {{.Error}} | فشل التأكيد: {{.Error}} |
| `app.countDocs` | {{.Count}} 篇文档 | {{.Count}} notes | {{.Count}} 件のドキュメント | {{.Count}} مستندًا |
| `app.countResults` | {{.Count}} 个结果 | {{.Count}} results | {{.Count}} 件の結果 | {{.Count}} نتيجة |
| `app.done` | 完成 | Done | 完了 | تم |
| `app.dtOpenFailed` | 数据表读取失败：{{.Error}} | Failed to open data table: {{.Error}} | データテーブルを開けません: {{.Error}} | فشل فتح جدول البيانات: {{.Error}} |
| `app.dtReloaded` | 外部已修改 CSV，已按磁盘内容重新加载 | CSV changed externally; reloaded from disk | 外部で CSV が変更され、ディスク内容を再読込しました | تم تعديل CSV خارجيًا؛ أعيد التحميل من القرص |
| `app.edit` | 编辑 | Edit | 編集 | تحرير |
| `app.exportHTMLTitle` | 导出 HTML | Export HTML | HTML をエクスポート | تصدير HTML |
| `app.exportedHTML` | 已导出 HTML | HTML exported | HTML をエクスポートしました | تم تصدير HTML |
| `app.findPlaceholder` | 查找 | Find | 検索 | بحث |
| `app.findRegexLabel` | 正则查找 | Regex | 正規表現 | regex |
| `app.historyLoadFailed` | 读取历史失败：{{.Error}} | Failed to load history: {{.Error}} | 履歴の読込失敗: {{.Error}} | فشل تحميل السجل: {{.Error}} |
| `app.mdSourceEditing` | Markdown 源码编辑 · 直接写回原文，不做富文本规范化 | Markdown source editing · writes back to the source as-is, no rich-text normalization | Markdown ソース編集 · 原文へ直接書き戻し、リッチテキスト正規化なし | تحرير مصدر Markdown · يُكتب في المصدر مباشرةً دون تطبيع النص المنسق |
| `app.mdSourceReadonly` | Markdown 源码 · 只读；切到编辑可无损修改 | Markdown source · read-only; switch to edit to modify losslessly | Markdown ソース · 読み取り専用。編集へ切り替えで无损編集可能 | مصدر Markdown · للقراءة فقط؛ بدّل إلى التحرير للتعديل دون فقدان |
| `app.noMatch` | 没有匹配 | No match | 一致なし | لا يوجد تطابق |
| `app.openButton` | 打开 | Open | 開く | فتح |
| `app.openFolderTitle` | 打开文件夹 | Open folder | フォルダを開く | فتح مجلد |
| `app.outlineCollapse` | 收起大纲 | Collapse outline | アウトラインを閉じる | طي المخطط |
| `app.regexError` | 正则错误：{{.Error}} | Regex error: {{.Error}} | 正規表現エラー: {{.Error}} | خطأ في regex: {{.Error}} |
| `app.replacePlaceholder` | 替换为 | Replace with | 置換後 | استبدال بـ |
| `app.restoreConfirmMessage` | 当前内容会先保存为一个历史快照，然后被这个版本覆盖。 | The current content is saved as a snapshot before this version overwrites it. | 現在の内容はこのバージョンで上書きされる前にスナップショットとして保存されます。 | يُحفظ المحتوى الحالي كلقطة قبل أن يستبدله هذا الإصدار. |
| `app.restoreFailed` | 恢复失败：{{.Error}} | Restore failed: {{.Error}} | 復元失敗: {{.Error}} | فشلت الاستعادة: {{.Error}} |
| `app.restoreSaveFailed` | 当前内容保存失败，未恢复 | Failed to save current content; not restored | 現在の内容を保存できず、復元しませんでした | فشل حفظ المحتوى الحالي؛ لم يتم الاستعادة |
| `app.snapshotReadFailed` | 读取快照失败：{{.Error}} | Failed to read snapshot: {{.Error}} | スナップショット読込失敗: {{.Error}} | فشل قراءة اللقطة: {{.Error}} |
| `app.xmlParseFailed` | DocxXML 解析失败：{{.Error}} | Failed to parse DocxXML: {{.Error}} | DocxXML 解析失敗: {{.Error}} | فشل تحليل DocxXML: {{.Error}} |
| `cli.help.agent` | 用法: gedit agent run <动作> [--dry-run\|--apply] [--args '<json>']<br><br>内置动作（不依赖外部模型 API）:<br>  read-doc        读文档      参数: path<br>  search-library  搜索库      参数: query<br>  replace-text    替换文本    参数: path, old, new<br>  new-doc         新建文档    参数: path, title, body<br>  insert-block    插入块      参数: path, text<br>  organize-tags   整理标签    参数: path<br><br>默认 dry-run 只预览受影响文件与变更片段，不写盘；--apply 经原子写与<br>版本快照落盘，并追加到 .gedit/agent-log.jsonl 历史。<br> | Usage: gedit agent run <action> [--dry-run\|--apply] [--args '<json>']<br><br>Built-in actions (no external model API needed):<br>  read-doc        Read document   arg: path<br>  search-library  Search library  arg: query<br>  replace-text    Replace text    args: path, old, new<br>  new-doc         New document    args: path, title, body<br>  insert-block    Insert block    args: path, text<br>  organize-tags   Organize tags   arg: path<br><br>By default dry-run previews affected files and hunks without writing; --apply<br>writes through an atomic save with a version snapshot, and appends to the<br>.gedit/agent-log.jsonl history.<br> | 使い方: gedit agent run <アクション> [--dry-run\|--apply] [--args '<json>']<br><br>内蔵アクション（外部モデル API 不要）:<br>  read-doc        ドキュメント読取  引数: path<br>  search-library  ライブラリ検索  引数: query<br>  replace-text    テキスト置換    引数: path, old, new<br>  new-doc         新規ドキュメント 引数: path, title, body<br>  insert-block   ブロック挿入    引数: path, text<br>  organize-tags   タグ整理        引数: path<br><br>既定は dry-run で影響ファイルと差分プレビューのみ、書き込みなし。--apply は<br>原子書き込みとバージョンスナップショットで保存し、.gedit/agent-log.jsonl 履歴に追記します。<br> | Usage: gedit agent run <action> [--dry-run\|--apply] [--args '<json>']<br><br>إجراءات مدمجة (بدون الحاجة إلى نموذج خارجي):<br>  read-doc        قراءة مستند   الوسيط: path<br>  search-library  بحث في المكتبة الوسيط: query<br>  replace-text    استبدال نص    الوسائط: path, old, new<br>  new-doc         مستند جديد    الوسائط: path, title, body<br>  insert-block    إدراج كتلة    الوسائط: path, text<br>  organize-tags   تنظيم الوسوم  الوسيط: path<br><br>الافتراضي dry-run يعاين الملفات والقطع المتأثرة دون كتابة؛ --apply يكتب عبر حفظ ذري مع<br>لقطة إصدار، ويضيف السجل إلى .gedit/agent-log.jsonl.<br> |
| `cli.help.attachments` | 用法:<br>  gedit attachments unused [--json]<br>      列出未被任何文档引用的附件：相对路径、大小、修改时间、引用它的文档。<br>  gedit attachments clean [--apply] [--dry-run]<br>      默认仅预览（dry-run）；--apply 把未引用附件移入 .gedit/trash/attachments-<时间戳>/，<br>      写 manifest.json（原路径、大小、SHA-256），删除前先写一份安全快照；可撤销。<br>  gedit attachments undo [回收站名称]<br>      撤销最近一次（或指定名称）清理，把附件按 manifest 移回原处；目标已存在则拒绝覆盖。<br>  gedit attachments list<br>      列出历史清理记录：名称、文件数、字节数、时间。<br> | Usage:<br>  gedit attachments unused [--json]<br>      List attachments referenced by no document: rel path, size, mtime, referencing docs.<br>  gedit attachments clean [--apply] [--dry-run]<br>      Preview only by default (dry-run); --apply moves unreferenced attachments<br>      to .gedit/trash/attachments-<timestamp>/ and writes manifest.json<br>      (original path, size, SHA-256) after a safety snapshot; undoable.<br>  gedit attachments undo [trash-name]<br>      Undo the latest (or named) cleanup, restoring attachments per manifest;<br>      refuses to overwrite an existing target.<br>  gedit attachments list<br>      List past cleanups: name, file count, bytes, time.<br> | 使い方:<br>  gedit attachments unused [--json]<br>      どのドキュメントからも参照されていない添付を一覧: 相対パス、サイズ、更新時刻、参照ドキュメント。<br>  gedit attachments clean [--apply] [--dry-run]<br>      既定はプレビューのみ（dry-run）。--apply は未参照添付を<br>      .gedit/trash/attachments-<タイムスタンプ>/ へ移動し、manifest.json<br>      （元パス、サイズ、SHA-256）を安全スナップショット後に書き出します。元に戻せます。<br>  gedit attachments undo [ゴミ箱名]<br>      直近（または指定名）の整理を取り消し、manifest に従い添付を復元。<br>      先が存在する場合は上書きしません。<br>  gedit attachments list<br>      過去の整理記録を一覧: 名前、ファイル数、バイト数、時刻。<br> | Usage:<br>  gedit attachments unused [--json]<br>      عرض المرفقات التي لا تشير إليها أي وثيقة: المسار النسبي، الحجم، وقت التعديل، الوثائق المرجعية.<br>  gedit attachments clean [--apply] [--dry-run]<br>      المعاينة فقط افتراضيًا (dry-run)؛ --apply ينقل المرفقات غير المرجعية إلى<br>      .gedit/trash/attachments-<timestamp>/ ويكتب manifest.json<br>      (المسار الأصلي، الحجم، SHA-256) بعد لقطة أمان؛ يمكن التراجع.<br>  gedit attachments undo [trash-name]<br>      التراجع عن آخر تنظيف (أو المسمى)، واستعادة المرفقات حسب manifest؛<br>      يرفض الكتابة فوق هدف موجود.<br>  gedit attachments list<br>      عرض سجلات التنظيف السابقة: الاسم، عدد الملفات، البايتات، الوقت.<br> |
| `cli.help.backlinks` | 用法: gedit backlinks <相对路径><br><br>列出库内引用该文档的来源文档，复用 [[标题]]、[[路径]]、[[标题\|别名]]<br>链接规则。每行: 来源相对路径: 上下文摘要。<br> | Usage: gedit backlinks <rel><br><br>List library documents linking to this one, following [[title]], [[path]] and<br>[[title\|alias]] link rules. Each line: source rel path: context excerpt.<br> | 使い方: gedit backlinks <相対パス><br><br>このドキュメントへの参照元を一覧。[[タイトル]]、[[パス]]、[[タイトル\|別名]] の<br>リンク規則に対応。各行: 参照元相対パス: 前抜粋。<br> | Usage: gedit backlinks <rel><br><br>عرض المستندات في المكتبة التي ترتبط بهذا المستند، وفق قواعد الوصلات [[title]] و[[path]]<br>و[[title\|alias]]. كل سطر: مسار المصدر النسبي: مقتطف السياق.<br> |
| `cli.help.backup` | 用法: gedit backup <子命令><br><br>  backup mirror <目标目录> [--apply\|--dry-run] [--include-meta] [--prune] [--force]<br>                                增量复制库为镜像；清单 .gedit-mirror.json 记录<br>                                sha256 + 大小 + mtime。默认 dry-run，--apply 才写盘；<br>                                --prune 删除目标中已不存在的文件；--force 允许覆盖<br>                                非空非镜像目录。<br>  backup git --init             在库根初始化 git 仓库并写入 .gitignore<br>  backup git --commit           提交一次快照（message: snapshot <时间>）<br>  backup git --status            汇报未提交变更；系统无 git 时提示改用 mirror<br> | Usage: gedit backup <subcommand><br><br>  backup mirror <target> [--apply\|--dry-run] [--include-meta] [--prune] [--force]<br>                                Copy the library incrementally into a mirror;<br>                                .gedit-mirror.json records sha256 + size + mtime.<br>                                Dry-run by default; --apply writes; --prune removes<br>                                target files no longer in source; --force allows<br>                                overwriting a non-empty non-mirror directory.<br>  backup git --init             Init a git repo at the library root and write .gitignore<br>  backup git --commit           Commit a snapshot (message: snapshot <time>)<br>  backup git --status            Report uncommitted changes; suggests mirror when git is absent<br> | 使い方: gedit backup <サブコマンド><br><br>  backup mirror <対象ディレクトリ> [--apply\|--dry-run] [--include-meta] [--prune] [--force]<br>                                ライブラリを増分ミラーコピー。.gedit-mirror.json に<br>                                sha256 + サイズ + mtime を記録。既定 dry-run、--apply で書込み。<br>                                --prune は対象から不在ファイルを削除、--force は<br>                                空でない非ミラーディレクトリの上書きを許可します。<br>  backup git --init             ライブラリルートに git リポジトリを初期化し .gitignore を書く<br>  backup git --commit           スナップショットをコミット（message: snapshot <時刻>）<br>  backup git --status           未コミット変更を報告。git 不在時は mirror を案内します<br> | Usage: gedit backup <subcommand><br><br>  backup mirror <target> [--apply\|--dry-run] [--include-meta] [--prune] [--force]<br>                                نسخ المكتبة إلى مرآة بشكل تدريجي؛ يسجل .gedit-mirror.json<br>                                sha256 + الحجم + mtime. dry-run افتراضيًا؛ --apply يكتب؛<br>                                --prune يزيل ملفات الهدف غير الموجودة في المصدر؛ --force يسمح<br>                                بالكتابة فوق مجلد غير فارغ وغير مرآة.<br>  backup git --init             تهيئة مستودع git في جذر المكتبة وكتابة .gitignore<br>  backup git --commit           لقطة Commit (الرسالة: snapshot <time>)<br>  backup git --status           تقرير التغييرات غير الملتزمة؛ يقترح mirror عند غياب git<br> |
| `cli.help.cat` | 用法: gedit cat <相对路径><br><br>输出文档内容: .md / .markdown 原样输出；.xml 输出 docxml.ToMarkdown<br>得到的 Markdown。文档未找到退出 1。<br> | Usage: gedit cat <rel><br><br>Print document content: .md / .markdown as-is; .xml prints the Markdown from<br>docxml.ToMarkdown. Exit 1 when the document is not found.<br> | 使い方: gedit cat <相対パス><br><br>ドキュメント内容を出力: .md / .markdown はそのまま、.xml は docxml.ToMarkdown の<br>Markdown を出力。ドキュメント未検出で終了 1。<br> | Usage: gedit cat <rel><br><br>طباعة محتوى المستند: .md / .markdown كما هو؛ .xml يطبع Markdown من docxml.ToMarkdown.<br>خروج 1 إذا لم يوجد المستند.<br> |
| `cli.help.comment` | 用法:<br>  gedit comment list <文档> [--state open\|resolved\|all] [--json]<br>      列出评论；--state 筛选未解决 / 已解决 / 全部（默认 open）。<br>  gedit comment add <文档> --body "文本" [--author 名字] [--quote "原文"] [--block N]<br>      新建评论。--quote 引用原文（复用块索引 + 引文 + QuoteHash 的<br>      Hit / Relocated / Orphan 三级锚点）；--block N 直接给定块索引；<br>      都不给则为全文评论。<br>  gedit comment reply <文档> <评论id> --body "文本" [--author 名字]<br>      回复一条已有评论。<br>  gedit comment resolve <文档> <评论id><br>      把评论标记为已解决。<br>  gedit comment reopen <文档> <评论id><br>      重新打开一条已解决的评论。<br>  gedit comment delete <文档> <评论id> [--yes]<br>      删除评论；不加 --yes 只预览将删除什么并以退出码 1 结束。<br>  gedit comment react <文档> <评论id> <emoji><br>      切换当前读者对该评论的表情反应（再次点击取消）。<br><br>评论 id 与 GUI、sidecar / XML 中的 id 完全一致；写盘走原子写与版本快照。<br> | Usage:<br>  gedit comment list <doc> [--state open\|resolved\|all] [--json]<br>      List comments; --state filters open / resolved / all (default open).<br>  gedit comment add <doc> --body "text" [--author name] [--quote "quote"] [--block N]<br>      Add a comment. --quote references the original text (reuses block index +<br>      quote + QuoteHash Hit / Relocated / Orphan anchors); --block N sets the block<br>      index directly; neither means a whole-page comment.<br>  gedit comment reply <doc> <comment-id> --body "text" [--author name]<br>      Reply to an existing comment.<br>  gedit comment resolve <doc> <comment-id><br>      Mark a comment resolved.<br>  gedit comment reopen <doc> <comment-id><br>      Reopen a resolved comment.<br>  gedit comment delete <doc> <comment-id> [--yes]<br>      Delete a comment; without --yes only previews what would be deleted and exits 1.<br>  gedit comment react <doc> <comment-id> <emoji><br>      Toggle the current reader's emoji reaction (click again to cancel).<br><br>Comment ids match the GUI, sidecar and XML ids; writes go through atomic save and version snapshots.<br> | 使い方:<br>  gedit comment list <ドキュメント> [--state open\|resolved\|all] [--json]<br>      コメントを一覧。--state で未解決 / 解決済み / 全てを絞り込み（既定 open）。<br>  gedit comment add <ドキュメント> --body "本文" [--author 名前] [--quote "引用"] [--block N]<br>      コメントを新規追加。--quote は原文を引用（ブロック索引 + 引文 + QuoteHash の<br>      Hit / Relocated / Orphan アンカーを再利用）。--block N はブロック索引を直接指定。<br>      どちらもなしはページ全体コメント。<br>  gedit comment reply <ドキュメント> <コメントid> --body "本文" [--author 名前]<br>      既存コメントに返信します。<br>  gedit comment resolve <ドキュメント> <コメントid><br>      コメントを解決済みにします。<br>  gedit comment reopen <ドキュメント> <コメントid><br>      解決済みコメントを再開します。<br>  gedit comment delete <ドキュメント> <コメントid> [--yes]<br>      コメントを削除。--yes なしは削除対象をプレビューし終了コード 1 で終えます。<br>  gedit comment react <ドキュメント> <コメントid> <emoji><br>      現在の読者の絵文字リアクションを切り替え（再クリックで取消）。<br><br>コメント id は GUI・sidecar・XML の id と完全一致。書込みは原子書き込みとバージョンスナップショットを通ります。<br> | Usage:<br>  gedit comment list <doc> [--state open\|resolved\|all] [--json]<br>      عرض التعليقات؛ --state يصفّح مفتوحة / محلولة / الكل (افتراضي open).<br>  gedit comment add <doc> --body "text" [--author name] [--quote "quote"] [--block N]<br>      إضافة تعليق. --quote يشير إلى النص الأصلي (يعيد استخدام فهرس الكتلة +<br>      الاقتباس + مرساة QuoteHash Hit / Relocated / Orphan)؛ --block N يحدد فهرس الكتلة مباشرة؛<br>      دون كليهما يكون تعليقًا على الصفحة بأكملها.<br>  gedit comment reply <doc> <comment-id> --body "text" [--author name]<br>      الرد على تعليق موجود.<br>  gedit comment resolve <doc> <comment-id><br>      وضع علامة حل على التعليق.<br>  gedit comment reopen <doc> <comment-id><br>      إعادة فتح تعليق محلول.<br>  gedit comment delete <doc> <comment-id> [--yes]<br>      حذف تعليق؛ بدون --yes يعاين فقط ما سيُحذف ويخرج بالرمز 1.<br>  gedit comment react <doc> <comment-id> <emoji><br>      تبديل تفاعل الرموز التعبيرية للقارئ الحالي (انقر مرة أخرى للإلغاء).<br><br>معرفات التعليقات مطابقة لواجهة GUI والجانب الجانبي و XML؛ الكتابة تمر عبر حفظ ذري ولقطات إصدار.<br> |
| `cli.help.export` | 用法: gedit export <相对路径> --format html\|md --out <文件><br><br>html 导出独立 HTML 文档（复用 internal/export）；md 导出规范化 Markdown<br>副本：.xml 先转为 Markdown，.md 统一换行符。--out 必填。<br> | Usage: gedit export <rel> --format html\|md --out <file><br><br>html exports a standalone HTML document (reuses internal/export); md exports a<br>normalized Markdown copy: .xml converted to Markdown first, .md line endings<br>normalized. --out is required.<br> | 使い方: gedit export <相対パス> --format html\|md --out <ファイル><br><br>html はスタンドアロン HTML を出力（internal/export を再利用）。md は正規化<br>Markdown コピーを出力: .xml は Markdown 変換後、.md は改行を統一。--out 必須です。<br> | Usage: gedit export <rel> --format html\|md --out <file><br><br>html يصدّر مستند HTML مستقلًا (يعيد استخدام internal/export)؛ md يصدّر نسخة Markdown<br>منسقة: .xml يحوَّل إلى Markdown أولًا، .md تُوحَّد نهايات الأسطر. --out مطلوب.<br> |
| `cli.help.font` | 用法: gedit font <子命令><br><br>子命令:<br>  font list                      列出 curated 字体并标注是否含中日韩字形（CJK）<br>  font download <noto-sans-sc\|noto-serif-sc><br>                                 下载中文字体到用户字体目录；已存在则跳过；<br>                                 可用 GEDIT_FONT_DIR 覆盖目标目录。<br> | Usage: gedit font <subcommand><br><br>Subcommands:<br>  font list                      List curated fonts and whether CJK glyphs are included<br>  font download <noto-sans-sc\|noto-serif-sc><br>                                 Download a Chinese font into the user font dir;<br>                                 skip when already present; GEDIT_FONT_DIR overrides the target dir.<br> | 使い方: gedit font <サブコマンド><br><br>サブコマンド:<br>  font list                      厳選フォントを一覧し、CJK 字形の有無を表示<br>  font download <noto-sans-sc\|noto-serif-sc><br>                                 中国語フォントをユーザーフォント目录へダウンロード。<br>                                 既存ならスキップ。GEDIT_FONT_DIR で対象目录を上書き可能。<br> | Usage: gedit font <subcommand><br><br>الأوامر الفرعية:<br>  font list                      عرض الخطوط المنتقاة وما إذا كانت تتضمن حروف CJK<br>  font download <noto-sans-sc\|noto-serif-sc><br>                                 تنزيل خط صيني إلى دليل خطوط المستخدم؛<br>                                 يتخطى إذا كان موجودًا؛ GEDIT_FONT_DIR يتجاوز دليل الهدف.<br> |
| `cli.help.import` | 用法: gedit import <来源> [参数]<br><br>子命令:<br>  import siyuan <思源工作空间> --dest <库> [--dry-run\|--apply] [--json]<br>                                把 .sy 块树转换为 Markdown 导入目标库；<br>                                默认 dry-run 只统计预览，--apply 才写盘并生成报告。<br> | Usage: gedit import <source> [args]<br><br>Subcommands:<br>  import siyuan <siyuan-workspace> --dest <library> [--dry-run\|--apply] [--json]<br>                                Convert .sy block trees to Markdown and import into the<br>                                target library; dry-run stats preview by default; --apply writes and generates a report.<br> | 使い方: gedit import <来源> [引数]<br><br>サブコマンド:<br>  import siyuan <思源ワークスペース> --dest <ライブラリ> [--dry-run\|--apply] [--json]<br>                                .sy ブロックツリーを Markdown へ変換し対象ライブラリへインポート。<br>                                既定 dry-run は統計プレビューのみ、--apply で書込みとレポート生成。<br> | Usage: gedit import <source> [args]<br><br>الأوامر الفرعية:<br>  import siyuan <siyuan-workspace> --dest <library> [--dry-run\|--apply] [--json]<br>                                تحويل أشجار كتل .sy إلى Markdown واستيرادها إلى المكتبة الهدف؛<br>                                dry-run إحصائيات معاينة افتراضيًا؛ --apply يكتب ويولّد تقريرًا.<br> |
| `cli.help.ls` | 用法: gedit ls [--all] [路径]<br><br>列出库内文档，按相对路径升序，每行: 相对路径	类型	大小（字节）。<br>默认隐藏不支持的类型；--all 一并列出。<br>可选路径只列出该目录（含子目录）下的文档。<br> | Usage: gedit ls [--all] [path]<br><br>List library documents sorted by rel path; each line: rel path<TAB>type<TAB>size<br>(bytes). Unsupported types are hidden by default; --all lists them too. An<br>optional path lists only documents under that directory (recursive).<br> | 使い方: gedit ls [--all] [パス]<br><br>ライブラリ内ドキュメントを相対パス昇順で一覧。各行: 相対パス<TAB>型<TAB>サイズ<br>（バイト）。未対応型は既定で非表示、--all で一覧します。省略パスではそのディレクトリ配下<br>（再帰）のみ出力します。<br> | Usage: gedit ls [--all] [path]<br><br>عرض مستندات المكتبة مرتبة بالمسار النسبي؛ كل سطر: المسار النسبي<TAB>النوع<TAB>الحجم<br>(بايت). الأنواع غير المدعومة مخفية افتراضيًا؛ --all يعرضها أيضًا. مسار اختياري يقتصر<br>على المستندات تحت ذلك المجلد (تضمينيًا).<br> |
| `cli.help.mcp` | 用法: gedit mcp <子命令><br><br>子命令:<br>  mcp list                      列出配置的 MCP 服务器、连接状态与工具数量<br>  mcp call <服务器> <工具> --args '<json>'<br>                                调用服务器工具，参数为 JSON 对象<br>  mcp serve                     以 stdio 模式把 Gedit 作为当前库的 MCP 服务器运行<br><br>全局 --json 输出结构化结果；外部工具返回内容一律按不可信文本展示。<br> | Usage: gedit mcp <subcommand><br><br>Subcommands:<br>  mcp list                      List configured MCP servers, connection state and tool counts<br>  mcp call <server> <tool> --args '<json>'<br>                                Call a server tool; args are a JSON object<br>  mcp serve                     Run Gedit as an MCP stdio server against the current library<br><br>Global --json outputs structured results; content returned by external tools is always shown as untrusted text.<br> | 使い方: gedit mcp <サブコマンド><br><br>サブコマンド:<br>  mcp list                      設定済み MCP サーバー、接続状態、ツール数を一覧<br>  mcp call <サーバー> <ツール> --args '<json>'<br>                                サーバーツールを呼び出し。引数は JSON オブジェクト<br>  mcp serve                     現在のライブラリに対し MCP stdio サーバーとして Gedit を実行<br><br>グローバル --json は構造化結果を出力。外部ツールの返却内容は常に信頼できないテキストとして表示します。<br> | Usage: gedit mcp <subcommand><br><br>الأوامر الفرعية:<br>  mcp list                      عرض خوادم MCP المُعدَّة وحالة الاتصال وعدد الأدوات<br>  mcp call <server> <tool> --args '<json>'<br>                                استدعاء أداة خادم؛ الوسائط كائن JSON<br>  mcp serve                     تشغيل Gedit كخادم MCP عبر stdio مقابل المكتبة الحالية<br><br>--json العام ينتج نتائج منظمة؛ محتوى الأدوات الخارجية يُعرض دائمًا كنص غير موثوق.<br> |
| `cli.help.migrate` | 用法: gedit migrate [--dry-run \| --apply]<br><br>检查旧版库结构并输出逐项迁移计划（默认 dry-run）：<br>  - 回收站索引缺字段（original / deleted_at）<br>  - 版本快照旧命名（.quiet / .xml / .dat / .snapshot → .snap / .name）<br>  - session.json 旧单窗格式 → tabs + active 结构<br>  - 数据表元数据旧字段（columns / sortCol / 字符串 fields）<br>  - settings.json 缺少新字段（用默认值补全）<br><br>--apply     执行迁移：先把受影响文件备份到 .gedit/migrate-backup-<时间戳>/，<br>            再原子改写；不加 --apply 时只打印计划，不写盘。<br> | Usage: gedit migrate [--dry-run \| --apply]<br><br>Inspect the old library layout and print a per-item migration plan (dry-run by default):<br>  - Trash index missing fields (original / deleted_at)<br>  - Old snapshot naming (.quiet / .xml / .dat / .snapshot → .snap / .name)<br>  - Old single-window session.json format → tabs + active structure<br>  - Old data-table metadata fields (columns / sortCol / string fields)<br>  - settings.json missing new fields (filled with defaults)<br><br>--apply     Run the migration: back up affected files to<br>            .gedit/migrate-backup-<timestamp>/ first, then rewrite atomically;<br>            without --apply only print the plan, no writes.<br> | 使い方: gedit migrate [--dry-run \| --apply]<br><br>旧ライブラリ構造を調べ、項目ごとの移行計画を出力（既定 dry-run）:<br>  - ゴミ箱索引の欠落フィールド（original / deleted_at）<br>  - 旧スナップショット命名（.quiet / .xml / .dat / .snapshot → .snap / .name）<br>  - 旧単一ウィンドウ session.json 形式 → tabs + active 構造<br>  - 旧データテーブルメタデータフィールド（columns / sortCol / 文字列 fields）<br>  - settings.json の新フィールド欠落（既定値で補完）<br><br>--apply     移行を実行: 影響ファイルを .gedit/migrate-backup-<タイムスタンプ>/ に<br>            バックアップ後、原子的に書き換えます。--apply なしは計画印刷のみ、書込みなし。<br> | Usage: gedit migrate [--dry-run \| --apply]<br><br>فحص بنية المكتبة القديمة وطباعة خطة ترحيل لكل عنصر (dry-run افتراضيًا):<br>  - حقول فهرس السلة المفقودة (original / deleted_at)<br>  - تسمية اللقطات القديمة (.quiet / .xml / .dat / .snapshot → .snap / .name)<br>  - صيغة session.json أحادية النافذة القديمة → بنية tabs + active<br>  - حقول بيانات الجدول القديمة (columns / sortCol / حقول نصية)<br>  - حقول settings.json الجديدة المفقودة (تُملأ بالقيم الافتراضية)<br><br>--apply     تنفيذ الترحيل: نسخ الملفات المتأثرة إلى<br>            .gedit/migrate-backup-<timestamp>/ أولًا، ثم إعادة الكتابة ذريًا؛<br>            بدون --apply يُطبع التخطيط فقط دون كتابة.<br> |
| `cli.help.mv` | 用法: gedit mv <来源> <目标><br><br>重命名或移动库内文档。目标未给扩展名时保留来源扩展名；目标已存在<br>报错且不覆盖；路径包含 .. 或为绝对路径视为用法错误退出 2。<br> | Usage: gedit mv <src> <dst><br><br>Rename or move a library document. When the destination omits an extension the<br>source extension is kept; an existing destination fails without overwrite; a path<br>containing .. or an absolute path is a usage error (exit 2).<br> | 使い方: gedit mv <元> <先><br><br>ライブラリ内ドキュメントを名前変更・移動。先に拡張子がなければ元の拡張子を保持。<br>先が既存なら上書きせずエラー。.. を含むパスまたは絶対パスは使用法エラー（終了 2）です。<br> | Usage: gedit mv <src> <dst><br><br>إعادة تسمية أو نقل مستند داخل المكتبة. عندما يغفل الهدف الامتداد يُحتفظ بامتداد المصدر؛<br>يفشل إذا كان الهدف موجودًا دون overwrite؛ المسار الذي يحتوي .. أو المطلق هو خطأ استخدام (خروج 2).<br> |
| `cli.help.new` | 用法: gedit new <相对路径> [--title T]<br><br>创建新 Markdown 文档。未给扩展名时补 .md；默认标题为文件名，正文:<br># <标题><br>文档已存在退出 1；路径包含 .. 或为绝对路径视为用法错误退出 2。<br> | Usage: gedit new <rel> [--title T]<br><br>Create a new Markdown document. Extension defaults to .md; the title defaults to<br>the file name, body:<br># <title><br>Exit 1 if it exists; a path with .. or an absolute path is a usage error (exit 2).<br> | 使い方: gedit new <相対パス> [--title T]<br><br>新規 Markdown ドキュメントを作成。拡張子既定 .md、タイトル既定はファイル名、本文:<br># <タイトル><br>既存なら終了 1。.. を含むパスまたは絶対パスは使用法エラー（終了 2）です。<br> | Usage: gedit new <rel> [--title T]<br><br>إنشاء مستند Markdown جديد. الامتداد الافتراضي .md؛ العنوان الافتراضي اسم الملف، الجسم:<br># <title><br>خروج 1 إذا كان موجودًا؛ المسار الذي يحتوي .. أو المطلق هو خطأ استخدام (خروج 2).<br> |
| `cli.help.open` | 用法: gedit open <相对路径><br><br>打印文档绝对路径，并提示用 GUI 打开；命令本身不启动图形界面。<br> | Usage: gedit open <rel><br><br>Print the document's absolute path and hint to open it in the GUI; the command<br>itself does not launch the graphical interface.<br> | 使い方: gedit open <相対パス><br><br>ドキュメントの絶対パスを出力し、GUI で開く旨を案内します。コマンド自体は<br>グラフィカル界面を起動しません。<br> | Usage: gedit open <rel><br><br>طباعة المسار المطلق للمستند وتلميح فتحه في الواجهة الرسومية؛ الأمر نفسه لا يطلق<br>الواجهة الرسومية.<br> |
| `cli.help.outline` | 用法: gedit outline <相对路径><br><br>按标题层级输出大纲：缩进反映层级，行号为源文件中的 1-based 行号。<br>Markdown 跳过 front matter 与代码块；DocxXML 识别 h1–h6。<br> | Usage: gedit outline <rel><br><br>Print the heading outline: indentation shows level, line numbers are 1-based<br>in the source file. Markdown skips front matter and code blocks; DocxXML recognizes h1–h6.<br> | 使い方: gedit outline <相対パス><br><br>見出し階層でアウトラインを出力。インデントが階層、行番号はソースの 1-based 行番号。<br>Markdown は front matter とコードブロックを除外、DocxXML は h1–h6 を認識します。<br> | Usage: gedit outline <rel><br><br>طباقة مخطط العناوين: المسافة البادئة تعكس المستوى، وأرقام الأسطر تبدأ من 1 في المصدر.<br>يتخطى Markdown front matter وكتل التعليمات؛ ويعرف DocxXML h1–h6.<br> |
| `cli.help.plugin` | 用法: gedit plugin install <claude\|codex> [--print\|--write]<br><br>把 Gedit 注册为外部客户端的 MCP 服务器：<br>  plugin install claude [--config .mcp.json] [--print]<br>                                合并写入 .mcp.json（保留其它服务器）；<br>                                --print 只打印片段，不写文件。<br>  plugin install codex [--write]<br>                                打印 ~/.codex/config.toml 片段与 AGENTS.md<br>                                建议块；--write 才落盘，默认只打印。<br><br>注册后重启对应客户端即可看到 Gedit 工具。<br> | Usage: gedit plugin install <claude\|codex> [--print\|--write]<br><br>Register Gedit as an MCP server for an external client:<br>  plugin install claude [--config .mcp.json] [--print]<br>                                Merge into .mcp.json (keep other servers);<br>                                --print only prints the snippet, no file write.<br>  plugin install codex [--write]<br>                                Print the ~/.codex/config.toml snippet and the AGENTS.md<br>                                suggested block; --write persists, print-only by default.<br><br>Restart the client after registration to see Gedit tools.<br> | 使い方: gedit plugin install <claude\|codex> [--print\|--write]<br><br>Gedit を外部クライアントの MCP サーバーとして登録:<br>  plugin install claude [--config .mcp.json] [--print]<br>                                .mcp.json にマージ（他サーバーを保持）。<br>                                --print は断片を印刷するのみ、ファイル書込みなし。<br>  plugin install codex [--write]<br>                                ~/.codex/config.toml 断片と AGENTS.md 推奨ブロックを印刷。<br>                                --write で永続化、既定は印刷のみ。<br><br>登録後、クライアントを再起動すると Gedit ツールが表示されます。<br> | Usage: gedit plugin install <claude\|codex> [--print\|--write]<br><br>تسجيل Gedit كخادم MCP لعميل خارجي:<br>  plugin install claude [--config .mcp.json] [--print]<br>                                الدمج في .mcp.json (مع الاحتفاظ بالخوادم الأخرى)؛<br>                                --print يطبع المقطع فقط دون كتابة ملف.<br>  plugin install codex [--write]<br>                                طباعة مقطع ~/.codex/config.toml وكتلة AGENTS.md<br>                                المقترحة؛ --write يثبت، والطباعة فقط افتراضيًا.<br><br>أعد تشغيل العميل بعد التسجيل لرؤية أدوات Gedit.<br> |
| `cli.help.prefs` | 用法: gedit prefs [子命令] [参数]<br><br> prefs                          列出全部偏好（--json 输出对象）<br> prefs get <key>                读取一个偏好的当前值<br> prefs set <key> <value>        写入一个偏好；非法值回退到默认值<br><br>键名与 settings.json 字段一一对应：<br> theme fontSize lineHeight pageWidth typewriter paragraphFocus<br> uiFont bodyFont monoFont highlightFollowTheme versionRetention<br> versionMinIntervalSec trashRetentionDays author spellCheck spellLang<br> vimKeys vimClipboard childPages language<br> autoSaveMs smartPunctuation tabWidth softWrap pastePlainText<br> autoPair codeWrapIndent bodyZoom<br> | Usage: gedit prefs [subcommand] [args]<br><br> prefs                          List all preferences (--json outputs an object)<br> prefs get <key>                Read the current value of one preference<br> prefs set <key> <value>        Write a preference; invalid values fall back to the default<br><br>Keys map one-to-one to settings.json fields:<br> theme fontSize lineHeight pageWidth typewriter paragraphFocus<br> uiFont bodyFont monoFont highlightFollowTheme versionRetention<br> versionMinIntervalSec trashRetentionDays author spellCheck spellLang<br> vimKeys vimClipboard childPages language<br> autoSaveMs smartPunctuation tabWidth softWrap pastePlainText<br> autoPair codeWrapIndent bodyZoom<br> | 使い方: gedit prefs [サブコマンド] [引数]<br><br> prefs                          全偏好を一覧（--json はオブジェクト出力）<br> prefs get <key>                ある偏好の現在値を読む<br> prefs set <key> <value>        偏好を書込み。不正値は既定値へフォールバック<br><br>キー名は settings.json フィールドと一対一対応:<br> theme fontSize lineHeight pageWidth typewriter paragraphFocus<br> uiFont bodyFont monoFont highlightFollowTheme versionRetention<br> versionMinIntervalSec trashRetentionDays author spellCheck spellLang<br> vimKeys vimClipboard childPages language<br> autoSaveMs smartPunctuation tabWidth softWrap pastePlainText<br> autoPair codeWrapIndent bodyZoom<br> | Usage: gedit prefs [subcommand] [args]<br><br> prefs                          عرض كل التفضيلات (--json كائن)<br> prefs get <key>                قراءة القيمة الحالية لتفضيل واحد<br> prefs set <key> <value>        كتابة تفضيل؛ القيم غير الصالحة تتراجع للافتراضي<br><br>المفاتيح تقابل حقول settings.json واحدًا لواحد:<br> theme fontSize lineHeight pageWidth typewriter paragraphFocus<br> uiFont bodyFont monoFont highlightFollowTheme versionRetention<br> versionMinIntervalSec trashRetentionDays author spellCheck spellLang<br> vimKeys vimClipboard childPages language<br> autoSaveMs smartPunctuation tabWidth softWrap pastePlainText<br> autoPair codeWrapIndent bodyZoom<br> |
| `cli.help.props` | 用法: gedit props <相对路径><br><br>读取文档 front matter 的 tags、aliases、icon、cover、date 等属性。<br> | Usage: gedit props <rel><br><br>Read front matter properties: tags, aliases, icon, cover, date, etc.<br> | 使い方: gedit props <相対パス><br><br>front matter の tags、aliases、icon、cover、date などの属性を読みます。<br> | Usage: gedit props <rel><br><br>قراءة خصائص front matter: tags و aliases و icon و cover وdate وغيرها.<br> |
| `cli.help.recent` | 用法: gedit recent [--json]<br><br>列出最近打开的文档（跨库，最近 20 条，最新在前）。<br>--json 输出数组，字段: id / title / library / path / openedAt（RFC3339）。<br>纯文本输出: 标题	库名 · 相对路径 · 相对时间。<br> | Usage: gedit recent [--json]<br><br>List recently opened documents (cross-library, latest 20, newest first).<br>--json outputs an array with fields: id / title / library / path / openedAt (RFC3339).<br>Plain text: title<TAB>library · rel path · relative time.<br> | 使い方: gedit recent [--json]<br><br>最近開いたドキュメントを一覧（ライブラリ横断、直近 20 件、新着順）。<br>--json は配列出力、フィールド: id / title / library / path / openedAt（RFC3339）。<br>プレーンテキスト: タイトル<TAB>ライブラリ名 · 相対パス · 相対時刻。<br> | Usage: gedit recent [--json]<br><br>عرض المستندات المفتوحة مؤخرًا (عبر المكتبات، آخر 20، الأحدث أولًا).<br>--json مصفوفة بحقول: id / title / library / path / openedAt (RFC3339).<br>النص العادي: العنوان<TAB>المكتبة · المسار النسبي · الوقت النسبي.<br> |
| `cli.help.rm` | 用法: gedit rm <相对路径> [--permanent]<br><br>默认把文档移到库内 .trash（与 GUI 回收站同一份 index.json）；<br>--permanent 彻底删除，不进回收站。<br> | Usage: gedit rm <rel> [--permanent]<br><br>By default move the document to the library .trash (same index.json as the GUI<br>trash); --permanent deletes for good, skipping the trash.<br> | 使い方: gedit rm <相対パス> [--permanent]<br><br>既定はライブラリの .trash へ移動（GUI ゴミ箱と同じ index.json）。<br>--permanent はゴミ箱を経由せず完全削除します。<br> | Usage: gedit rm <rel> [--permanent]<br><br>افتراضيًا ينقل المستند إلى .trash بالمكتبة (نفس index.json في سلة GUI)؛<br>--permanent يحذف نهائيًا متجاوزًا السلة.<br> |
| `cli.help.search` | 用法: gedit search <关键词> [--regex] [--pinyin] [--lines]<br><br>在标题、路径、正文中搜索，忽略大小写。默认子串匹配（空格分词、全部词<br>命中）；--regex 使用 Go 正则；--pinyin 让中文同时匹配全拼与首字母。<br>--lines 输出逐行命中元信息：标题、文件名、相对路径、命中行号、命中行<br>片段与字节偏移、命中总数；同一文件只列前 3 行，其余计入 more。<br>输出: 相对路径: 摘要；--lines 时附带逐行明细。<br> | Usage: gedit search <keyword> [--regex] [--pinyin] [--lines]<br><br>Search title, path and body case-insensitively. Substring match by default<br>(space-separated tokens, all words hit); --regex uses Go regex; --pinyin matches<br>Chinese by full pinyin and initials. --lines prints per-line hit metadata: title,<br>file name, rel path, hit line number, snippet and byte offset, total hits; at most<br>the first 3 lines per file, the rest counted in more.<br>Output: rel path: excerpt; with --lines, per-line detail follows.<br> | 使い方: gedit search <キーワード> [--regex] [--pinyin] [--lines]<br><br>タイトル・パス・本文を大文字小文字を区別せず検索。既定は部分一致（空白トークン分割、<br>全語命中）。--regex は Go 正規表現、--pinyin は中国語を全拼・頭文字でも一致。--lines は<br>行ごとの命中メタ: タイトル、ファイル名、相対パス、行番号、断片とバイトオフセット、総命中数。<br>同一ファイル先頭 3 行のみ、残りは more に計上。<br>出力: 相対パス: 前抜粋。--lines では行ごとの明細を付記します。<br> | Usage: gedit search <keyword> [--regex] [--pinyin] [--lines]<br><br>بحث في العنوان والمسار والنص دون تمييز حالة الأحرف. مطابقة جزئية افتراضيًا<br>(رموز مفصولة بمسافة، اصطدام كل الكلمات)؛ --regex يستخدم regex Go؛ --pinyin يطابق<br>الصينية بالبينتين الكامل والأحرف الأولى. --lines يطبع بيانات كل سطر: العنوان، اسم الملف،<br>المسار النسبي، رقم السطر، المقتطف وإزاحة البايت، إجمالي الاصطدامات؛ أول 3 أسطر لكل ملف فقط،<br>والباقي يُحسب في more.<br>المخرجات: المسار النسبي: المقتطف؛ مع --lines تتبع تفاصيل كل سطر.<br> |
| `cli.help.table` | 用法: gedit table <子命令> <相对路径><br><br>子命令:<br>  list <相对路径>          打印数据表表头与前 10 行；--json 输出结构化结果<br>  add-row <相对路径>       追加一行空记录（原子写回 CSV，写前保留一份版本快照）<br>  views <相对路径>         列出已保存的视图（--json 输出视图定义）<br>  view <相对路径> <名称>    按视图输出记录，含分组、排序与公式计算值；--json 结构化输出<br>  page <相对路径> [--view 名称] [--offset N] [--limit M]<br>                           分页输出当前视图的一个窗口，配合虚拟化按需取行；--json 结构化<br>  export-csv <相对路径> <输出.csv>   把数据表导出为 CSV（输出路径可在库外）<br>  export-xlsx <相对路径> <输出.xlsx> 用 inlineStr 导出单表 xlsx（无第三方依赖）<br>  import-xlsx <文件.xlsx> <目标.csv> 读取第一个工作表（共享字符串/数值/日期/布尔），写入库内 CSV<br>  migrate-sqlite <路径>    把 CSV 数据表迁移到 SQLite 后端；--dry-run 只出计划，--revert 回退到 CSV<br>  sql <路径> "<SELECT>"    在 SQLite 后端上执行只读 SELECT（白名单校验，禁止写操作与多语句）<br>  export-sqlite <路径> --out <文件><br>                           把数据表导出为独立的 SQLite 数据库文件<br>  query <文档路径>         执行 Markdown 文档中的 query 查询块并输出只读结果表<br> | Usage: gedit table <subcommand> <rel><br><br>Subcommands:<br>  list <rel>                Print the table header and first 10 rows; --json outputs structured results<br>  add-row <rel>             Append an empty record (atomic CSV write, version snapshot first)<br>  views <rel>               List saved views (--json outputs view definitions)<br>  view <rel> <name>         Output records by view, with grouping, sort and formula values; --json structured<br>  page <rel> [--view name] [--offset N] [--limit M]<br>                           Page through a window of the current view, paired with virtualized row fetch; --json structured<br>  export-csv <rel> <out.csv>  Export the table to CSV (output path may be outside the library)<br>  export-xlsx <rel> <out.xlsx> Export a single-sheet xlsx via inlineStr (no third-party dependency)<br>  import-xlsx <file.xlsx> <target.csv>  Read the first worksheet (shared strings / numbers / dates / booleans), write library CSV<br>  migrate-sqlite <path>     Migrate a CSV table to the SQLite backend; --dry-run plans only, --revert falls back to CSV<br>  sql <path> "<SELECT>"    Run a read-only SELECT on the SQLite backend (whitelist; no writes or multi-statements)<br>  export-sqlite <path> --out <file><br>                           Export the table to a standalone SQLite database file<br>  query <doc-path>          Run the query block in a Markdown document and print the read-only result table<br> | 使い方: gedit table <サブコマンド> <相対パス><br><br>サブコマンド:<br>  list <相対パス>          テーブルのヘッダと先頭 10 行を出力。--json は構造化結果<br>  add-row <相対パス>       空レコードを追加（原子 CSV 書戻し、書込み前にバージョンスナップショット）<br>  views <相対パス>         保存ビューを一覧（--json はビュー定義を出力）<br>  view <相対パス> <名前>    ビューでレコードを出力。グループ化・並替・公式計算値を含む。--json 構造化<br>  page <相対パス> [--view 名前] [--offset N] [--limit M]<br>                           現在ビューのウィンドウをページ出力。仮想化と合わせ必要な行を取得。--json 構造化<br>  export-csv <相対パス> <出力.csv>  テーブルを CSV へエクスポート（出力パスはライブラリ外可）<br>  export-xlsx <相対パス> <出力.xlsx> inlineStr で単一シート xlsx を出力（第三者依存なし）<br>  import-xlsx <ファイル.xlsx> <目標.csv> 最初のワークシートを読取（共有文字列 / 数値 / 日付 / 真偽）、ライブラリ CSV へ書込み<br>  migrate-sqlite <パス>    CSV テーブルを SQLite 後端へ移行。--dry-run は計画のみ、--revert で CSV へ回退<br>  sql <パス> "<SELECT>"    SQLite 後端で読取専用 SELECT を実行（ホワイトリスト、書込み・複文禁止）<br>  export-sqlite <パス> --out <ファイル><br>                           テーブルを独立した SQLite データベースファイルへエクスポート<br>  query <ドキュメントパス>  Markdown ドキュメントの query ブロックを実行し読取専用結果表を出力<br> | Usage: gedit table <subcommand> <rel><br><br>الأوامر الفرعية:<br>  list <rel>                طباعة رأس الجدول وأول 10 صفوف؛ --json نتائج منظمة<br>  add-row <rel>             إضافة سجل فارغ (كتابة CSV ذرية، لقطة إصدار أولًا)<br>  views <rel>               عرض المشاهد المحفوظة (--json تعريف المشاهد)<br>  view <rel> <name>         إخراج السجلات حسب المشهد، مع التجميع والفرز وقيم الصيغ؛ --json منظم<br>  page <rel> [--view name] [--offset N] [--limit M]<br>                           ترقيم صفحات نافذة من المشهد الحالي، مع جلب الصفوف الافتراضي؛ --json منظم<br>  export-csv <rel> <out.csv>  تصدير الجدول إلى CSV (قد يكون مسار الإخراج خارج المكتبة)<br>  export-xlsx <rel> <out.xlsx> تصدير xlsx بورقة واحدة عبر inlineStr (بلا تبعية خارجية)<br>  import-xlsx <file.xlsx> <target.csv> قراءة ورقة العمل الأولى (سلاسل مشتركة / أرقام / تواريخ / منطق)، كتابة CSV بالمكتبة<br>  migrate-sqlite <path>     ترحيل جدول CSV إلى خلفية SQLite؛ --dry-run تخطيط فقط، --revert تراجع إلى CSV<br>  sql <path> "<SELECT>"    تشغيل SELECT للقراءة فقط على خلفية SQLite (قائمة بيضاء؛ لا كتابة ولا متعدد العبارات)<br>  export-sqlite <path> --out <file><br>                           تصدير الجدول إلى ملف قاعدة بيانات SQLite مستقل<br>  query <doc-path>         تنفيذ كتلة query في مستند Markdown وطباعة جدول النتيجة للقراءة فقط<br> |
| `cli.help.tags` | 用法: gedit tags [--list] [相对路径]<br><br>不带 --list 时输出该文档的标签；--list 汇总全库标签及计数，按计数<br>降序、标签升序排列。<br> | Usage: gedit tags [--list] [rel]<br><br>Without --list print this document's tags; --list aggregates library-wide tag<br>counts, sorted by count desc then tag asc.<br> | 使い方: gedit tags [--list] [相対パス]<br><br>--list なしで当該ドキュメントのタグを出力。--list はライブラリ全体のタグと件数を集計し、<br>件数降順・タグ昇順で並べます。<br> | Usage: gedit tags [--list] [rel]<br><br>بدون --list اطبع وسوم هذا المستند؛ --list يجمع عدادات الوسوم عبر المكتبة،<br>مرتبة تنازليًا بالعدد ثم تصاعديًا بالوسم.<br> |
| `cli.help.template` | 用法: gedit template <子命令><br><br>子命令:<br> list [--json]                    列出库内 .gedit/templates 下的模板名<br> save <文档路径> [--name 名字] [--overwrite]<br>                                  把文档正文存为模板；Markdown 原样保留，<br>                                  DocxXML 先转为 Markdown；重名默认另存副本<br> new <模板名> <目标路径> [--title T]<br>                                  用模板占位符替换后写入目标文档；已存在则报错<br> | Usage: gedit template <subcommand><br><br>Subcommands:<br> list [--json]                    List template names under .gedit/templates in the library<br> save <doc-path> [--name name] [--overwrite]<br>                                  Save the document body as a template; Markdown kept as-is,<br>                                  DocxXML converted to Markdown first; duplicates save as a numbered copy by default<br> new <template-name> <target-path> [--title T]<br>                                  Write the target document after template placeholder substitution; fails if it exists<br> | 使い方: gedit template <サブコマンド><br><br>サブコマンド:<br> list [--json]                    ライブラリ .gedit/templates 配下のテンプレート名を一覧<br> save <ドキュメントパス> [--name 名前] [--overwrite]<br>                                  ドキュメント本文をテンプレートとして保存。Markdown はそのまま、<br>                                  DocxXML は Markdown 変換後。重名は既定で番号付きコピーを保存<br> new <テンプレート名> <目標パス> [--title T]<br>                                  テンプレート占位符を置換し目標ドキュメントへ書込み。既存ならエラー<br> | Usage: gedit template <subcommand><br><br>الأوامر الفرعية:<br> list [--json]                    عرض أسماء القوالب تحت .gedit/templates في المكتبة<br> save <doc-path> [--name name] [--overwrite]<br>                                  حفظ نص المستند كقالب؛ Markdown كما هو،<br>                                  DocxXML يحوَّل إلى Markdown أولًا؛ المكرر يحفظ نسخة مرقمة افتراضيًا<br> new <template-name> <target-path> [--title T]<br>                                  كتابة المستند الهدف بعد استبدال عناصر القالب؛ يفشل إذا كان موجودًا<br> |
| `cli.help.theme` | 用法: gedit theme <子命令><br><br>  theme list                  列出库内自定义主题及当前启用项<br>  theme apply <名字>          应用一个自定义主题；none 清除<br>  theme path                  打印自定义主题目录<br> | Usage: gedit theme <subcommand><br><br>  theme list                  List custom themes in the library and which is active<br>  theme apply <name>          Apply a custom theme; none clears it<br>  theme path                  Print the custom theme directory<br> | 使い方: gedit theme <サブコマンド><br><br>  theme list                  ライブラリ内のカスタムテーマと適用中項目を一覧<br>  theme apply <名前>          カスタムテーマを適用。none で解除<br>  theme path                  カスタムテーマディレクトリを出力<br> | Usage: gedit theme <subcommand><br><br>  theme list                  عرض السمات المخصصة في المكتبة والنشطة منها<br>  theme apply <name>          تطبيق سمة مخصصة؛ none يلغيها<br>  theme path                  طباعة دليل السمات المخصصة<br> |
| `cli.help.trash` | 用法:<br>  gedit trash list                  列出回收站项目<br>  gedit trash restore <id\|路径>     按回收站 id 或原始路径恢复<br>  gedit trash purge [--all] [id]    彻底删除一个项目，或 --all 清空回收站<br><br>回收站与 GUI 使用同一份 .trash/index.json 数据。<br> | Usage:<br>  gedit trash list                  List trash items<br>  gedit trash restore <id\|path>      Restore by trash id or original path<br>  gedit trash purge [--all] [id]    Permanently delete one item, or --all to empty the trash<br><br>The trash shares the same .trash/index.json data as the GUI.<br> | 使い方:<br>  gedit trash list                  ゴミ箱項目を一覧<br>  gedit trash restore <id\|パス>     ゴミ箱 id または元パスで復元<br>  gedit trash purge [--all] [id]    項目を完全削除、または --all でゴミ箱を空にする<br><br>ゴミ箱は GUI と同じ .trash/index.json データを共有します。<br> | Usage:<br>  gedit trash list                  عرض عناصر المحذوفات<br>  gedit trash restore <id\|path>      الاستعادة بمعرف السلة أو المسار الأصلي<br>  gedit trash purge [--all] [id]    حذف عنصر نهائيًا، أو --all لإفراغ السلة<br><br>تتشارك السلة نفس بيانات .trash/index.json مع الواجهة الرسومية.<br> |
| `cli.help.version` | 用法:<br>  gedit version list <相对路径>        列出版本快照，序号 0 为最新<br>  gedit version restore <相对路径> --index N<br>                                      用第 N 份快照恢复文档内容<br><br>快照规则与 GUI 一致：写入前先快照，最多保留 20 份。<br> | Usage:<br>  gedit version list <rel>          List snapshots; index 0 is the newest<br>  gedit version restore <rel> --index N<br>                                      Restore document content from snapshot N<br><br>Snapshot rules match the GUI: a snapshot is taken before write; at most 20 kept.<br> | 使い方:<br>  gedit version list <相対パス>      スナップショットを一覧。番号 0 が最新<br>  gedit version restore <相対パス> --index N<br>                                      N 番のスナップショットでドキュメント内容を復元<br><br>スナップショット規則は GUI と共通: 書込み前にスナップショット、最大 20 件保持。<br> | Usage:<br>  gedit version list <rel>          عرض اللقطات؛ الفهرس 0 هو الأحدث<br>  gedit version restore <rel> --index N<br>                                      استعادة محتوى المستند من اللقطة N<br><br>قواعد اللقطات مطابقة للواجهة: لقطة قبل الكتابة؛ يُحتفظ بـ 20 كحد أقصى.<br> |
| `cm.badge` | 评论 · {{.Open}} | {{.Open}} comments | コメント · {{.Open}} | {{.Open}} تعليق |
| `cm.movedToWhole` | 原文已修改，评论已转为全文评论 | Quote changed; the comment became a whole-page comment | 引用元が変更され、コメントはページ全体へのコメントになりました | تم تعديل النص؛ أصبح التعليق تعليقًا على الصفحة بأكملها |
| `cm.parseFailed` | 评论解析失败：{{.Error}} | Failed to parse comments: {{.Error}} | コメントの解析に失敗: {{.Error}} | فشل تحليل التعليقات: {{.Error}} |
| `cm.quoteLocated` | 已定位到引文 | Jumped to the quote | 引用位置へ移動しました | تم الانتقال إلى الاقتباس |
| `dp.exportFailed` | 导出失败：{{.Error}} | Export failed: {{.Error}} | エクスポート失敗: {{.Error}} | فشل التصدير: {{.Error}} |
| `dp.exportMDTitle` | 导出 Markdown | Export Markdown | Markdown をエクスポート | تصدير Markdown |
| `dp.importFailed` | 导入失败：{{.Error}} | Import failed: {{.Error}} | インポート失敗: {{.Error}} | فشل الاستيراد: {{.Error}} |
| `dp.propsSaveFailed` | 保存失败：{{.Error}} | Save failed: {{.Error}} | 保存失敗: {{.Error}} | فشل الحفظ: {{.Error}} |
| `dp.propsSaved` | 属性已保存 | Properties saved | プロパティを保存しました | تم حفظ الخصائص |
| `dt.filterPlaceholder` | 筛选全表… | Filter table… | テーブルを絞り込む… | تصفية الجدول… |
| `dt.orphanRecord` | （失效） |  (missing) | （無効） |  (مفقود) |
| `dt.relationMissing` | 未找到关联表：{{.Rel}} | Related table not found: {{.Rel}} | 関連テーブルが見つかりません: {{.Rel}} | لم يتم العثور على الجدول المرتبط: {{.Rel}} |
| `dt.wdFri` | 五 | F | 金 | Fr |
| `dt.wdMon` | 一 | M | 月 | Mo |
| `dt.wdSat` | 六 | S | 土 | Sa |
| `dt.wdSun` | 日 | S | 日 | Su |
| `dt.wdThu` | 四 | T | 木 | Th |
| `dt.wdTue` | 二 | T | 火 | Tu |
| `dt.wdWed` | 三 | W | 水 | We |
| `spell.dictSaveFailed` | 用户词典保存失败: {{.Error}} | Failed to save user dictionary: {{.Error}} | ユーザー辞書の保存失敗: {{.Error}} | فشل حفظ قاموس المستخدم: {{.Error}} |
| `split.close` | 关闭分屏 | Close split | 分割を閉じる | إغلاق التقسيم |
| `split.orientSide` | 左右 | Side-by-side | 左右 | أفقي |
| `split.orientStacked` | 上下 | Top-bottom | 上下 | عمودي |
| `split.orientTooltip` | 切换分屏方向 | Toggle split orientation | 分割方向を切り替え | تبديل اتجاه التقسيم |
| `split.toggle` | 分屏 | Split | 分割 | تقسيم |
| `split.tooltip` | 切换分屏（⌘\） | Toggle split (⌘\) | 分割を切り替え（⌘\） | تبديل التقسيم (⌘\) |
| `state.dtSaved` | 数据表 · 已保存 | Data table · saved | データテーブル · 保存済み | جدول بيانات · تم الحفظ |
| `state.editable` | 可编辑 | Editable | 編集可能 | قابل للتحرير |
| `state.editingSaved` | 编辑中 · 已保存 | Editing · saved | 編集中 · 保存済み | تحرير · تم الحفظ |
| `state.saveFailed` | 保存失败 | Save failed | 保存失敗 | فشل الحفظ |
| `state.sourceEditingSaved` | 源码编辑 · 已保存 | Source edit · saved | ソース編集 · 保存済み | تحرير المصدر · تم الحفظ |
| `state.structuredEditingSaved` | 结构化编辑 · 已保存 | Structured edit · saved | 構造化編集 · 保存済み | تحرير منسق · تم الحفظ |
| `state.structuredReading` | 结构化阅读 | Structured reading | 構造化閲覧 | قراءة منسقة |
| `state.unsaved` | 未保存… | Unsaved… | 未保存… | غير محفوظ… |
| `table.colDelete` | 删除当前列 | Delete column | 現在の列を削除 | حذف العمود الحالي |
| `table.colDeleted` | 表格：已删除列 | Table: column deleted | 表: 列を削除しました | الجدول: تم حذف عمود |
| `table.colInserted` | 表格：已插入列 | Table: column inserted | 表: 列を挿入しました | الجدول: تم إدراج عمود |
| `table.colRight` | 右插一列 | Insert column right | 右に列を挿入 | إدراج عمود يمينًا |
| `table.colWidthMinus` | 列宽 -20 | Column width -20 | 列幅 -20 | عرض العمود -20 |
| `table.colWidthPlus` | 列宽 +20 | Column width +20 | 列幅 +20 | عرض العمود +20 |
| `table.mergeCells` | 合并单元格 | Merge cells | セルを結合 | دمج الخلايا |
| `table.rowBelow` | 下插一行 | Insert row below | 下に行を挿入 | إدراج صف أدناه |
| `table.rowDelete` | 删除当前行 | Delete row | 現在の行を削除 | حذف الصف الحالي |
| `table.rowDeleted` | 表格：已删除行 | Table: row deleted | 表: 行を削除しました | الجدول: تم حذف صف |
| `table.rowInserted` | 表格：已插入行 | Table: row inserted | 表: 行を挿入しました | الجدول: تم إدراج صف |
| `table.splitCells` | 拆分单元格 | Split cells | セルを分割 | تقسيم الخلايا |
| `tabs.pin` | 固定 | Pin | ピン留め | تثبيت |
| `tabs.unpin` | 取消固定 | Unpin | ピン留め解除 | إلغاء التثبيت |
| `trash.purgeAllFailed` | 清空失败：{{.Error}} | Purge failed: {{.Error}} | 空にする失敗: {{.Error}} | فشل التنظيف: {{.Error}} |
| `trash.purgeFailed` | 删除失败：{{.Error}} | Delete failed: {{.Error}} | 削除失敗: {{.Error}} | فشل الحذف: {{.Error}} |
| `trash.restoreFailed` | 恢复失败：{{.Error}} | Restore failed: {{.Error}} | 復元失敗: {{.Error}} | فشلت الاستعادة: {{.Error}} |
| `trash.restoredNote` | 已恢复 {{.Name}} | Restored {{.Name}} | {{.Name}} を復元しました | تمت استعادة {{.Name}} |
| `tree.pinHeader` | 置顶 | Pinned | ピン留め | مثبت |
| `win.noteSaveFailed` | 记录失败：{{.Error}} | Failed to record: {{.Error}} | 記録失敗: {{.Error}} | فشل التسجيل: {{.Error}} |
| `xmltable.merged` | 已合并选中单元格 | Selected cells merged | 選択セルを結合しました | تم دمج الخلايا المحددة |
| `xmltable.split` | 已拆分单元格 | Cell split | セルを分割しました | تم تقسيم الخلية |

## 5. 保留未翻译的字面量及原因

完整机器扫描清单见 [`docs/i18n-residue-retained.tsv`](i18n-residue-retained.tsv)（`file:line` → 分组原因 → 字面量）。分组口径：

| 分组 | 口径 |
| --- | --- |
| R1 | 诊断性错误前缀（包装底层 err.Error()；状态栏短暂展示，错误链原文不翻译） |
| R2 | 内部流程 Go error 返回值（日志 / 错误链，不进入可见控件） |
| R3 | 组件画廊 gallery.go 演示数据与占位文案 |
| R4 | 写入文档内容或存储契约的标识符 / 前缀 / 文件名约定 |
| R5 | 内部包格式层文案（解析 / 序列化 / 相对时间 / 日期星期），随格式层后续国际化 |
| R6 | CLI 非帮助业务输出与错误细节（--json 机器可读路径不受影响；帮助文本已四语言） |
| R7 | mygo 无障碍辅助 Label（不可见控件文案，保留基线） |
| R8 | 协议字段 / 日志前缀 / 品牌名 / 字体名 / MCP 状态等专有名词 |

补充说明：
- R4 已知代表：数据表外部视图前缀标记、模板占位符（标题/日期/时间/星期）、块类型名、文档默认文件名回退——写入文档正文或 sidecar / 索引契约，翻译会破坏库内兼容。
- R8 已知代表：MCP 协议方法名、日志前缀、`noto-sans-sc` / `noto-serif-sc` 字体家族 ID、品牌名 Gedit；命令名与占位符在 CLI 帮助中保持 ASCII。

## 6. 证据（本机绝对路径，仓库内相对路径见括号）

截图（Xvfb `:93`，1600×1000×24 + openbox；`GEDIT_OPEN=北京笔记.md GEDIT_PROPS=1`，`--lang <locale>`）：

- `/home/user/work/i18n/gedit/screenshots/i18n-residue/zh-Hans.png`（`screenshots/i18n-residue/zh-Hans.png`）
- `/home/user/work/i18n/gedit/screenshots/i18n-residue/en.png`（`screenshots/i18n-residue/en.png`）
- `/home/user/work/i18n/gedit/screenshots/i18n-residue/ja.png`（`screenshots/i18n-residue/ja.png`）
- `/home/user/work/i18n/gedit/screenshots/i18n-residue/ar.png`（`screenshots/i18n-residue/ar.png`）

CLI 帮助文本（四语言主帮助 + comment 子命令帮助）：

- `screenshots/i18n-residue/help-zh-Hans.txt`、`screenshots/i18n-residue/help-comment-zh-Hans.txt`
- `screenshots/i18n-residue/help-en.txt`、`screenshots/i18n-residue/help-comment-en.txt`
- `screenshots/i18n-residue/help-ja.txt`、`screenshots/i18n-residue/help-comment-ja.txt`
- `screenshots/i18n-residue/help-ar.txt`、`screenshots/i18n-residue/help-comment-ar.txt`

- 门禁实测完整输出：`screenshots/i18n-residue/gate-output.txt`
- 复现脚本：`scripts/i18n-residue-shots.sh`（先构建 GUI 与 CLI 两个产物，再截图与 dump 帮助）

## 7. 门禁实测结果（全部绿）

| # | 命令 | 结果 |
| --- | --- | --- |
| 1 | `gofmt -l .` | 退出 0，输出为空 |
| 2 | `go vet ./...` | OK |
| 3 | `go build ./...` | OK |
| 4 | `go test ./... -count=1` | 全部 `ok`，无 `FAIL` |
| 5 | `go test -race ./... -count=1` | 全部通过，无竞态报告 |
| 6 | `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...` | OK |
| 7 | `GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build ./...` | OK |
| 8 | `bash scripts/smoke.sh` | `==> 冒烟通过` |

## 8. 已知限制

- CLI 非帮助的人类可读业务消息与错误细节保持中文基线；`--json` 机器可读输出不受影响。
- 内部包格式层文案（公式 / CSV / XML / SQL 错误、`internal/recent` 相对时间、`internal/props` 星期与日期格式、`internal/datatable` 内部文案等）本次未国际化，随格式层后续批次处理。
- 编辑器辅助 `mygo.Label`（Role label，不可见无障碍名）保留基线，未绑定 i18n。
- 诊断信息包装的底层错误链尾部（第三方 / OS 原始 `err.Error()`）不翻译。
- 阿语帮助为预格式化 CLI 文本，命令名、参数占位符与字体 ID 保持 ASCII。
- darwin 仅做交叉编译验证；未在 macOS 真机运行。
- 组件画廊演示数据（R3）保留基线中文，不属于产品主路径文案。

## 9. 本次改动文件

- `.gitignore`
- `agentpanel.go`
- `app.go`
- `appearance.go`
- `cmd/gedit/agent.go`
- `cmd/gedit/attachments.go`
- `cmd/gedit/backup.go`
- `cmd/gedit/cli_v2.go`
- `cmd/gedit/commands.go`
- `cmd/gedit/comment.go`
- `cmd/gedit/font.go`
- `cmd/gedit/import.go`
- `cmd/gedit/mcp.go`
- `cmd/gedit/migrate.go`
- `cmd/gedit/output.go`
- `cmd/gedit/plugin.go`
- `cmd/gedit/prefs.go`
- `cmd/gedit/table.go`
- `cmd/gedit/template.go`
- `cmd/gedit/theme.go`
- `comments.go`
- `datatable_view.go`
- `doclinks.go`
- `docprops.go`
- `external.go`
- `files.go`
- `fonts.go`
- `queryblock.go`
- `spell_vim.go`
- `tabs.go`
- `theme_appearance_test.go`
- `trash.go`
- `tree.go`
- `windows.go`
- `xmltable.go`
