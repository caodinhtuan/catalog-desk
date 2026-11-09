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
	mode := flag.String("mode", "bootstrap", "bootstrap a fresh production database, or explicitly select demo for local fixtures")
	reset := flag.Bool(
		"reset",
		false,
		"reset all application tables and recreate the full dataset in any environment (deletes existing application data; requires DEMO_PASSWORD)",
	)
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, *mode, *reset)
	stop()
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
