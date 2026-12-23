package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestHub_StopEndsEverything(t *testing.T) {
	h := NewHub()
	c := &Client{hub: h, send: make(chan []byte, 1)}
	finished := make(chan struct{})
	go func() {
		h.Run()
		close(finished)
	}()
	h.register <- c
	h.Stop()
	h.Stop()
	<-finished
	h.Broadcast([]byte("nobody listens")) // must not block
	if _, open := <-c.send; open {
		t.Error("client was not disconnected")
	}
}

func TestWritePump_OneMessagePerFrame(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		c := &Client{conn: conn, send: make(chan []byte, 2)}
		c.send <- []byte(`{"a":1}`)
		c.send <- []byte(`{"b":2}`)
		close(c.send)
		c.writePump()
	}))
	defer srv.Close()

	conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	defer conn.Close()
	for _, want := range []string{`{"a":1}`, `{"b":2}`} {
		if _, got, err := conn.ReadMessage(); err != nil || string(got) != want {
			t.Fatalf("got %q (%v), want %q", got, err, want)
		}
	}
}
