package local

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
)

// Log retention defaults. A supervised server can be chatty for weeks, and an
// append-only file grows without bound; a cap plus a couple of generations
// keeps enough history to diagnose a crash without ever surprising anyone with
// a multi-gigabyte file.
const (
	MaxLogBytes      = 16 << 20 // 16 MiB before a file is rolled
	LogGenerations   = 2        // stdout.1.log, stdout.2.log
	logFilePerm      = 0o600
	logDirectoryPerm = 0o700
)

// LogRoot is where supervised instances write their output.
//
// Deliberately not the cache directory. The XDG specification defines cache as
// data that may be deleted at any time, so a cache cleaner is entitled to
// discard logs — which is precisely the file you need after an unexplained
// exit. Each platform's conventional location is used instead, so logs land
// where an operator (and the platform's own log viewer) already looks:
//
//	darwin   ~/Library/Logs/snapi        visible in Console.app
//	linux    $XDG_STATE_HOME/snapi/logs  state, per the XDG spec
//	windows  %LOCALAPPDATA%\snapi\Logs
func LogRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Logs", "snapi"), nil
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "snapi", "Logs"), nil
		}
		return filepath.Join(home, "AppData", "Local", "snapi", "Logs"), nil
	default:
		state := os.Getenv("XDG_STATE_HOME")
		if state == "" {
			state = filepath.Join(home, ".local", "state")
		}
		return filepath.Join(state, "snapi", "logs"), nil
	}
}

// LogDirectory is where one instance writes, created if absent.
func LogDirectory(reference string) (string, error) {
	root, err := LogRoot()
	if err != nil {
		return "", err
	}
	directory := filepath.Join(root, reference)
	if err := os.MkdirAll(directory, logDirectoryPerm); err != nil {
		return "", err
	}
	return directory, nil
}

// RotateLogs rolls any oversized log in the instance's directory, keeping
// LogGenerations previous files and discarding the rest.
//
// Called immediately before an instance starts, which is the only moment the
// supervisor is guaranteed not to hold the file open. That matters most on
// Windows, where an open handle blocks a rename outright, but it also avoids
// racing a running writer on the other platforms. Rotating on every start also
// means each run begins at the top of a fresh file, so "what happened this
// time" does not have to be picked out of a month of history.
func RotateLogs(reference string) error {
	directory, err := LogDirectory(reference)
	if err != nil {
		return err
	}
	for _, name := range []string{"stdout", "stderr"} {
		if err := rotate(directory, name); err != nil {
			return err
		}
	}
	return nil
}

func rotate(directory, name string) error {
	current := filepath.Join(directory, name+".log")
	info, err := os.Stat(current)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Size() < MaxLogBytes {
		return nil
	}
	// Drop the oldest generation, then shift the rest down, so a rotation
	// never leaves two files claiming the same generation.
	oldest := filepath.Join(directory, fmt.Sprintf("%s.%d.log", name, LogGenerations))
	if err := os.Remove(oldest); err != nil && !os.IsNotExist(err) {
		return err
	}
	for generation := LogGenerations - 1; generation >= 1; generation-- {
		from := filepath.Join(directory, fmt.Sprintf("%s.%d.log", name, generation))
		to := filepath.Join(directory, fmt.Sprintf("%s.%d.log", name, generation+1))
		if err := os.Rename(from, to); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return os.Rename(current, filepath.Join(directory, name+".1.log"))
}

// LogFiles lists an instance's logs newest first, which is the order a reader
// wants them concatenated.
func LogFiles(reference string) ([]string, error) {
	directory, err := LogDirectory(reference)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".log" {
			files = append(files, filepath.Join(directory, entry.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}
