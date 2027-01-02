package fakeapps

import (
	"net"
	"net/http"
	"testing"
)

// After stop, the port is free at once: kingo-pod looks at it when the app
// starts again right away.
func TestServeStops(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	at, port := ln.Addr().String(), ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	for i := range 300 {
		Serve(t, port, http.NotFoundHandler())()
		ln, err := net.Listen("tcp", at)
		if err != nil {
			t.Fatalf("round %d: %v", i, err)
		}
		ln.Close()
	}
}
