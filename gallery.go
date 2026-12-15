package main

// The component gallery: an in-app checklist that renders every reusable
// control in internal/ui/components, with its variants, frozen states, an
// example call and a short description. It opens from the command palette
// ("组件画廊") or ⌘⇧G, filters by component name, and switches light and
// dark theme without leaving the page.

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/ui/components"
)

// gallerySection is one panel in the gallery: a title, a short description,
// the keywords search matches, a representative constructor call shown as a
// snippet, and the body that renders the live examples.
type gallerySection struct {
	Title    string
	Detail   string
	Keywords string
	Snippet  string
	Body     func(c *ui.Context)
}

// galleryIconDoc and galleryIconSearch are the gallery's own outline marks,
// drawn in the same stroke style as the sidebar icons.
var (
	galleryIconDoc    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18"><path d="M4.1 2.4h5.9l4 4v9.2H4.1z" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"/><path d="M10 2.5v4h4" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"/></svg>`))
	galleryIconSearch = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18"><circle cx="7.8" cy="7.8" r="4.4" fill="none" stroke="currentColor" stroke-width="1.35"/><path d="M11.2 11.2l3.6 3.6" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round"/></svg>`))
)

// gallerySections returns the panels in their fixed display order. The slice
// is rebuilt every frame; it holds no element handles, so it is safe to share
// across frames through the app state.
func (a *app) gallerySections() []gallerySection {
	return []gallerySection{
		{
			Title:    "按钮",
			Detail:   "四种视觉权重 × 五种状态；Primary 为每个表面唯一的主操作。",
			Keywords: "button primary secondary ghost danger hover pressed disabled loading",
			Snippet:  `components.Button(c, components.ButtonOptions{Variant: components.ButtonPrimary, Label: i18n.T("app.btnSave")})`,
			Body:     a.galleryButtons,
		},
		{
			Title:    "图标按钮",
			Detail:   "方形工具栏按钮、图标加文字按钮，以及分组与分隔线。",
			Keywords: "icon button toolbar group separator glyph",
			Snippet:  `components.IconButton(c, components.IconButtonOptions{Glyph: "←", Label: i18n.T("palette.cmd.back")})`,
			Body:     a.galleryIconButtons,
		},
		{
			Title:    "单行输入框",
			Detail:   "单行输入，可带前置图标、错误态与只读态。",
			Keywords: "text field input icon error readonly disabled",
			Snippet:  `components.TextField(c, components.TextFieldOptions{Value: &name, Label: i18n.T("ap.addNameLabel"), Placeholder: "请输入"})`,
			Body:     a.galleryTextFields,
		},
		{
			Title:    "多行输入框",
			Detail:   "多行文本区域，用于描述、备注等长文本。",
			Keywords: "textarea multiline input description",
			Snippet:  `components.TextField(c, components.TextFieldOptions{Value: &bio, Multiline: true, Height: 90})`,
			Body:     a.galleryTextArea,
		},
		{
			Title:    "下拉选择",
			Detail:   "从一组互斥选项中选择一项。",
			Keywords: "select dropdown option",
			Snippet:  `components.SelectField(c, components.SelectFieldOptions{Selected: &status, Options: []string{"进行中", "已完成"}})`,
			Body:     a.gallerySelectSection,
		},
		{
			Title:    "复选与开关",
			Detail:   "布尔选择：复选框勾选项，开关即时切换状态。",
			Keywords: "checkbox switch toggle boolean",
			Snippet:  `components.SwitchField(c, components.SwitchFieldOptions{On: &on, Label: "通知"})`,
			Body:     a.galleryChecks,
		},
		{
			Title:    "卡片",
			Detail:   "带标题与次要信息的独立面板，可在底部放操作按钮。",
			Keywords: "card panel surface",
			Snippet:  `components.Card(c, components.CardOptions{Title: "卡片", Detail: "次要信息"})`,
			Body:     a.galleryCard,
		},
		{
			Title:    "列表项",
			Detail:   "双行标题加副标题，右侧元信息与尾部操作。",
			Keywords: "list row two-line subtitle trailing badge",
			Snippet:  `components.ListItem(c, components.ListItemOptions{Title: "首页改版", Subtitle: "副标题", Detail: "12月18日"})`,
			Body:     a.galleryListItem,
		},
		{
			Title:    i18n.T("ext.propTags"),
			Detail:   "小号标签 pill，标记分类、状态或筛选条件。",
			Keywords: "chip tag pill active",
			Snippet:  `components.Chip(c, components.ChipOptions{Text: "Markdown", Active: active})`,
			Body:     a.galleryChip,
		},
		{
			Title:    "徽章",
			Detail:   "紧凑状态计数 pill，中性、强调、危险三种语义。",
			Keywords: "badge count status neutral accent danger",
			Snippet:  `components.Badge(c, components.BadgeOptions{Text: "99", Tone: components.BadgeAccent})`,
			Body:     a.galleryBadge,
		},
		{
			Title:    "空状态",
			Detail:   "列表或面板暂无内容时的居中占位与引导操作。",
			Keywords: "empty state placeholder no content",
			Snippet:  `components.EmptyState(c, components.EmptyStateOptions{Title: "暂无内容", Detail: "这里还没有东西"})`,
			Body:     a.galleryEmpty,
		},
		{
			Title:    "加载骨架",
			Detail:   "内容加载前的占位块，标明文本行的位置与长度。",
			Keywords: "skeleton placeholder loading block",
			Snippet:  `components.Skeleton(c, components.SkeletonOptions{Width: 180, Height: 14})`,
			Body:     a.gallerySkeleton,
		},
		{
			Title:    "分隔线",
			Detail:   "水平或垂直 hairline，分隔工具栏与列表分组。",
			Keywords: "divider separator hairline group",
			Snippet:  `components.Divider(c, components.DividerOptions{Vertical: vertical})`,
			Body:     a.galleryDivider,
		},
		{
			Title:    "键位提示",
			Detail:   "快捷键按键的视觉提示，等宽字体小 pill。",
			Keywords: "kbd shortcut key hint",
			Snippet:  `components.Kbd(c, "⌘K")`,
			Body:     a.galleryKbd,
		},
		{
			Title:    "弹层",
			Detail:   "依附锚点的临时面板，承载补充信息与临时操作。",
			Keywords: "popover anchored panel",
			Snippet:  `components.Popover(c, components.PopoverOptions{Anchor: anchor, Open: &open, Title: "弹层标题"})`,
			Body:     a.galleryPopover,
		},
		{
			Title:    "对话框",
			Detail:   "居中模态面板，含标题、内容与底部操作区。",
			Keywords: "modal sheet header footer overlay",
			Snippet:  `components.Modal(c, components.ModalOptions{Open: &open, Title: "对话框", CloseLabel: i18n.T("ac.close")})`,
			Body:     a.galleryModal,
		},
		{
			Title:    "分段控件",
			Detail:   "一组互斥视图的切换按钮，等宽分段。",
			Keywords: "segmented switch view exclusive",
			Snippet:  `components.SegmentedControl(c, components.SegmentedOptions{Selected: &view, Labels: []string{"列表", "网格"}})`,
			Body:     a.gallerySegmented,
		},
		{
			Title:    "页签",
			Detail:   "文档风格标签行，切换并列视图。",
			Keywords: "tabs tab strip document views",
			Snippet:  `components.TabStrip(c, components.TabStripOptions{Selected: &tab, Labels: []string{"文件", "搜索"}})`,
			Body:     a.galleryTabs,
		},
	}
}

// galleryFiltered returns the sections matching the gallery search box; an
// empty query keeps every section. gallerySectionOffset hides the leading
// sections and exists only so the screenshot test can capture a "middle"
// frame; the app itself always uses zero.
func (a *app) galleryFiltered() []gallerySection {
	q := strings.ToLower(strings.TrimSpace(a.galleryQuery))
	var out []gallerySection
	for _, s := range a.gallerySections()[a.gallerySectionOffset:] {
		if q == "" || strings.Contains(strings.ToLower(s.Title+" "+s.Keywords+" "+s.Snippet), q) {
			out = append(out, s)
		}
	}
	return out
}

// galleryView draws the gallery as a full-screen overlay above the editor.
// The theme it sets applies to the gallery subtree, so the light / dark
// switch here does not disturb the library's appearance preference.
func (a *app) galleryView(c *ui.Context) {
	if a.galleryFixed == "" {
		a.galleryFixed = "只读文本"
	}
	theme := quietTheme()
	if a.galleryTheme == 1 {
		theme = darkTheme()
	}
	c.SetTheme(theme)
	t := c.Theme()

	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Row(c).Gap(12).Padding(16, 20).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("gal.title")).FontSize(16).Bold()
			ui.Text(c, i18n.T("gal.subtitle")).FontSize(11).TextColor(t.TextMuted)
			ui.Spacer(c)
			search := ui.SearchField(c, &a.galleryQuery).Label(i18n.T("gal.searchLabel")).Placeholder(i18n.T("gal.searchLabel")).Width(220)
			_ = search.Changed()
			components.SegmentedControl(c, components.SegmentedOptions{
				Selected: &a.galleryTheme, Labels: []string{i18n.T("gal.themeLight"), i18n.T("gal.themeDark")}, Label: i18n.T("ap.theme"),
			})
			close := components.Button(c, components.ButtonOptions{Variant: components.ButtonGhost, Label: i18n.T("ac.close")})
			if close.Clicked() {
				a.galleryOpen = false
			}
		})

		ui.Scroll(c).Grow(1).Children(func() {
			sections := a.galleryFiltered()
			if len(sections) == 0 {
				components.EmptyState(c, components.EmptyStateOptions{
					Title: i18n.T("gal.emptyTitle"), Detail: i18n.T("gal.emptyDetail"),
				})
				return
			}
			ui.Column(c).Gap(12).Padding(0, 20, 20, 20).Children(func() {
				for _, s := range sections {
					a.gallerySection(c, s)
				}
			})
		})
	})
}

// gallerySection draws one panel: title, description, live examples and the
// representative constructor call in a code block.
func (a *app) gallerySection(c *ui.Context, s gallerySection) {
	t := c.Theme()
	ui.Column(c).Gap(8).Padding(16).Radius(t.Radius).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, s.Title).FontSize(14).Bold()
		ui.Text(c, s.Detail).FontSize(11).TextColor(t.TextMuted)
		s.Body(c)
		snippet := ui.Column(c).Gap(6).Padding(10).Radius(6).Background(components.SurfaceAlt(t))
		snippet.Children(func() {
			ui.Text(c, s.Snippet).Font("monospace").FontSize(11).TextColor(t.TextMuted)
		})
	})
}

// --- Section bodies ---------------------------------------------------------

func (a *app) galleryButtons(c *ui.Context) {
	variants := []struct {
		name, label string
		variant     components.ButtonVariant
	}{
		{"Primary", i18n.T("app.btnSave"), components.ButtonPrimary},
		{"Secondary", i18n.T("ext.cancel"), components.ButtonSecondary},
		{"Ghost", "详情", components.ButtonGhost},
		{"Danger", i18n.T("cm.delete"), components.ButtonDanger},
	}
	states := []struct {
		name  string
		state components.ButtonState
	}{
		{i18n.T("dt.defaultView"), components.StateDefault},
		{"悬停", components.StateHovered},
		{"按下", components.StatePressed},
		{"禁用", components.StateDisabled},
		{"加载", components.StateLoading},
	}
	ui.Column(c).Gap(10).Children(func() {
		ui.Row(c).Gap(12).Children(func() {
			ui.Text(c, "").Width(70)
			for _, v := range variants {
				ui.Text(c, v.name).FontSize(11).TextColor(c.Theme().TextMuted).Grow(1).Center()
			}
		})
		for _, row := range states {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, row.name).FontSize(11).TextColor(c.Theme().TextMuted).Width(70)
				for _, v := range variants {
					components.Button(c, components.ButtonOptions{
						Variant: v.variant, State: row.state, Label: v.label,
					}).Grow(1).Center()
				}
			})
		}
	})
}

func (a *app) galleryIconButtons(c *ui.Context) {
	components.ToolbarGroup(c, func() {
		components.IconButton(c, components.IconButtonOptions{Glyph: "←", Label: i18n.T("palette.cmd.back")})
		components.IconButton(c, components.IconButtonOptions{Glyph: "→", Label: i18n.T("palette.cmd.forward"), Disabled: true})
		components.IconButton(c, components.IconButtonOptions{Glyph: "⋯", Label: i18n.T("app.more"), Active: true})
		components.ToolbarSeparator(c)
		components.IconTextButton(c, components.ButtonOptions{Icon: galleryIconDoc, Label: i18n.T("dp.menuExport")})
	})
}

func (a *app) galleryTextFields(c *ui.Context) {
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		components.TextField(c, components.TextFieldOptions{Value: &a.galleryName, Label: "单行输入", Placeholder: "请输入名称"}).Grow(1)
		components.TextField(c, components.TextFieldOptions{Value: &a.galleryIconQuery, Icon: galleryIconSearch, Label: "带图标", Placeholder: "搜索…"}).Grow(1)
	})
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		components.TextField(c, components.TextFieldOptions{Label: "错误态", Error: "该项不能为空", Value: &a.galleryBio}).Grow(1)
		components.TextField(c, components.TextFieldOptions{Label: i18n.T("ap.badgeReadonly"), ReadOnly: true, Value: &a.galleryFixed}).Grow(1)
	})
}

func (a *app) galleryTextArea(c *ui.Context) {
	components.TextField(c, components.TextFieldOptions{
		Value: &a.galleryBio, Multiline: true, Label: "多行输入", Height: 90,
		Description: "支持换行、撤销与输入法",
	})
}

func (a *app) gallerySelectSection(c *ui.Context) {
	components.SelectField(c, components.SelectFieldOptions{
		Selected: &a.galleryStatus, Options: []string{"进行中", "已完成", "已归档"}, Label: "状态",
	})
}

func (a *app) galleryChecks(c *ui.Context) {
	ui.Row(c).Gap(24).Children(func() {
		components.CheckboxField(c, components.CheckboxFieldOptions{Checked: &a.galleryChecked, Label: "记住本次选择"})
		components.SwitchField(c, components.SwitchFieldOptions{On: &a.galleryOn, Label: "桌面通知"})
	})
}

func (a *app) galleryCard(c *ui.Context) {
	components.Card(c, components.CardOptions{
		Title:  "卡片标题",
		Detail: "次要说明文字，描述这张卡片的用途与上下文。",
		Footer: func() {
			ui.Row(c).Justify(ui.End).Children(func() {
				components.Button(c, components.ButtonOptions{Variant: components.ButtonSecondary, Label: i18n.T("versions.view")})
			})
		},
	})
}

func (a *app) galleryListItem(c *ui.Context) {
	components.ListItem(c, components.ListItemOptions{
		Title:    "首页改版",
		Subtitle: "张三 · 8 工时",
		Detail:   "进行中",
		Trailing: func() {
			components.Badge(c, components.BadgeOptions{Text: "进行中", Tone: components.BadgeAccent})
		},
	})
	components.ListItem(c, components.ListItemOptions{
		Title:    "接口联调",
		Subtitle: "李四 · 5 工时",
		Detail:   "已完成",
		Selected: true,
	})
}

func (a *app) galleryChip(c *ui.Context) {
	ui.Row(c).Gap(8).Children(func() {
		components.Chip(c, components.ChipOptions{Text: "Markdown"})
		components.Chip(c, components.ChipOptions{Text: "已激活", Active: true})
		components.Chip(c, components.ChipOptions{Text: "XML"})
	})
}

func (a *app) galleryBadge(c *ui.Context) {
	ui.Row(c).Gap(8).Children(func() {
		components.Badge(c, components.BadgeOptions{Text: "12", Tone: components.BadgeNeutral})
		components.Badge(c, components.BadgeOptions{Text: "新", Tone: components.BadgeAccent})
		components.Badge(c, components.BadgeOptions{Text: i18n.T("ap.badgeFailed"), Tone: components.BadgeDanger})
	})
}

func (a *app) galleryEmpty(c *ui.Context) {
	view := components.EmptyState(c, components.EmptyStateOptions{
		Title: i18n.T("app.emptyFolderTitle"), Detail: i18n.T("app.emptyFolderDetail"), ActionLabel: i18n.T("palette.cmd.new"),
	})
	_ = view
}

func (a *app) gallerySkeleton(c *ui.Context) {
	ui.Column(c).Gap(8).Children(func() {
		components.Skeleton(c, components.SkeletonOptions{Width: 180, Height: 14})
		components.Skeleton(c, components.SkeletonOptions{Width: 120, Height: 12})
		components.Skeleton(c, components.SkeletonOptions{Width: 220, Height: 12})
	})
}

func (a *app) galleryDivider(c *ui.Context) {
	components.Divider(c, components.DividerOptions{})
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "左侧").FontSize(12).TextColor(c.Theme().TextMuted)
		components.Divider(c, components.DividerOptions{Vertical: true})
		ui.Text(c, "右侧").FontSize(12).TextColor(c.Theme().TextMuted)
	})
}

func (a *app) galleryKbd(c *ui.Context) {
	ui.Row(c).Gap(8).Children(func() {
		components.Kbd(c, "⌘K")
		components.Kbd(c, "⌘⇧G")
		components.Kbd(c, "Esc")
	})
}

func (a *app) galleryPopover(c *ui.Context) {
	anchor := ui.Button(c, "打开弹层")
	if anchor.Clicked() {
		a.galleryPopoverOpen = !a.galleryPopoverOpen
	}
	components.Popover(c, components.PopoverOptions{
		Anchor: anchor, Open: &a.galleryPopoverOpen, Title: "弹层标题",
		Content: func() {
			ui.Text(c, "这里是弹层内容，承载临时操作与补充信息。").FontSize(12)
		},
	})
}

func (a *app) galleryModal(c *ui.Context) {
	anchor := ui.Button(c, "打开对话框")
	if anchor.Clicked() {
		a.galleryModalOpen = true
	}
	components.Modal(c, components.ModalOptions{
		Open: &a.galleryModalOpen, Title: "对话框标题", CloseLabel: i18n.T("ac.close"),
		Content: func() {
			ui.Text(c, "对话框内容区，承载需要用户确认的操作。").FontSize(12)
		},
		Footer: func() {
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				components.Button(c, components.ButtonOptions{Variant: components.ButtonGhost, Label: i18n.T("ext.cancel")})
				components.Button(c, components.ButtonOptions{Variant: components.ButtonPrimary, Label: "确定"})
			})
		},
	})
}

func (a *app) gallerySegmented(c *ui.Context) {
	components.SegmentedControl(c, components.SegmentedOptions{
		Selected: &a.gallerySeg, Labels: []string{"列表", "网格", "分栏"}, Label: "视图",
	})
}

func (a *app) galleryTabs(c *ui.Context) {
	components.TabStrip(c, components.TabStripOptions{
		Selected: &a.galleryTab, Labels: []string{"文件", "搜索", i18n.T("ap.tabHistory")}, Label: "标签页",
	})
}
