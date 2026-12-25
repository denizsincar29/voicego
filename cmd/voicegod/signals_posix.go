//go:build !windows

package main

import (
	"os"
	"os/signal"
	"syscall"
)

func notifyReloadSignal(ch chan<- os.Signal)  { signal.Notify(ch, syscall.SIGHUP) }
func notifyProfileSignal(ch chan<- os.Signal) { signal.Notify(ch, syscall.SIGUSR2) }
