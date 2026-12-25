//go:build !windows

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func currentProcessIdentity() (exe string, ticks uint64, bootID string, uid int, err error) {
	exe, err = os.Readlink("/proc/self/exe")
	if err != nil {
		return "", 0, "", 0, fmt.Errorf("read /proc/self/exe: %w", err)
	}
	if exe == "" {
		return "", 0, "", 0, errors.New("empty /proc/self/exe")
	}
	statData, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return "", 0, "", 0, fmt.Errorf("read /proc/self/stat: %w", err)
	}
	ticks, err = parseProcStartTicks(statData)
	if err != nil {
		return "", 0, "", 0, err
	}
	bootRaw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", 0, "", 0, fmt.Errorf("read boot_id: %w", err)
	}
	bootID = strings.TrimSpace(string(bootRaw))
	if bootID == "" {
		return "", 0, "", 0, errors.New("empty boot_id")
	}
	uid = os.Geteuid()
	return exe, ticks, bootID, uid, nil
}

func parseProcStartTicks(data []byte) (uint64, error) {
	idx := bytes.LastIndexByte(data, ')')
	if idx < 0 || idx+1 >= len(data) {
		return 0, errors.New("malformed /proc/self/stat: missing comm terminator")
	}
	fields := strings.Fields(string(data[idx+1:]))
	const startTimeIndex = 22 - 3
	if len(fields) <= startTimeIndex {
		return 0, fmt.Errorf("malformed /proc/self/stat: %d fields after comm", len(fields))
	}
	v, err := strconv.ParseUint(fields[startTimeIndex], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("malformed /proc/self/stat starttime: %w", err)
	}
	return v, nil
}
