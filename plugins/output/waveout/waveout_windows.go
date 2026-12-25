//go:build windows

// Package waveout implements a conservative native Windows playback backend.
// It uses the default WinMM waveOut device and one synchronous buffer at a time.
// A future WASAPI backend may improve latency; this preview prioritizes correct
// cancellation, memory ownership and a CGO-free build.
package waveout

import (
	"context"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	apisink "voicego/pkg/api/sink"
	"voicego/pkg/api/types"
)

var (
	dll         = windows.NewLazySystemDLL("winmm.dll")
	open        = dll.NewProc("waveOutOpen")
	prepare     = dll.NewProc("waveOutPrepareHeader")
	write       = dll.NewProc("waveOutWrite")
	unprepare   = dll.NewProc("waveOutUnprepareHeader")
	reset       = dll.NewProc("waveOutReset")
	closeDevice = dll.NewProc("waveOutClose")
)

const (
	waveMapper    = 0xffffffff
	callbackEvent = 0x50000
	stillPlaying  = 33
)

type waveFormat struct {
	Tag, Channels           uint16
	Rate, BytesPerSecond    uint32
	BlockAlign, Bits, Extra uint16
}
type waveHeader struct {
	Data             uintptr
	Length, Recorded uint32
	User             uintptr
	Flags, Loops     uint32
	Next, Reserved   uintptr
}
type Plugin struct {
	handle  uintptr
	event   windows.Handle
	format  types.PCMFormat
	pending uintptr // unmanaged memory: WAVEHDR followed by PCM
}

func New() *Plugin { return &Plugin{} }
func (p *Plugin) Info() apisink.Info {
	return apisink.Info{Name: "waveout", Achieved: apisink.AchievedParams{SampleRate: p.format.SampleRate, Channels: p.format.Channels}}
}
func (p *Plugin) SupportsStreamConfigurable() bool { return false }
func mmError(op string, code uintptr) error {
	return fmt.Errorf("waveout: %s failed (MMRESULT %d)", op, code)
}
func (p *Plugin) Open(ctx context.Context, cfg apisink.Config) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.handle != 0 {
		return fmt.Errorf("waveout: already open")
	}
	f := cfg.Format
	if !f.Valid() || f.Channels > 2 || f.SampleRate > 192000 {
		return fmt.Errorf("waveout: unsupported format %s", f)
	}
	if cfg.Device != "" && cfg.Device != "default" {
		return fmt.Errorf("waveout preview supports the default device only")
	}
	frameSize := f.Channels * f.SampleFormat.BytesPerSample()
	wf := waveFormat{Tag: 1, Channels: uint16(f.Channels), Rate: uint32(f.SampleRate), BytesPerSecond: uint32(f.SampleRate * frameSize), BlockAlign: uint16(frameSize), Bits: uint16(8 * f.SampleFormat.BytesPerSample())}
	if f.SampleFormat == types.FormatF32LE {
		wf.Tag = 3
	}
	event, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return err
	}
	var h uintptr
	code, _, _ := open.Call(uintptr(unsafe.Pointer(&h)), waveMapper, uintptr(unsafe.Pointer(&wf)), uintptr(event), 0, callbackEvent)
	if code != 0 {
		windows.CloseHandle(event)
		return mmError("open", code)
	}
	p.handle, p.event, p.format = h, event, f
	if err := ctx.Err(); err != nil {
		_ = p.Close()
		return err
	}
	return nil
}
func (p *Plugin) Write(ctx context.Context, chunk apisink.AudioChunk) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.handle == 0 {
		return fmt.Errorf("waveout: not open")
	}
	if chunk.Format != p.format {
		return fmt.Errorf("waveout: changing stream format is not supported")
	}
	if len(chunk.PCM) == 0 {
		return nil
	}
	if p.pending != 0 {
		return fmt.Errorf("waveout: previous buffer not released")
	}
	frame := p.format.Channels * p.format.SampleFormat.BytesPerSample()
	if len(chunk.PCM)%frame != 0 || len(chunk.PCM) > 16<<20 {
		return fmt.Errorf("waveout: invalid PCM buffer length")
	}
	size := unsafe.Sizeof(waveHeader{})
	mem, err := windows.LocalAlloc(windows.LPTR, uint32(size)+uint32(len(chunk.PCM)))
	if err != nil {
		return err
	}
	hdr := (*waveHeader)(unsafe.Pointer(mem))
	hdr.Data = mem + size
	hdr.Length = uint32(len(chunk.PCM))
	copy(unsafe.Slice((*byte)(unsafe.Pointer(hdr.Data)), len(chunk.PCM)), chunk.PCM)
	code, _, _ := prepare.Call(p.handle, mem, size)
	if code != 0 {
		windows.LocalFree(windows.Handle(mem))
		return mmError("prepare", code)
	}
	p.pending = mem
	_ = windows.ResetEvent(p.event)
	code, _, _ = write.Call(p.handle, mem, size)
	if code != 0 {
		_ = p.releaseBuffer()
		return mmError("write", code)
	}
	for {
		// Unprepare returns STILLPLAYING until the device has consumed this
		// buffer. Only free on success; never release memory used by WinMM.
		err := p.releaseBuffer()
		if err == nil {
			return nil
		}
		if err != errPlaying {
			return err
		}
		if err := ctx.Err(); err != nil {
			_ = p.Cancel(context.Background())
			return err
		}
		if _, err := windows.WaitForSingleObject(p.event, 10); err != nil {
			_ = p.Cancel(context.Background())
			return err
		}
	}
}

var errPlaying = fmt.Errorf("waveout: buffer still playing")

func (p *Plugin) releaseBuffer() error {
	if p.pending == 0 {
		return nil
	}
	code, _, _ := unprepare.Call(p.handle, p.pending, unsafe.Sizeof(waveHeader{}))
	if code == stillPlaying {
		return errPlaying
	}
	if code != 0 {
		return mmError("unprepare", code)
	}
	_, err := windows.LocalFree(windows.Handle(p.pending))
	p.pending = 0
	return err
}

// Write returns only after playback, so there is no queued PCM to drain.
func (p *Plugin) Drain(ctx context.Context) error { return ctx.Err() }
func (p *Plugin) Cancel(ctx context.Context) error {
	if p.handle == 0 {
		return nil
	}
	code, _, _ := reset.Call(p.handle)
	if code != 0 {
		return mmError("reset", code)
	}
	return p.releaseBuffer()
}
func (p *Plugin) Close() error {
	if p.handle == 0 {
		return nil
	}
	if err := p.Cancel(context.Background()); err != nil {
		return err
	}
	code, _, _ := closeDevice.Call(p.handle)
	if code != 0 {
		return mmError("close", code)
	}
	err := windows.CloseHandle(p.event)
	p.handle, p.event = 0, 0
	return err
}

var _ apisink.Plugin = (*Plugin)(nil)
