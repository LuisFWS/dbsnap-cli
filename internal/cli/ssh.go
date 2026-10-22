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
	if value.SSH == nil {
		return ctx, value, func() {}, nil
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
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
