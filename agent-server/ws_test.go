package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestWSConnRoundtrip(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		conn, _ := upgrader.Upgrade(w, r, nil)
		ws := NewWSConn(conn)
		defer ws.Close()

		msg, err := ws.ReadMessage()
		if err != nil {
			t.Errorf("read: %v", err)
			return
		}

		ws.WriteMessage(Message{Type: "echo", Text: msg.Text})
	}))
	defer srv.Close()

	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	send := Message{Type: "user_message", Text: "hello"}
	conn.WriteJSON(send)

	var recv Message
	conn.ReadJSON(&recv)

	if recv.Type != "echo" || recv.Text != "hello" {
		t.Errorf("expected echo/hello, got %s/%s", recv.Type, recv.Text)
	}
}
