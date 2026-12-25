//go:build windows

package factory

import (
	"voicego/pkg/api/sink"
	"voicego/plugins/output/waveout"
)

func platformSink(name string) sink.Plugin {
	if name == "waveout" {
		return waveout.New()
	}
	return nil
}
func platformNames() []string { return []string{"waveout"} }
