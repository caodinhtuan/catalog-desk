package server_test

import (
	"bytes"
	"errors"
	"net"
	"strings"
	"testing"

	"catalog-desk/internal/server"
)

func TestStartupPrintsBoundAddressAndUsableURLs(t *testing.T) {
	for _, tc := range []struct{ host, url string }{
		{"127.0.0.1", "http://127.0.0.1:45123"},
		{"::1", "http://[::1]:45123"},
		{"0.0.0.0", "http://localhost:45123"},
		{"::", "http://localhost:45123"},
	} {
		t.Run(tc.host, func(t *testing.T) {
			var output bytes.Buffer
			if err := server.PrintStartup(&output, &net.TCPAddr{IP: net.ParseIP(tc.host), Port: 45123}); err != nil {
				t.Fatal(err)
			}
			for _, value := range []string{
				"Catalog Desk is running",
				"Host:    " + tc.host,
				"Port: 45123",
				tc.url,
				tc.url + "/healthz",
				"Machine:",
				"PID "} {
				if !strings.Contains(output.String(), value) {
					t.Fatalf("startup missing %q: %s", value, output.String())
				}
			}
		})
	}
}

type brokenStartupOutput struct{ err error }

func (w brokenStartupOutput) Write([]byte) (int, error) { return 0, w.err }

func TestStartupOutputFailureIsReturned(t *testing.T) {
	expected := errors.New("output closed")
	err := server.PrintStartup(brokenStartupOutput{expected}, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 4040})
	if !errors.Is(err, expected) {
		t.Fatalf("lost output error: %v", err)
	}
}
