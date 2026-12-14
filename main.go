// Rove is a window for herdr-core: spaces, tabs and panes of terminals and
// agents, drawn with MyGo's native UI.
package main

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"rove/internal/diag"
	"rove/internal/herdr"
	"rove/internal/rex"
	myui "rove/internal/ui"
)

func main() {
	// Answer SIGUSR1 with the Go stacks from the start: a window that hangs
	// before it is ready leaves a report too.
	if dir, err := mygo.App.Path(mygo.PathLogs); err == nil {
		diag.Install(filepath.Join(dir, "goroutines.txt"))
	} else {
		log.Printf("diag: no folder for a goroutine dump: %v", err)
	}
	myui.RegisterFonts()
	theme := myui.ThemeByName("graphite")
	app := myui.NewApp(nil, theme)
	// Register before Run: a click can launch the app, and arrives while the
	// first window is still being built.
	mygo.App.OnNotificationClick(app.HandleNotificationClick)
	app.LoadSettings()
	mygo.App.WhenReady(func() {
		app.StartLocalization()
		myui.InstallMenu()
		point := mygo.Point{X: 12, Y: 16}
		app.Win = mygo.NewWindow(mygo.WindowOptions{
			Title:                "Rove",
			Width:                1280,
			Height:               820,
			StateKey:             "main",
			TitleBarStyle:        mygo.TitleBarHidden,
			TitleBarHeight:       42,
			TrafficLightPosition: &point,
			BackgroundColor:      "light-dark(#f6f7f9, #131518)",
			Content:              ui.View(app.View),
		})
		// Start in the desktop's appearance, and follow it while the
		// appearance asks for the system's.
		app.SetSystemAppearance(mygo.Theme.IsDark())
		app.StartAppearance()
		mygo.Theme.OnUpdated(func() {
			if mygo.Theme.Source() != mygo.ThemeSystem {
				return // the window forces light or dark
			}
			app.SetSystemAppearance(mygo.Theme.IsDark())
		})
		session, err := connect(app)
		if err != nil {
			app.Fail(err)
			return
		}
		app.Attach(session)
		app.StartUpdates()
		app.ServeControl()
		if overlay := os.Getenv("ROVE_OVERLAY"); overlay != "" {
			app.OpenOverlay(overlay)
		}
		if shot := os.Getenv("ROVE_SHOT"); shot != "" {
			go func() {
				delay := 4 * time.Second
				if v := os.Getenv("ROVE_SHOT_DELAY"); v != "" {
					if secs, err := strconv.Atoi(v); err == nil {
						delay = time.Duration(secs) * time.Second
					}
				}
				time.Sleep(delay)
				png, err := app.Win.CapturePage()
				if err != nil {
					log.Printf("capture: %v", err)
				} else if err := os.WriteFile(shot, png, 0o644); err != nil {
					log.Printf("capture: %v", err)
				} else {
					log.Printf("captured %s", shot)
				}
				if os.Getenv("ROVE_EXIT") != "" {
					app.Win.Close()
				}
			}()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	os.Exit(0)
}

// connect reaches the server the window shows. ROVE_SERVER picks it: "herdr"
// for herdr-core, which is the default, or "rex" for a Rex server on this
// machine or the one REX_SERVER names. The window is the same either way.
func connect(app *myui.App) (myui.Backend, error) {
	switch strings.ToLower(os.Getenv("ROVE_SERVER")) {
	case "rex":
		backend, err := rex.Open()
		if err != nil {
			return nil, err
		}
		backend.OnChange(app.Repaint)
		return backend, nil
	}
	return herdr.Connect("", app.Repaint)
}
