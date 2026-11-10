package server

import (
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"runtime"
)

// PrintStartup prints a terminal banner for an already-bound listener address.
// Use the actual port, including dynamically allocated ports.
// This goes directly to the terminal; application/access logs keep their files.
func PrintStartup(output io.Writer, address net.Addr) error {
	host, port, err := net.SplitHostPort(address.String())
	if err != nil {
		return err
	}
	browserHost := host
	if host == "" || net.ParseIP(host).IsUnspecified() {
		browserHost = "localhost"
	}
	localURL := (&url.URL{Scheme: "http", Host: net.JoinHostPort(browserHost, port)}).String()
	machine, err := os.Hostname()
	if err != nil {
		machine = "unknown"
	}
	_, err = fmt.Fprintf(output,
		"\nCatalog Desk is running\n"+
			"  Host:    %s  Port: %s\n"+
			"  URL:     %s\n"+
			"  Health:  %s/healthz\n"+
			"  Machine: %s | %s/%s | %s | PID %d\n\n",
		host, port, localURL, localURL, machine, runtime.GOOS, runtime.GOARCH, runtime.Version(), os.Getpid())
	return err
}
