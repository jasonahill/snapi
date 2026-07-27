package local

import (
	"fmt"
	"os"
	"runtime"
)

// For returns the supervisor for this operating system. Each platform has
// exactly one sensible user-level supervisor, so the choice is the platform
// rather than a configurable preference:
//
//	darwin   launchd  LaunchAgent in ~/Library/LaunchAgents
//	linux    systemd  user unit in ~/.config/systemd/user
//	windows  schtasks Task Scheduler task under \snapi
//
// The kind recorded at registration is checked against this on later commands,
// so a registration written on one platform is never acted on with another
// platform's tooling.
func For(cacheRoot string, newLaunchd, newSystemd, newSchtasks func(string) Provider) (Provider, string, error) {
	switch runtime.GOOS {
	case "darwin":
		return newLaunchd(cacheRoot), "launchd", nil
	case "linux":
		return newSystemd(cacheRoot), "systemd", nil
	case "windows":
		return newSchtasks(cacheRoot), "schtasks", nil
	default:
		return nil, "", fmt.Errorf("local supervision is not supported on %s", runtime.GOOS)
	}
}

// CurrentUID is the launchd domain's user id. Other platforms do not need it.
func CurrentUID() int { return os.Getuid() }
