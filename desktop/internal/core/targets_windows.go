//go:build windows

package core

import (
	"context"
	"os"
	"os/exec"
	"time"

	"golang.org/x/sys/windows/registry"
)

// lxssKey holds a subkey per WSL distro of this user, with its name.
const lxssKey = `Software\Microsoft\Windows\CurrentVersion\Lxss`

// ListTargets is this computer's Termote, then one per WSL distro.
func ListTargets(bin string) []Target {
	out := []Target{NativeTarget(bin)}
	for _, d := range wslDistros() {
		out = append(out, WSLTarget(d))
	}
	return out
}

// wslDistros reads the distros from the registry, or from `wsl.exe -l -q`
// (WSL_UTF8=1 in the child only, so it answers in UTF-8) when that fails.
func wslDistros() []string {
	if names := registryDistros(); len(names) > 0 {
		return names
	}
	cmd := exec.Command("wsl.exe", "-l", "-q")
	hideWindow(cmd)
	cmd.Env = append(os.Environ(), "WSL_UTF8=1")
	done := make(chan []byte, 1)
	go func() {
		b, _ := cmd.Output()
		done <- b
	}()
	select {
	case b := <-done:
		return ParseWSLList(b)
	case <-time.After(10 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return nil
	}
}

func registryDistros() []string {
	k, err := registry.OpenKey(registry.CURRENT_USER, lxssKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	subs, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return nil
	}
	var text []byte
	for _, s := range subs {
		dk, err := registry.OpenKey(k, s, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, err := dk.GetStringValue("DistributionName")
		dk.Close()
		if err == nil {
			text = append(text, name+"\n"...)
		}
	}
	return ParseWSLList(text)
}

// ProbeWSL runs `true` in distro and reports whether it ran: once it has,
// the WSL VM is up, whatever the link still waits for. argv only, its
// console hidden as the link's.
func ProbeWSL(ctx context.Context, distro string) error {
	cmd := exec.CommandContext(ctx, "wsl.exe", "-d", distro, "-e", "true")
	hideWindow(cmd)
	return cmd.Run()
}
