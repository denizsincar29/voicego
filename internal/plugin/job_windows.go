//go:build windows

package enginehost

import (
	"fmt"
	"golang.org/x/sys/windows"
	"unsafe"
)

type processJob struct{ handle windows.Handle }

// Attach immediately after exec.Cmd.Start. KILL_ON_JOB_CLOSE provides crash
// cleanup as well as graceful cleanup of descendants when the runner exits.
func attachProcessJob(pid int) (processJob, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return processJob{}, err
	}
	fail := func(err error) (processJob, error) {
		windows.CloseHandle(h)
		return processJob{}, fmt.Errorf("engine job: %w", err)
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return fail(err)
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return fail(err)
	}
	defer windows.CloseHandle(proc)
	if err := windows.AssignProcessToJobObject(h, proc); err != nil {
		return fail(err)
	}
	return processJob{h}, nil
}
func (j *processJob) close() {
	if j.handle != 0 {
		_ = windows.CloseHandle(j.handle)
		j.handle = 0
	}
}
