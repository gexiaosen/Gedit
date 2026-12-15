package main

import (
	"fmt"

	"github.com/gexiaosen/gedit/internal/autostart"
	"github.com/gexiaosen/gedit/internal/prefs"
)

// cmdAutostart inspects or toggles the login-launch registration, keeping the
// persisted preference and the on-disk registration in sync. `off` also
// cleans up the registration file, which doubles as the uninstall cleanup
// path. A debug/prerelease build reports unsupported and never writes one.
func (c *cli) cmdAutostart(argv []string) int {
	sub := "status"
	if len(argv) > 0 {
		sub = argv[0]
	}
	mgr := autostart.Default()
	p := prefs.Load(c.root)

	switch sub {
	case "status":
		break
	case "on":
		p.Autostart = true
		if err := p.Save(c.root); err != nil {
			return c.failBusiness("保存偏好失败: %v", err)
		}
		if err := mgr.Reconcile(true); err != nil {
			return c.failBusiness("启用启动项失败: %v", err)
		}
	case "off":
		p.Autostart = false
		if err := p.Save(c.root); err != nil {
			return c.failBusiness("保存偏好失败: %v", err)
		}
		if err := mgr.Uninstall(); err != nil {
			return c.failBusiness("清理启动项失败: %v", err)
		}
	default:
		return c.failUsage("未知 autostart 子命令: %s（status / on / off）", sub)
	}

	registered := mgr.Enabled()
	allowed := mgr.RegisterAllowed()
	if !c.json {
		fmt.Fprintf(c.stdout, "平台支持: %t\n", mgr.Supported())
		fmt.Fprintf(c.stdout, "允许注册: %t\n", allowed)
		fmt.Fprintf(c.stdout, "已注册: %t\n", registered)
		fmt.Fprintf(c.stdout, "偏好: %t\n", p.Autostart)
	}
	c.emit(map[string]any{
		"supported":  mgr.Supported(),
		"allowed":    allowed,
		"registered": registered,
		"pref":       p.Autostart,
	})
	return exitOK
}
