package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	updater "rove/internal/update"
)

const (
	updateStartDelay    = 5 * time.Second
	updateCheckInterval = 6 * time.Hour
)

// StartUpdates applies the saved channel and begins the background checks.
func (a *App) StartUpdates() {
	c := a.ensureUpdater()
	c.SetOnChange(a.Repaint)
	a.applyUpdateChannel()
	if !a.backgroundCheck.Load() || !c.Enabled() {
		return
	}
	go func() {
		time.Sleep(updateStartDelay)
		a.checkUpdates(false)
		ticker := time.NewTicker(updateCheckInterval)
		defer ticker.Stop()
		for range ticker.C {
			a.checkUpdates(false)
		}
	}()
}

// applyUpdateChannel hands the saved choice to the updater.
func (a *App) applyUpdateChannel() {
	a.ensureUpdater().SetChannel(updater.ValidChannel(a.settings.UpdateChannel))
}

// syncUpdatePrefs hands the background goroutine a race-free snapshot of the
// settings it reads.
func (a *App) syncUpdatePrefs() {
	a.autoInstall.Store(a.settings.AutoInstall)
	a.backgroundCheck.Store(a.settings.BackgroundCheck)
}

// checkUpdates asks GitHub Releases for a newer version. Background checks
// stay quiet unless they find something; a manual check reports every result.
func (a *App) checkUpdates(manual bool) {
	if !manual && !a.backgroundCheck.Load() {
		return
	}
	c := a.ensureUpdater()
	if !c.Enabled() {
		if manual {
			a.toast(a.tr("Updates unavailable"), a.tr("This build cannot update itself. Install a packaged release, or update with the package manager that installed it."), "error")
		}
		return
	}
	status, err := c.Check(context.Background())
	if err != nil {
		if !manual {
			return
		}
		if updater.IsNotPublished(err) {
			a.toast(a.tr("No release is published yet"), a.tr("Try again when the next release is out, or switch channels in Settings → Updates."), "")
			return
		}
		a.toast(a.tr("Cannot check for updates"), err.Error(), "error")
		return
	}
	switch status.Phase {
	case updater.PhaseAvailable:
		a.toast(a.tr("Update available"), a.tr("Rove %s is available.", status.Version), "success")
		if a.autoInstall.Load() {
			go a.installUpdate()
		}
	case updater.PhaseUpToDate:
		if manual {
			a.toast(a.tr("You're up to date"), a.tr("Rove %s is the latest version.", updater.CurrentVersion()), "success")
		}
	}
}

// installUpdate downloads the found update and stages it in place.
func (a *App) installUpdate() {
	err := a.ensureUpdater().Install(context.Background())
	if err != nil {
		a.toast(a.tr("Cannot install update"), err.Error(), "error")
		return
	}
	status := a.ensureUpdater().Status()
	if status.Phase != updater.PhaseReady {
		return
	}
	a.toast(a.tr("Update installed"), a.tr("Restart Rove to use version %s.", status.Version), "success")
}

// restartForUpdate quits and starts the newly installed version.
func (a *App) restartForUpdate() {
	a.CloseOverlay()
	mygo.App.Relaunch()
}

// ensureUpdater makes the checker for windows built without NewApp, as tests.
func (a *App) ensureUpdater() *updater.Checker {
	if a.updates == nil {
		a.updates = updater.New()
	}
	return a.updates
}

// updateStatus is the updater snapshot, safe for windows without one.
func (a *App) updateStatus() updater.Status {
	if a.updates == nil {
		return updater.Status{}
	}
	return a.updates.Status()
}

// updatesEnabled reports whether this build can update itself.
func (a *App) updatesEnabled() bool {
	return a.updates != nil && a.updates.Enabled()
}

// settingsUpdates is the Updates section.
func (a *App) settingsUpdates(c *ui.Context) {
	t := a.T
	enabled := a.updatesEnabled()
	status := a.updateStatus()
	a.settingsHead(c, a.tr("Updates"), a.tr("Keep Rove current, or check for a newer version."))

	a.settingsCard(c, func() {
		a.settingsRow(c, a.tr("Version"), a.tr("The version of Rove running now."), func() {
			ui.Text(c, updater.CurrentVersion()).Font(TerminalFont).
				FontSize(a.fontSize(11.5)).TextColor(t.Muted)
		})
		a.settingsDivider(c)
		a.settingsRow(c, a.tr("Status"), a.updateStatusAbout(status, enabled), func() {
			label, color := a.updateStatusLabel(status, enabled), t.Muted
			switch status.Phase {
			case updater.PhaseAvailable:
				color = t.Accent
			case updater.PhaseReady:
				color = t.Done
			case updater.PhaseFailed:
				color = t.Blocked
			}
			ui.Text(c, label).FontSize(a.fontSize(11.5)).TextColor(color)
			switch {
			case !enabled, status.Busy():
				// The check or install in flight updates this row.
			case status.Phase == updater.PhaseAvailable || status.InstallFailed():
				a.settingsButton(c, a.tr("Install update"), true, false, func() { go a.installUpdate() })
			case status.Phase == updater.PhaseReady:
				a.settingsButton(c, a.tr("Restart now"), true, false, a.restartForUpdate)
			default:
				a.settingsButton(c, a.tr("Check for updates"), false, false, func() { go a.checkUpdates(true) })
			}
		})
	})

	a.settingsCard(c, func() {
		a.settingsRowWhen(c, enabled, a.tr("Update channel"), a.tr("Stable releases, or development builds as well."), func() {
			a.settingsSegmentedOn(c, updateChannelNames, &a.settings.UpdateChannel, func(int) {
				a.applyUpdateChannel()
				if enabled {
					go a.checkUpdates(false)
				}
			})
		})
		a.settingsDivider(c)
		a.settingsRowWhen(c, enabled, a.tr("Install automatically"), a.tr("Download and install updates as they appear; restart when you are ready."), func() {
			ui.Box(c).Label(a.tr("Install updates automatically")).Children(func() {
				a.settingsToggle(c, &a.settings.AutoInstall)
				a.syncUpdatePrefs()
			})
		})
		a.settingsDivider(c)
		a.settingsRowWhen(c, enabled, a.tr("Check in the background"), a.tr("Check for updates at launch and every few hours."), func() {
			ui.Box(c).Label(a.tr("Check for updates in the background")).Children(func() {
				before := a.backgroundCheck.Load()
				a.settingsToggle(c, &a.settings.BackgroundCheck)
				a.syncUpdatePrefs()
				if !before && a.backgroundCheck.Load() {
					go a.checkUpdates(false)
				}
			})
		})
	})

	if status.Notes != "" && (status.HasUpdate() || status.InstallFailed()) {
		a.settingsCard(c, func() {
			ui.Column(c).FillWidth().Padding(14, 16).Gap(6).Children(func() {
				ui.Text(c, a.tr("Release notes")).FontSize(a.fontSize(12.5)).FontWeight(600).TextColor(t.Foreground)
				ui.Text(c, status.Notes).FontSize(a.fontSize(11.5)).TextColor(t.Muted).Wrap()
			})
		})
	}

	if enabled {
		a.settingsNote(c, "refresh-cw", a.tr("Updates are signed and checked against GitHub Releases. Your terminals keep running in herdr-core while Rove restarts."))
	} else {
		a.settingsNote(c, "refresh-cw", a.tr("This build cannot update itself. Install a packaged release, or update with the package manager that installed it."))
	}
}

// updateStatusLabel is the short state on the right of the Status row.
func (a *App) updateStatusLabel(status updater.Status, enabled bool) string {
	if !enabled {
		return a.tr("Unavailable")
	}
	switch status.Phase {
	case updater.PhaseChecking:
		return a.tr("Checking…")
	case updater.PhaseUpToDate:
		return a.tr("Up to date")
	case updater.PhaseAvailable:
		return a.tr("Update available")
	case updater.PhaseDownloading:
		if status.Total > 0 {
			return fmt.Sprintf("%d%%", status.Downloaded*100/status.Total)
		}
		return a.tr("Downloading…")
	case updater.PhaseReady:
		return a.tr("Ready to restart")
	case updater.PhaseFailed:
		if status.InstallFailed() {
			return a.tr("Install failed")
		}
		return a.tr("Check failed")
	default:
		return a.tr("Not checked yet")
	}
}

// updateStatusAbout is the sentence under the Status row.
func (a *App) updateStatusAbout(status updater.Status, enabled bool) string {
	if !enabled {
		return a.tr("This build cannot update itself. Install a packaged release, or update with the package manager that installed it.")
	}
	switch status.Phase {
	case updater.PhaseChecking:
		return a.tr("Asking GitHub Releases for the latest version.")
	case updater.PhaseUpToDate:
		return a.tr("Rove %s is the latest version.", updater.CurrentVersion())
	case updater.PhaseAvailable:
		return a.tr("Rove %s is available.", status.Version)
	case updater.PhaseDownloading:
		return a.tr("Downloading Rove %s…", status.Version)
	case updater.PhaseReady:
		return a.tr("Rove %s is installed. Restart to finish.", status.Version)
	case updater.PhaseFailed:
		if status.InstallFailed() {
			return status.Err
		}
		if updater.IsNotPublished(errors.New(status.Err)) {
			return a.tr("No release is published on this channel yet.")
		}
		return status.Err
	default:
		return a.tr("Check for a newer version of Rove.")
	}
}
