package app

import (
	"github.com/authenticity-labs/snapi/internal/local"
	"github.com/authenticity-labs/snapi/internal/local/launchd"
	"github.com/authenticity-labs/snapi/internal/local/schtasks"
	"github.com/authenticity-labs/snapi/internal/local/systemd"
)

// localProvider resolves the supervisor for this platform. The constructors are
// injected so internal/local does not import every platform package.
func localProvider(cacheRoot string) (local.Provider, string, error) {
	return local.For(cacheRoot,
		func(root string) local.Provider { return launchd.New(root) },
		func(root string) local.Provider { return systemd.New(root) },
		func(root string) local.Provider { return schtasks.New(root) },
	)
}
