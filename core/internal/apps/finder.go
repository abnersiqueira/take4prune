package apps

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/take4/take4prune/internal/model"
	"github.com/take4/take4prune/internal/scanner"
)

// System is what Uninstall needs from macOS, so tests can replace it.
type System struct {
	// Trash moves path to the Trash. It returns "" without an error when Finder did not move it.
	Trash func(path string) (dest string, err error)
	// Running reports whether the user has something open from inside the app.
	Running func(appPath string) bool
	// Bootout stops a LaunchAgent.
	Bootout func(plist string) error
}

func MacSystem(cfg model.Settings) System {
	return System{
		Trash: func(path string) (string, error) {
			// The user may take a while to type the password.
			out, err := scanner.RunCommand(11*time.Minute, "", "/usr/bin/osascript", finderArgs(path)...)
			return finderResult(cfg, out, err)
		},
		Running: func(appPath string) bool {
			// Only the user's processes: a root service cannot be quit and does not stop the app from being moved.
			out, err := scanner.RunCommand(10*time.Second, "", "/bin/ps", "-xo", "comm=")
			if err != nil {
				return true
			}
			for line := range strings.Lines(out) {
				if strings.HasPrefix(line, appPath+"/") {
					return true
				}
			}
			return false
		},
		Bootout: func(plist string) error {
			_, err := scanner.RunCommand(20*time.Second, "", "/bin/launchctl", "bootout", "gui/"+strconv.Itoa(os.Getuid()), plist)
			return err
		},
	}
}

// Finder, unlike a plain move, asks for the password when needed and remembers where to put things back.
const trashScript = `on run argv
	with timeout of 600 seconds
		tell application "Finder" to set moved to delete ((POSIX file (item 1 of argv)) as alias)
		return POSIX path of (moved as alias)
	end timeout
end run`

func finderArgs(path string) []string {
	return []string{"-e", trashScript, path}
}

func finderResult(cfg model.Settings, out string, err error) (string, error) {
	if err == nil {
		return strings.TrimSuffix(strings.TrimSpace(out), "/"), nil
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "(-2753)"): // no answer from Finder: the password was cancelled
		return "", nil
	case strings.Contains(msg, "(-1743)"):
		return "", errors.New(cfg.Tr(
			"Libere o Take4Prune em Ajustes > Privacidade e Segurança > Automação > Finder.",
			"Allow Take4Prune in Settings > Privacy & Security > Automation > Finder."))
	}
	var lines []string
	for line := range strings.Lines(msg) {
		if !strings.Contains(line, "sandbox_extension_issue_file") { // harmless noise
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return "", errors.New(strings.Join(lines, " "))
}
