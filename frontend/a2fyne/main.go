// a2fyne is the desktop frontend of izapple2: a window with menus, a side panel
// with the drives, the cards and the machine, and dialogs to configure it all.
package main

import (
	"fmt"
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"github.com/pkg/profile"

	"github.com/ivanizag/izapple2"
)

const (
	appID   = "io.github.ivanizag.izapple2"
	appName = "izapple2"
	appURL  = "https://github.com/ivanizag/izapple2"
)

func main() {
	settings, err := izapple2.GetCommandLineConfiguration()
	if err != nil {
		// The window opens anyway, with the machine off and the error shown
		fmt.Printf("Error: %v\n", err)
	}

	if settings["showconfig"] == "true" {
		// It shows the configuration and ends the process
		if _, err := izapple2.CreateAppleFromConfiguration(settings); err != nil {
			fmt.Printf("Error: %v\n", err)
		}
		os.Exit(1)
	}

	if settings["profile"] == "true" {
		// See the log with:
		//    go tool pprof --pdf a2fyne /tmp/profile329536248/cpu.pprof > profile.pdf
		defer profile.Start().Stop()
	}

	app.SetMetadata(fyne.AppMetadata{
		ID:   appID,
		Name: appName,
		Icon: iconApp,
		// All the changes to the interface go through fyne.Do
		Migrations: map[string]bool{"fyneDo": true},
	})

	u := newUI(app.NewWithID(appID))
	u.run(settings, err)
}
