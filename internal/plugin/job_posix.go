//go:build !windows

package enginehost

type processJob struct{}

func attachProcessJob(pid int) (processJob, error) { return processJob{}, nil }
func (j *processJob) close()                       {}
