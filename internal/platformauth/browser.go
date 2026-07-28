package platformauth

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
)

func OpenBrowser(target string) error {
	var name string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		name, args = "open", []string{target}
	case "linux":
		name, args = "xdg-open", []string{target}
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", target}
	default:
		return fmt.Errorf("browser launch is unsupported on %s", runtime.GOOS)
	}
	return exec.CommandContext(context.Background(), name, args...).Start()
}
