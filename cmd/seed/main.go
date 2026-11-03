package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	reset := flag.Bool(
		"reset",
		false,
		"reset all application tables, migrate and seed from scratch (deletes existing application data)",
	)
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, *reset)
	stop()
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
