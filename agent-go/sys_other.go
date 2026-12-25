//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
)

// Non-Windows stubs: the agent is a Windows program. These exist so the
// module still builds/tests off Windows; they fail closed, never fake success.

func SystemNics() []NicInfo { return stdlibNics() }

func SystemDefaultGateway() *string { return nil }

func PickSystemLan() *NicInfo { return PickLanInterface(SystemNics(), nil) }

func restrictToCurrentUser(file string) {
	_ = os.Chmod(file, 0o600)
}

func IsInstallerFolder(dir string) bool {
	// No installer-owned ProgramData tree off Windows.
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 && os.Getenv("WAKE_AGENT_TRUST_SIGNIN_DIR") == "1"
}

func RegistryKeyExists(path string) bool { return false }

var errUnavailable = fmt.Errorf("unavailable on this platform")

var _ = exec.Command
