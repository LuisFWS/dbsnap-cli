package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/sshtunnel"
)

func (runtime *Runtime) openTunnel(ctx context.Context, value connection.Connection) (context.Context, connection.Connection, func(), error) {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	// Respect nohup: watching an ignored SIGHUP would enable it again.
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}
	// Direct connections need this too: an interrupted local restore must be recovered.
	ctx, stop := signal.NotifyContext(ctx, signals...)
	if value.SSH == nil {
		return ctx, value, stop, nil
	}
	fmt.Fprintln(runtime.Out, "Opening SSH tunnel using the configured key/agent")
	open := runtime.OpenTunnel
	if open == nil {
		open = sshtunnel.Open
	}
	forwarded, closeTunnel, err := open(ctx, value)
	if err != nil {
		stop()
		return ctx, connection.Connection{}, nil, err
	}
	return ctx, forwarded, func() { closeTunnel(); stop() }, nil
}
