package fakeapps

import (
	"net"
	"net/http"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
)

// After stop, the port is free at once: kingo-pod looks at it when the app
// starts again right away.
func TestServeStops(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	for i := range 300 {
		if Serve(t, port, http.NotFoundHandler())(); !apps.PortFree(port) {
			t.Fatalf("round %d: the port is taken", i)
		}
	}
}
