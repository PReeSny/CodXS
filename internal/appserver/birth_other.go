//go:build !linux

package appserver

import (
	"strconv"

	gprocess "github.com/shirou/gopsutil/v4/process"
)

func birthID(pid int) (string, error) {
	p, err := gprocess.NewProcess(int32(pid))
	if err != nil {
		return "", err
	}
	stamp, err := p.CreateTime()
	return strconv.FormatInt(stamp, 10), err
}
