//go:build !windows

package factory

import "voicego/pkg/api/sink"

func platformSink(name string) sink.Plugin { return nil }
func platformNames() []string              { return nil }
