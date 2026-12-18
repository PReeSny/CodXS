package appserver

import (
	"fmt"
	"os"
	"strings"
)

// Linux field 22 is a monotonic tick count. Unlike a wall-clock timestamp
// reconstructed from boot time it remains stable across WSL clock corrections.
func birthID(pid int) (string, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", err
	}
	pos := strings.LastIndexByte(string(b), ')')
	if pos < 0 {
		return "", fmt.Errorf("missing process name")
	}
	fields := strings.Fields(string(b[pos+1:]))
	if len(fields) < 20 {
		return "", fmt.Errorf("missing start time")
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(boot)) + ":" + fields[19], nil
}
