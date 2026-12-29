package appui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"deepmac/internal/i18n"
	"deepmac/internal/transport"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// 登录设备管理: the account's signed-in devices, matching the web client's
// Settings → Account → 登录设备管理 panel (GET /api/v0/users/auth_token/list,
// POST /api/v0/users/auth_token/revoke). Opening it turns the settings page
// into the device manager, the same way 我共享的链接 does for shares.

func (a *App) openLoginDevices() {
	if a.sharesOpen {
		a.closeSharedLinks()
	}
	a.devicesOpen = true
	a.deviceListScroll = ui.ScrollState{}
	a.deviceConfirm = ""
	a.deviceQueueGen++
	a.deviceQueue = nil
	a.deviceBusy = false
	a.devices = nil
	a.devicesLoading = true
	a.devicesLoaded = false
	a.devicesErr = false
	a.redraw()
	a.fetchLoginDevices()
}

func (a *App) closeLoginDevices() {
	if !a.devicesOpen && a.deviceConfirm == "" && len(a.deviceQueue) == 0 && !a.devicesLoading {
		return
	}
	a.devicesOpen = false
	a.deviceConfirm = ""
	a.deviceQueueGen++
	a.deviceQueue = nil
	a.deviceBusy = false
	a.devicesSeq++
	a.devicesLoading = false
	a.redraw()
}

// fetchLoginDevices reloads the device list. Existing rows stay visible while
// a reload is in flight; a failed load clears them and shows the error state
// with its retry button.
func (a *App) fetchLoginDevices() {
	if a.svc == nil {
		a.devicesLoading = false
		a.devicesErr = true
		a.devicesLoaded = true
		a.redraw()
		return
	}
	a.devicesSeq++
	gen := a.devicesSeq
	a.devicesLoading = true
	a.devicesErr = false
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		items, err := a.svc.LoginDevices(ctx)
		cancel()
		a.applyLoginDevices(gen, items, err)
	}()
}

func (a *App) applyLoginDevices(gen int, items []transport.LoginDevice, err error) {
	win := a.win
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Update(func() {
		if a.devicesSeq != gen || !a.devicesOpen {
			return
		}
		a.devicesLoading = false
		if err != nil {
			a.devices = nil
			a.devicesErr = true
			a.devicesLoaded = true
		} else {
			a.devices = items
			a.devicesErr = false
			a.devicesLoaded = true
		}
		a.redraw()
	})
}

func (a *App) confirmRevokeDevice(tokenID string) {
	if tokenID == "" {
		return
	}
	a.deviceConfirm = tokenID
	a.redraw()
}

func (a *App) deviceQueued(tokenID string) bool {
	for _, q := range a.deviceQueue {
		if q == tokenID {
			return true
		}
	}
	return false
}

// requestRevokeLoginDevice closes the confirmation and queues the sign-out.
// Like the web client, several queued devices are revoked one at a time and
// each row shows a spinner until its request (and list refresh) finishes.
func (a *App) requestRevokeLoginDevice(tokenID string) {
	a.deviceConfirm = ""
	tokenID = strings.TrimSpace(tokenID)
	if tokenID == "" || a.deviceQueued(tokenID) {
		a.redraw()
		return
	}
	a.deviceQueue = append(a.deviceQueue, tokenID)
	if !a.deviceBusy {
		a.deviceBusy = true
		a.runDeviceQueue()
	}
	a.redraw()
}

func (a *App) runDeviceQueue() {
	if len(a.deviceQueue) == 0 || a.svc == nil {
		a.deviceBusy = false
		a.redraw()
		return
	}
	id := a.deviceQueue[0]
	gen := a.deviceQueueGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		code, err := a.svc.RevokeLoginDevice(ctx, id)
		cancel()
		ok := err == nil && code == 0
		var devices []transport.LoginDevice
		listed := false
		if ok {
			// The web client reloads the list right after a revoke succeeds;
			// the row keeps its spinner until the fresh list is back.
			lctx, lcancel := context.WithTimeout(context.Background(), 15*time.Second)
			items, lerr := a.svc.LoginDevices(lctx)
			lcancel()
			if lerr == nil {
				devices = items
				listed = true
			}
		}
		win := a.win
		if win == nil || win.IsDestroyed() {
			return
		}
		win.Update(func() {
			if a.deviceQueueGen != gen {
				// The device manager was closed (or reopened) while the
				// request was in flight. Never let this stale completion
				// touch the new queue/list; if the panel is open again, a
				// fresh list fetch will reflect the revoke if it finished.
				if a.devicesOpen {
					a.fetchLoginDevices()
				}
				return
			}
			out := a.deviceQueue[:0]
			for _, q := range a.deviceQueue {
				if q != id {
					out = append(out, q)
				}
			}
			a.deviceQueue = out
			if ok {
				if listed {
					a.devices = devices
					a.devicesErr = false
					a.devicesLoaded = true
				} else {
					kept := a.devices[:0]
					for _, d := range a.devices {
						if d.TokenID != id {
							kept = append(kept, d)
						}
					}
					a.devices = kept
				}
			} else {
				switch code {
				case 2:
					a.showToast(T("当前设备登录未满 12 小时，暂时无法退出其他设备的登录"))
				case 1:
					a.showToast(T("请使用退出登录功能退出当前设备"))
				default:
					a.showToast(T("退出登录失败，请稍后重试"))
				}
			}
			if len(a.deviceQueue) > 0 && a.devicesOpen {
				a.runDeviceQueue()
			} else {
				a.deviceBusy = false
			}
			a.redraw()
		})
	}()
}

func deviceLoginTime(sec float64) string {
	if sec <= 0 {
		return ""
	}
	when := time.Unix(int64(sec), 0).In(time.Local)
	if i18n.English() {
		return when.Format("01/02/2006 3:04:05 PM")
	}
	return when.Format("2006/01/02 15:04:05")
}

func deviceTimeLabel(sec float64) string {
	if ts := deviceLoginTime(sec); ts != "" {
		return T("登录时间：") + ts
	}
	return T("登录时间：未知")
}

// loginDevicesPage renders the device manager as a full-panel page over the
// settings dialog, mirroring sharedLinksPage's slide/fade transition.
func (a *App) loginDevicesPage(c *ui.Context, p palette) {
	page := ui.Column(c).Key("devices-page").Absolute().Left(0).Top(0).Right(0).Bottom(0).Clip()
	target := float32(0)
	anim := motionModalOut
	if a.devicesOpen {
		target = 1
		anim = motionModalIn
	}
	t := page.AnimateTo("devices-open", target, anim)
	page.IgnoreInput(!a.devicesOpen || t < 0.5)
	if t <= 0.002 {
		return
	}
	page.Background(p.surface).Opacity(t).Translate((1-t)*18, 0)
	page.OnClick(func() {})
	page.Children(func() {
		ui.Row(c).FillWidth().Padding(14, 16, 10, 16).AlignItems(ui.Center).Gap(10).Children(func() {
			back := ui.Box(c).Key("devices-back").Size(28, 28).Radius(8).Center().
				Cursor(ui.CursorPointer).Label(T("返回账号管理")).OnClick(func() { a.closeLoginDevices() })
			back.Children(func() {
				appIcon(c, iconChevron, 15, p.muted).Rotate(180)
			})
			ui.Text(c, T("登录设备管理")).FontSize(15).FontWeight(640).TextColor(p.text).Grow(1)
			iconButton(c, p, iconX, 28, T("关闭设置"), func() {
				a.closeLoginDevices()
				a.closeSettings()
			})
		})
		switch {
		case a.devicesErr && len(a.devices) == 0:
			ui.Column(c).Key("devices-status").Grow(1).FillWidth().Center().Gap(8).Children(func() {
				appIcon(c, iconAlert, 26, p.faint)
				ui.Row(c).AlignItems(ui.Center).Gap(0).Children(func() {
					ui.Text(c, T("获取登录设备失败，")).FontSize(12).TextColor(p.muted)
					ui.Text(c, T("重试加载")).FontSize(12).TextColor(p.accent).
						Cursor(ui.CursorPointer).Label(T("重试加载")).OnClick(func() { a.fetchLoginDevices() })
				})
			})
		case a.devicesLoading && len(a.devices) == 0:
			a.loginDevicesSkeleton(c, p)
		default:
			ui.Scroll(c).Key("devices-scroll").FillWidth().Grow(1).TrackScroll(&a.deviceListScroll).Children(func() {
				ui.Column(c).FillWidth().Padding(0, 8, 12, 8).Children(func() {
					for i := range a.devices {
						a.loginDeviceRow(c, p, a.devices[i], i == len(a.devices)-1)
					}
				})
			})
		}
	})
}

// loginDevicesSkeleton mirrors the web panel's four placeholder rows shown
// while the first device list request is in flight.
func (a *App) loginDevicesSkeleton(c *ui.Context, p palette) {
	ui.Column(c).Key("devices-skeleton").Grow(1).FillWidth().Children(func() {
		for i := 0; i < 4; i++ {
			row := ui.Row(c).Key(fmt.Sprintf("device-skel:%d", i)).FillWidth().Height(60).
				AlignItems(ui.Center).Gap(12).Padding(0, 12)
			v := row.Keyframes("device-skel-pulse", breathingFrames, ui.KeyframeOptions{
				Repeat: ui.RepeatForever, NonMotion: true,
			})
			row.Opacity(0.45 + 0.55*v)
			row.Children(func() {
				ui.Box(c).WidthPercent(42).Height(22).Radius(6).Background(p.surfaceHov)
				ui.Box(c).Width(132).Height(22).Radius(6).Background(p.surfaceHov)
			})
		}
	})
}

// loginDeviceRow renders one table row: device name, OS, optional label tag
// and 当前设备 badge on the left, 登录时间 in the middle, and the sign-out
// action on the right for every device except the current one.
func (a *App) loginDeviceRow(c *ui.Context, p palette, d transport.LoginDevice, last bool) {
	row := ui.Row(c).Key("device:" + d.TokenID).FillWidth().Height(60).AlignItems(ui.Center)
	row.Children(func() {
		// Device column (54% of the table width, like the web layout).
		ui.Row(c).WidthPercent(54).Padding(0, 12).AlignItems(ui.Baseline).Gap(6).Clip().Children(func() {
			name := d.DeviceName
			if name == "" {
				name = T("未知设备")
			}
			ui.Text(c, name).FontSize(14).FontWeight(500).TextColor(p.text).MaxLines(1).Shrink(0)
			if d.OS != "" {
				ui.Text(c, d.OS).FontSize(12).TextColor(p.muted).MaxLines(1).Shrink(0)
			}
			if d.Label != nil && d.Label.Text != "" {
				// Device labels come from the server in Chinese; localize the
				// known ones so the English UI matches the web client.
				a.loginDeviceTag(c, p, T(d.Label.Text), d.Label.Style == "primary")
			}
			if d.IsCurrent {
				a.loginDeviceTag(c, p, T("当前设备"), true)
			}
		})
		// Login time column.
		ui.Row(c).Grow(1).Padding(0, 12).AlignItems(ui.Center).Clip().Children(func() {
			ui.Text(c, deviceTimeLabel(d.CreatedAt)).FontSize(14).TextColor(p.muted).MaxLines(1)
		})
		// Action column: fixed 34pt; current device has no sign-out action.
		ui.Box(c).Width(34).Height(60).Center().Shrink(0).Children(func() {
			if d.IsCurrent {
				return
			}
			if a.deviceQueued(d.TokenID) {
				spinner(c, p, 14)
				return
			}
			btn := ui.Box(c).Key("device-revoke:"+d.TokenID).Size(34, 34).Radius(17).Center().
				Cursor(ui.CursorPointer).Label(T("退出登录")).Tooltip(T("退出登录")).
				OnClick(func() { a.confirmRevokeDevice(d.TokenID) })
			bgT := ui.Transparent
			fgT := p.muted
			if btn.Hovered() {
				bgT = p.surfaceHov
				fgT = p.text
			}
			bg := btn.AnimateColor("device-revoke-bg", bgT, motionHover)
			fg := btn.AnimateColor("device-revoke-fg", fgT, motionHover)
			sc := btn.AnimateTo("device-revoke-press", pressScale(btn.Pressed()), motionPress)
			btn.Background(bg).Scale(sc, sc)
			btn.Children(func() {
				appIcon(c, iconLogout, 16, fg)
			})
		})
	})
	if !last {
		if p.paper {
			handRule(c, p, handSeed("device-row:"+d.TokenID))
		} else {
			ui.Box(c).Height(1).FillWidth().Background(p.hairline)
		}
	}
}

// loginDeviceTag is the small 11pt rounded badge used for labels and the
// 当前设备 marker: blue accent wash for primary/current tags, neutral
// surface for secondary labels, matching the web panel.
func (a *App) loginDeviceTag(c *ui.Context, p palette, text string, blue bool) {
	bg := p.surfaceHov
	fg := p.text
	if blue {
		bg = p.accent.Alpha(0.14)
		fg = p.accent
	}
	tag := ui.Row(c).Height(18).Padding(0, 4).Radius(4).Center().Shrink(0).Background(bg)
	tag.Children(func() {
		ui.Text(c, text).FontSize(11).LineHeight(1.2).TextColor(fg).MaxLines(1)
	})
}

// deviceRevokeConfirmOverlay asks before signing another device out.
func (a *App) deviceRevokeConfirmOverlay(c *ui.Context, p palette) {
	if a.deviceConfirm == "" {
		return
	}
	id := a.deviceConfirm
	layer := ui.Box(c).Key("device-revoke-layer").Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Modal().Center().Material(glass.Blur{Radius: 26}).
		Background(ui.RGBA(0, 0, 0, p.scrimA)).
		OnClick(func() {
			a.deviceConfirm = ""
			a.redraw()
		})
	layer.Children(func() {
		card := ui.Column(c).Width(360).MaxWidthPercent(90).
			Background(p.surface).Radius(18).
			Padding(20, 20, 16, 20).Gap(14).
			Shadow(0, 24, 64, 0, shadowColor(p, 0.45))
		if p.paper {
			handOutline(card, p, 18, 0x5DC2, handLineStrong)
		} else {
			card.Border(1, p.borderStrong)
		}
		card.OnClick(func() {})
		card.Children(func() {
			ui.Text(c, T("是否在该设备上退出登录？")).FontSize(16).FontWeight(640).TextColor(p.text)
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Spacer(c)
				pillGhostButton(c, p, T("取消"), func() {
					a.deviceConfirm = ""
					a.redraw()
				})
				btn := ui.Row(c).Key("device-revoke-confirm-btn").Height(32).Padding(0, 15).Radius(16).Center().
					Cursor(ui.CursorPointer).Label(T("退出登录")).OnClick(func() { a.requestRevokeLoginDevice(id) })
				bg := btn.AnimateColor("device-revoke-confirm", p.accent, motionHover)
				btn.Background(bg)
				btn.Children(func() {
					ui.Text(c, T("退出登录")).FontSize(12.5).FontWeight(600).TextColor(ui.Hex("#ffffff"))
				})
			})
		})
	})
}
