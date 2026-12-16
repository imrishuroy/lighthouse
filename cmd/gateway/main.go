// Command gateway is Lighthouse's only public door: it speaks REST to the world,
// and ConnectRPC to the services behind it.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/imrishuroy/lighthouse/gen/lighthouse/identity/v1/identityv1connect"
	"github.com/imrishuroy/lighthouse/internal/gateway"
	"github.com/imrishuroy/lighthouse/internal/platform/config"
	"github.com/imrishuroy/lighthouse/internal/platform/logs"
	"github.com/imrishuroy/lighthouse/internal/platform/rpc"
	"github.com/imrishuroy/lighthouse/internal/platform/server"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gateway:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load("gateway", ":8080", os.Getenv, config.Identity)
	if err != nil {
		return err
	}
	log := logs.New(os.Stdout, cfg.Service, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	orgs := rpc.NewClient(identityv1connect.NewOrganizationServiceClient, cfg.IdentityURL, log)
	members := rpc.NewClient(identityv1connect.NewMemberServiceClient, cfg.IdentityURL, log)

	srv := server.New(log)
	srv.Handle("/v1/", gateway.New(log, orgs, members).Handler())
	return srv.Run(ctx, cfg.HTTPAddr, cfg.ShutdownTimeout)
}
