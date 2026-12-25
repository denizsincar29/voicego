// Command voicego-say is a small TCP SSIP client for the Windows preview.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"voicego/internal/ssipclient"
)

func main() {
	addr := flag.String("address", "127.0.0.1:6560", "loopback TCP SSIP server")
	engine := flag.String("engine", "", "engine name (optional)")
	voice := flag.String("voice", "", "voice identifier (optional)")
	timeout := flag.Duration("timeout", 30*time.Second, "maximum utterance duration")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: voicego-say [flags] text")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	result, err := ssipclient.NewTCPSpeaker(*addr).Speak(ctx, ssipclient.Request{Text: strings.Join(flag.Args(), " "), Engine: *engine, Voice: *voice})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("SSIP message %d completed (END)\n", result.MessageID)
}
