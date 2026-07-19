package main

import (
	"log"
	"net/http"
	"os"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func main() {
	mcpURL := os.Getenv("MCP_SERVER_URL")
	if mcpURL == "" {
		mcpURL = "http://localhost:3335"
	}

	mcp := NewMCPClient(mcpURL)
	sessions := NewSessionStore(mcp)
	tools := NewToolRegistry(mcp)
	RegisterAllTools(tools)
	llm := NewOpenAILLM()
	agent := NewAgent(llm, tools, sessions)

	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("upgrade: %v", err)
			return
		}

		ws := NewWSConn(conn)
		msg, err := ws.ReadMessage()
		if err != nil {
			log.Printf("read client_id: %v", err)
			conn.Close()
			return
		}

		clientID := msg.Text
		if clientID == "" {
			clientID = "anon"
		}

		go agent.HandleConversation(ws, clientID)
	})

	log.Println("Agent-Server listening on :3334")
	log.Fatal(http.ListenAndServe(":3334", nil))
}
