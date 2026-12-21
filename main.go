package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"deepmac/internal/probe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	probeID := flag.String("probe", probe.ProbeIME, "probe page: ime | list | motion | md | chrome | web | a11y")
	width := flag.Int("width", 1180, "window width")
	height := flag.Int("height", 820, "window height")
	shot := flag.String("shot", "", "capture the window's last rendered frame to this PNG file, then quit")
	delay := flag.Duration("delay", 2*time.Second, "how long to wait for the page to settle before -shot")
	flag.Parse()

	app := probe.NewApp()
	app.Probe = *probeID
	probe.SetupMenu(app)

	mygo.App.WhenReady(func() {
		app.Win = mygo.NewWindow(mygo.WindowOptions{
			Title:                "DeepMac · 阶段 0 可行性探针",
			Width:                *width,
			Height:               *height,
			MinWidth:             920,
			MinHeight:            620,
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 14, Y: 14},
			Vibrancy:             mygo.VibrancySidebar,
			BackgroundColor:      "light-dark(#f4f4f5, #0b0b0c)",
			StateKey:             "deepmac-phase0",
			Content:              ui.View(app.Root),
		})
		app.OnWindowReady()
		app.Win.Focus()
		if *shot != "" {
			go func() {
				time.Sleep(*delay)
				app.Win.Focus()
				app.Win.Invalidate()
				time.Sleep(400 * time.Millisecond)
				deadline := time.Now().Add(15 * time.Second)
				for {
					png, err := app.Win.CapturePage()
					if err == nil {
						if werr := os.WriteFile(*shot, png, 0o644); werr != nil {
							log.Fatalf("write %s: %v", *shot, werr)
						}
						fmt.Printf("[shot] %s (%d bytes)\n", *shot, len(png))
						os.Exit(0)
					}
					if time.Now().After(deadline) {
						log.Fatalf("capture %s: %v", *shot, err)
					}
					time.Sleep(120 * time.Millisecond)
				}
			}()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
