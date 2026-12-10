package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

// Ein Client, der einen Stream nicht weiterliest (pausierter Player), darf das
// Beenden nicht bis zum Timeout aufhalten und keinen Fehler erzeugen.
func TestStopServerDoesNotWaitForStalledStreams(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := &http.Server{
		BaseContext: func(net.Listener) context.Context { return ctx },
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/wait" { // wie eine HLS-Segmentanfrage, die auf ffmpeg wartet
				<-r.Context().Done()
				return
			}
			buf := make([]byte, 64<<10) // wie ein Dateistream, der im Schreiben blockiert
			for {
				if _, err := w.Write(buf); err != nil {
					return
				}
			}
		}),
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)

	for _, path := range []string{"/stream", "/wait"} {
		conn, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		io.WriteString(conn, "GET "+path+" HTTP/1.1\r\nHost: x\r\n\r\n") // Antwort wird nie gelesen
	}
	time.Sleep(200 * time.Millisecond)

	start := time.Now()
	err = stopServer(srv, cancel, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("stopServer: %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("Beenden dauerte %v", d)
	}
}
