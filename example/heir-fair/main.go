package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/authenticity-labs/snapi"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	server := snapi.NewServer(
		snapi.ServerName("heir-fair"),
		snapi.ServerType("app"),
	)
	// Identity errors are fatal. The library performs no registration, so
	// there is no partial-success case to distinguish.
	if err := server.Initialize(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "snapi:", err)
		os.Exit(1)
	}
	defer server.Close()

	fmt.Println(server.Identity().Reference())
	<-ctx.Done()
}
