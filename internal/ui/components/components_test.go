package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// testIcon is a small outline mark reused by the icon-bearing examples.
var testIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18"><path d="M4.1 2.4h5.9l4 4v9.2H4.1z" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"/><path d="M10 2.5v4h4" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"/></svg>`))

// TestComponentsRender builds every control once through the headless
// tester. It is a smoke test: the goal is that construction, layout and paint
// do not panic, and that representative labels reach the rendered tree.
func TestComponentsRender(t *testing.T) {
	var (
		name, bio, selectValue string
		on, checked, active    bool
		seg, tab               int
		panelOpen              bool = true
	)
	selectValue = "Small"

	tt := ui.NewTester(func(c *ui.Context) {
		// Buttons: four variants, five frozen states.
		for _, v := range []ButtonVariant{ButtonPrimary, ButtonSecondary, ButtonGhost, ButtonDanger} {
			Button(c, ButtonOptions{Variant: v, Label: "按钮"})
		}
		for _, s := range []ButtonState{StateHovered, StatePressed, StateDisabled, StateLoading} {
			Button(c, ButtonOptions{Variant: ButtonSecondary, State: s, Label: "状态"})
		}
		IconButton(c, IconButtonOptions{Glyph: "←", Label: "后退"})
		IconTextButton(c, ButtonOptions{Icon: testIcon, Label: "带图标"})
		ToolbarGroup(c, func() {
			Button(c, ButtonOptions{Label: "左"})
		})
		ToolbarSeparator(c)

		// Inputs and selections.
		TextField(c, TextFieldOptions{Value: &name, Label: "名称", Placeholder: "请输入"})
		TextField(c, TextFieldOptions{Value: &bio, Multiline: true, Label: "简介", Height: 80, Error: "长度不足"})
		SelectField(c, SelectFieldOptions{Selected: &selectValue, Options: []string{"Small", "Medium", "Large"}, Label: "尺寸"})
		CheckboxField(c, CheckboxFieldOptions{Checked: &checked, Label: "记住选择"})
		SwitchField(c, SwitchFieldOptions{On: &on, Label: "通知"})

		// Display components.
		Card(c, CardOptions{Title: "卡片", Detail: "次要信息"})
		ListItem(c, ListItemOptions{Title: "列表项", Subtitle: "副标题", Detail: "12月18日"})
		Chip(c, ChipOptions{Text: "标签", Active: active})
		Badge(c, BadgeOptions{Text: "99", Tone: BadgeAccent})
		EmptyState(c, EmptyStateOptions{Title: "暂无内容", Detail: "这里还没有东西"})
		Skeleton(c, SkeletonOptions{})
		Divider(c, DividerOptions{})
		Kbd(c, "⌘K")

		// Overlay and navigation controls.
		anchor := Button(c, ButtonOptions{Label: "锚点"})
		Popover(c, PopoverOptions{Anchor: anchor, Open: &panelOpen, Title: "弹层"})
		Modal(c, ModalOptions{Open: &panelOpen, Title: "对话框", CloseLabel: "关闭"})
		SegmentedControl(c, SegmentedOptions{Selected: &seg, Labels: []string{"列表", "网格"}})
		TabStrip(c, TabStripOptions{Selected: &tab, Labels: []string{"文件", "搜索"}})
	}, 1000, 800)

	for _, want := range []string{"按钮", "状态", "名称", "简介", "尺寸", "卡片", "列表项", "标签", "99", "暂无内容", "弹层", "对话框"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts: %v", want, tt.Texts())
		}
	}
}
