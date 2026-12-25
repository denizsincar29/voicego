//go:build windows

package transport

import (
	"context"
	"fmt"
	"net"
)

// Explicitly unsupported in the first Windows port. Do not silently use a
// socket without the ownership/locking guarantees of the Unix transport.
type UnixTransport struct{ path string }

func NewUnix(path string) *UnixTransport                                   { return &UnixTransport{path: path} }
func NewUnixFromListener(path string, ln *net.UnixListener) *UnixTransport { return NewUnix(path) }
func (t *UnixTransport) Listen(context.Context) error {
	return fmt.Errorf("Windows preview: UNIX transport unavailable; use local TCP")
}
func (t *UnixTransport) Accept() (net.Conn, error) { return nil, net.ErrClosed }
func (t *UnixTransport) Close() error              { return nil }
func (t *UnixTransport) Name() string              { return "unix" }
func (t *UnixTransport) Addr() string              { return t.path }
