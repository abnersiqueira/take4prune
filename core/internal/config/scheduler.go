package config

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const launchAgentLabel = "com.take4.prune.autoclean"

// LaunchAgentPath returns the macOS user LaunchAgent plist path.
func LaunchAgentPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentLabel+".plist")
}

// SyncAutoCleanSchedule enables or disables the OS-native daily safe-clean background job.
func SyncAutoCleanSchedule(enabled bool, binaryPath string) error {
	if runtime.GOOS != "darwin" {
		// On Linux/Windows settings flag is persisted; native scheduler integration can be added via systemd/schtasks.
		return nil
	}

	plistPath := LaunchAgentPath()
	if !enabled {
		_ = exec.Command("launchctl", "unload", plistPath).Run()
		if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	if binaryPath == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		binaryPath = exe
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return err
	}
	logDir := ConfigDir()
	_ = os.MkdirAll(logDir, 0o755)

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>%s</string>
    <key>ProgramArguments</key>
    <array>
        <string>%s</string>
        <string>clean</string>
        <string>--safe</string>
        <string>--fresh</string>
    </array>
    <key>StartInterval</key>
    <integer>86400</integer>
    <key>RunAtLoad</key>
    <false/>
    <key>StandardOutPath</key>
    <string>%s</string>
    <key>StandardErrorPath</key>
    <string>%s</string>
</dict>
</plist>
`, launchAgentLabel, binaryPath, filepath.Join(logDir, "autoclean.log"), filepath.Join(logDir, "autoclean.err.log"))

	if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
		return err
	}
	_ = exec.Command("launchctl", "unload", plistPath).Run()
	_ = exec.Command("launchctl", "load", plistPath).Run()
	return nil
}
