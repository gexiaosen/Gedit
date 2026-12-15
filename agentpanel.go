package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/agent"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/mcp"
)

// agentPanelState holds everything the Agent/MCP panel shows and edits. The
// panel lives in this file; app.go only owns the embedded field, the toggle
// button and the split placement.
type agentPanelState struct {
	open  bool
	width float32
	tab   int

	manager *mcp.Manager
	runner  *agent.Runner

	// MCP server snapshot, listings and the tool-call scratch state.
	statuses   []mcp.Status
	statusErr  string
	selServer  int
	selTool    int
	toolArgs   string
	toolResult string
	toolErr    string
	addName    string
	addCommand string
	addArgs    string
	addErr     string

	// Built-in action scratch state: the selected action, its parameter
	// inputs, the current dry-run plan and the last apply message.
	actionIdx      int
	lastAction     int
	paramVals      []string
	contextRef     string
	plan           *agent.Plan
	previewMsg     string
	previewChanges []agent.Change
	agentMsg       string

	// History loaded from .gedit/agent-log.jsonl.
	history    []agent.LogEntry
	historyErr string

	loaded bool
}

// init wires the manager and runner for a library root and defaults the panel
// width. It is called once from newApp.
func (s *agentPanelState) init(root string) {
	s.width = 320
	s.manager = mcp.NewManager(root)
	s.runner = agent.New(root)
	s.resyncParams()
}

// resyncParams keeps paramVals aligned with the selected action's parameters,
// preserving whatever was typed for parameters that still exist.
func (s *agentPanelState) resyncParams() {
	if s.actionIdx >= len(agent.Registry) {
		s.actionIdx = 0
	}
	act := agent.Registry[s.actionIdx]
	vals := make([]string, len(act.Params))
	for i := range vals {
		if i < len(s.paramVals) {
			vals[i] = s.paramVals[i]
		}
	}
	s.paramVals = vals
	s.lastAction = s.actionIdx
}

// mainSplit places the Agent panel as the right-hand split when open. It is
// the only layout call app.go makes for this feature.
func (a *app) mainSplit(c *ui.Context) {
	body := func() {
		ui.Split(c, &a.sidebar, func() {
			a.sidebarView(c)
		}, func() {
			a.readingPane(c)
		}).SplitGap(0).SplitReset(276).SplitLimits(ui.SplitLimits{
			FirstMin: 210, FirstMax: 380, SecondMin: 520,
		}).Fill()
	}
	if !a.agent.open {
		body()
		return
	}
	ui.Split(c, &a.agent.width, body, func() {
		a.agentPanel(c)
	}).SplitSecond().SplitGap(0).SplitReset(320).SplitLimits(ui.SplitLimits{
		FirstMin: 480, SecondMin: 260, SecondMax: 420,
	}).Fill()
}

// agentPanel draws the tabbed panel: MCP servers/tools, built-in actions and
// the execution history.
func (a *app) agentPanel(c *ui.Context) {
	t := c.Theme()
	s := &a.agent
	if !s.loaded {
		s.loaded = true
		a.refreshMCP()
		a.refreshHistory()
	}

	ui.Column(c).Fill().Background(t.Background).Padding(8, 10, 8, 10).Gap(8).Children(func() {
		ui.Segmented(c, &s.tab, "MCP", i18n.T("ap.tabActions"), i18n.T("ap.tabHistory")).FillEqually()
		switch s.tab {
		case 0:
			a.mcpPanel(c)
		case 1:
			a.actionPanel(c)
		default:
			a.historyPanel(c)
		}
	})
}

// ---- MCP section ----

func (a *app) mcpPanel(c *ui.Context) {
	t := c.Theme()
	s := &a.agent

	ui.Row(c).Gap(6).Children(func() {
		ui.Text(c, i18n.T("ap.mcpServers")).Bold().Grow(1)
		if ui.Button(c, i18n.T("ac.refresh")).FontSize(11).Height(22).Padding(0, 6).Clicked() {
			a.refreshMCP()
		}
	})
	if s.statusErr != "" {
		ui.Text(c, s.statusErr).FontSize(10.5).TextColor(t.Danger).MaxLines(2)
	}

	ui.Scroll(c).Grow(1).Children(func() {
		for i := range s.statuses {
			st := &s.statuses[i]
			ui.Row(c).Gap(6).Padding(6, 0).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, st.Name).FontSize(13).MaxLines(1)
					ui.Text(c, mcpStateZh(st.State, len(st.Tools), st.ResourcesUnsupported, st.PromptsUnsupported)).
						FontSize(10.5).TextColor(t.TextMuted).MaxLines(1)
					if st.Detail != "" {
						ui.Text(c, st.Detail).FontSize(10).TextColor(t.Danger).MaxLines(2)
					}
				})
				if ui.Button(c, i18n.T("ap.choose")).FontSize(11).Height(22).Padding(0, 6).Clicked() {
					s.selServer = i
					s.selTool = 0
					s.toolResult, s.toolErr = "", ""
				}
				sw := ui.Switch(c, &st.Enabled)
				if sw.Changed() {
					a.toggleServer(st.Name, st.Enabled)
				}
				if ui.Button(c, i18n.T("ap.delete")).FontSize(11).Height(22).Padding(0, 6).Clicked() {
					a.removeServer(st.Name)
				}
			})

			if i == s.selServer && len(st.Tools) > 0 {
				a.toolList(c, st)
			}
		}

		a.addServerForm(c)
	})
}

// toolList renders the selected server's tools and the argument/result box.
func (a *app) toolList(c *ui.Context, st *mcp.Status) {
	t := c.Theme()
	s := &a.agent
	ui.Column(c).Gap(6).Padding(6, 8).Background(rowSelected(t)).Children(func() {
		for j, tool := range st.Tools {
			btn := ui.Button(c, tool.Name).FontSize(12).Height(24).Padding(0, 6)
			if btn.Clicked() {
				s.selTool = j
				s.toolResult, s.toolErr = "", ""
			}
			ui.Text(c, schemaSummary(tool.Description, tool.InputSchema)).
				FontSize(10.5).TextColor(t.TextMuted).MaxLines(2)
		}
		if len(st.Tools) > 0 && s.selTool < len(st.Tools) {
			ui.TextInput(c, &s.toolArgs).Label(i18n.T("ap.toolArgsLabel")).Placeholder(`{"key": "value"}`)
			if ui.PrimaryButton(c, i18n.T("ap.callTool")).Clicked() {
				a.callSelectedTool(st, st.Tools[s.selTool].Name)
			}
			if s.toolErr != "" {
				ui.Text(c, s.toolErr).FontSize(10.5).TextColor(t.Danger).MaxLines(3)
			}
			if s.toolResult != "" {
				ui.Scroll(c).Height(120).Children(func() {
					ui.Text(c, s.toolResult).FontSize(11).TextColor(t.TextMuted)
				})
			}
		}
		a.resourcePromptLines(c, st)
	})
}

func (a *app) resourcePromptLines(c *ui.Context, st *mcp.Status) {
	t := c.Theme()
	var res, prompt string
	if st.ResourcesUnsupported {
		res = i18n.T("ap.resourceUnsupported")
	} else {
		names := make([]string, 0, len(st.Resources))
		for _, r := range st.Resources {
			names = append(names, r.Name)
		}
		res = "资源: " + strings.Join(names, ", ")
		if len(names) == 0 {
			res = i18n.T("ap.resourceNone")
		}
	}
	if st.PromptsUnsupported {
		prompt = i18n.T("ap.promptUnsupported")
	} else {
		names := make([]string, 0, len(st.Prompts))
		for _, p := range st.Prompts {
			names = append(names, p.Name)
		}
		prompt = "提示词: " + strings.Join(names, ", ")
		if len(names) == 0 {
			prompt = i18n.T("ap.promptNone")
		}
	}
	ui.Text(c, res).FontSize(10).TextColor(t.TextMuted).MaxLines(1)
	ui.Text(c, prompt).FontSize(10).TextColor(t.TextMuted).MaxLines(1)
}

func (a *app) addServerForm(c *ui.Context) {
	t := c.Theme()
	s := &a.agent
	ui.Column(c).Gap(6).Padding(6, 0).Children(func() {
		ui.Text(c, i18n.T("ap.addServer")).Bold()
		ui.TextInput(c, &s.addName).Label(i18n.T("ap.addNameLabel")).Placeholder("my-server")
		ui.TextInput(c, &s.addCommand).Label(i18n.T("ap.addCommandLabel")).Placeholder("npx")
		ui.TextInput(c, &s.addArgs).Label(i18n.T("ap.addArgsLabel")).Placeholder("-y my-mcp-server")
		if s.addErr != "" {
			ui.Text(c, s.addErr).FontSize(10.5).TextColor(t.Danger)
		}
		if ui.Button(c, i18n.T("ap.addEnable")).Clicked() {
			a.addServer()
		}
	})
}

// ---- built-in action section ----

func (a *app) actionPanel(c *ui.Context) {
	t := c.Theme()
	s := &a.agent
	if s.lastAction != s.actionIdx {
		s.resyncParams()
	}

	labels := make([]string, len(agent.Registry))
	for i, act := range agent.Registry {
		labels[i] = act.Label
	}
	sel := ui.SelectBase(c, &s.actionIdx)
	sel.Trigger.Padding(6, 10).Border(1, t.Border).Children(func() {
		ui.Text(c, labels[s.actionIdx])
	})
	sel.Popup(func(panel ui.Element) {
		panel.Padding(4).Background(t.Background).Border(1, t.Border)
		for i, label := range labels {
			item := sel.Item(i).Padding(6, 10)
			if item.Highlighted() {
				item.Background(rowSelected(t))
			}
			item.Children(func() { ui.Text(c, label) })
		}
	})

	act := agent.Registry[s.actionIdx]
	for i, p := range act.Params {
		ui.TextInput(c, &s.paramVals[i]).Label(p.Label).Placeholder(p.Hint)
	}
	ui.TextInput(c, &s.contextRef).Label(i18n.T("ap.contextRef")).Placeholder("#block 或选区文本")

	ui.Row(c).Gap(6).Children(func() {
		if ui.Button(c, i18n.T("ap.previewDry")).Clicked() {
			a.planAction()
		}
		if ui.PrimaryButton(c, i18n.T("ap.apply")).Clicked() {
			a.applyAction()
		}
	})

	if s.previewMsg != "" {
		ui.Text(c, s.previewMsg).FontSize(11.5).Bold()
	}
	ui.Scroll(c).Grow(1).Children(func() {
		for _, ch := range s.previewChanges {
			ui.Column(c).Gap(2).Padding(4, 0).Children(func() {
				ui.Text(c, fmt.Sprintf("%s  %d → %d 字节", ch.Rel, ch.OldSize, ch.NewSize)).FontSize(12)
				for _, h := range ch.Hunks {
					if h.Old != "" {
						ui.Text(c, fmt.Sprintf("行 %d: - %s", h.Line, h.Old)).FontSize(10.5).TextColor(t.Danger)
					}
					if h.New != "" {
						ui.Text(c, fmt.Sprintf("行 %d: + %s", h.Line, h.New)).FontSize(10.5).TextColor(t.Success)
					}
				}
			})
		}
	})
	if s.agentMsg != "" {
		ui.Text(c, s.agentMsg).FontSize(11).TextColor(t.TextMuted)
	}
}

// ---- history section ----

func (a *app) historyPanel(c *ui.Context) {
	t := c.Theme()
	s := &a.agent
	if s.historyErr != "" {
		ui.Text(c, s.historyErr).FontSize(10.5).TextColor(t.Danger)
	}
	if len(s.history) == 0 {
		ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("ap.noHistory")).FontSize(13).TextColor(t.TextMuted)
		})
		return
	}
	ui.Scroll(c).Grow(1).Children(func() {
		for _, e := range s.history {
			ui.Column(c).Gap(2).Padding(6, 0).Children(func() {
				ui.Row(c).Gap(6).Children(func() {
					ui.Text(c, e.At).FontSize(10.5).TextColor(t.TextMuted)
					ui.Text(c, e.Label).FontSize(12.5).Bold().Grow(1)
					badge := i18n.T("ap.badgeReadonly")
					if e.Applied {
						badge = i18n.T("ap.badgeApplied")
					}
					if e.Status == "failed" {
						badge = i18n.T("ap.badgeFailed")
					}
					ui.Text(c, badge).FontSize(10).TextColor(t.TextMuted)
				})
				if e.Result != "" {
					ui.Text(c, e.Result).FontSize(11).TextColor(t.TextMuted).MaxLines(3)
				}
				if len(e.Files) > 0 {
					ui.Text(c, i18n.T("ap.files", map[string]any{"Files": strings.Join(e.Files, ", ")})).FontSize(10).TextColor(t.TextMuted)
				}
			})
		}
	})
}

// ---- actions wired to the runner and manager ----

func (a *app) refreshMCP() {
	s := &a.agent
	ctx, cancel := context.WithTimeout(context.Background(), mcp.DefaultCallTimeout)
	defer cancel()
	s.statuses = s.manager.Refresh(ctx)
	s.statusErr = ""
	if s.selServer >= len(s.statuses) {
		s.selServer = 0
	}
}

func (a *app) refreshHistory() {
	entries, err := a.agent.runner.LoadLog()
	a.agent.history = entries
	if err != nil {
		a.agent.historyErr = err.Error()
	} else {
		a.agent.historyErr = ""
	}
}

func (a *app) callSelectedTool(st *mcp.Status, toolName string) {
	s := &a.agent
	ctx, cancel := context.WithTimeout(context.Background(), mcp.DefaultCallTimeout)
	defer cancel()
	client, err := s.manager.Connect(ctx, st.Name)
	if err != nil {
		s.toolErr = err.Error()
		return
	}
	var args map[string]any
	if strings.TrimSpace(s.toolArgs) != "" {
		if err := json.Unmarshal([]byte(s.toolArgs), &args); err != nil {
			s.toolErr = "参数 JSON 解析失败: " + err.Error()
			return
		}
	}
	if args == nil {
		args = map[string]any{}
	}
	res, err := client.CallTool(ctx, toolName, args)
	if err != nil {
		s.toolErr = err.Error()
		return
	}
	if res.IsError {
		s.toolErr = res.Text()
		return
	}
	s.toolResult = res.Text()
	s.toolErr = ""
}

func (a *app) planAction() {
	s := &a.agent
	act := agent.Registry[s.actionIdx]
	params := map[string]string{}
	for i, p := range act.Params {
		params[p.Name] = strings.TrimSpace(s.paramVals[i])
	}
	ctx := map[string]string{}
	if ref := strings.TrimSpace(s.contextRef); ref != "" {
		ctx["selection"] = ref
	}
	plan, err := s.runner.Plan(act.ID, params, ctx)
	if err != nil {
		s.agentMsg = i18n.T("cli.errorPrefix") + err.Error()
		return
	}
	s.plan = &plan
	s.previewMsg = plan.Message
	s.previewChanges = plan.Changes
	s.agentMsg = ""
}

func (a *app) applyAction() {
	s := &a.agent
	if s.plan == nil {
		a.planAction()
	}
	if s.plan == nil {
		return
	}
	s.runner.BudgetBytes = a.snapshotPolicy().BudgetBytes
	res, err := s.runner.Apply(*s.plan)
	if err != nil {
		s.agentMsg = i18n.T("cli.errorPrefix") + err.Error()
		return
	}
	s.agentMsg = res.Message
	a.refreshHistory()
}

func (a *app) addServer() {
	s := &a.agent
	cfg, err := s.manager.Load()
	if err != nil {
		s.addErr = err.Error()
		return
	}
	name := strings.TrimSpace(s.addName)
	command := strings.TrimSpace(s.addCommand)
	if name == "" || command == "" {
		s.addErr = "名称和命令不能为空"
		return
	}
	args := strings.Fields(s.addArgs)
	cfg.Servers = append(cfg.Servers, mcp.ServerConfig{
		Name: name, Command: command, Args: args, Enabled: true,
	})
	if err := s.manager.Save(cfg); err != nil {
		s.addErr = err.Error()
		return
	}
	s.addName, s.addCommand, s.addArgs, s.addErr = "", "", "", ""
	a.refreshMCP()
}

func (a *app) toggleServer(name string, enabled bool) {
	cfg, err := a.agent.manager.Load()
	if err != nil {
		return
	}
	for i := range cfg.Servers {
		if cfg.Servers[i].Name == name {
			cfg.Servers[i].Enabled = enabled
		}
	}
	_ = a.agent.manager.Save(cfg)
	a.refreshMCP()
}

func (a *app) removeServer(name string) {
	cfg, err := a.agent.manager.Load()
	if err != nil {
		return
	}
	kept := cfg.Servers[:0]
	for _, sc := range cfg.Servers {
		if sc.Name != name {
			kept = append(kept, sc)
		}
	}
	cfg.Servers = kept
	_ = a.agent.manager.Save(cfg)
	a.refreshMCP()
}

// ---- display helpers ----

func mcpStateZh(state string, tools int, resUnsupported, promptUnsupported bool) string {
	switch state {
	case mcp.StateConnected:
		return i18n.T("ap.statusConnected", map[string]any{"Tools": tools})
	case mcp.StateDisabled:
		return i18n.T("ap.statusDisabled")
	case mcp.StateError:
		return i18n.T("ap.statusError")
	}
	return state
}

// schemaSummary flattens a tool description and its JSON Schema into a short
// line for the panel. The schema is display-only; its values never become
// file paths or commands.
func schemaSummary(desc string, raw json.RawMessage) string {
	var schema struct {
		Properties map[string]struct {
			Type        string `json:"type"`
			Description string `json:"description"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	parts := []string{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &schema)
		for name, prop := range schema.Properties {
			mark := ""
			for _, req := range schema.Required {
				if req == name {
					mark = " 必填"
				}
			}
			parts = append(parts, fmt.Sprintf("%s(%s%s)", name, prop.Type, mark))
		}
	}
	desc = strings.TrimSpace(desc)
	if len(parts) == 0 {
		return desc
	}
	return desc + "；参数: " + strings.Join(parts, ", ")
}
