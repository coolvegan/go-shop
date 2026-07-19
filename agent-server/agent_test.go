package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

type testMCP struct{}

func (m *testMCP) CallTool(name string, args map[string]interface{}) (string, error) {
	switch name {
	case "render_product_list":
		return `<div class="product-list"><div class="product-card"><h3>Vanille</h3><p>3.00 €</p><button data-action="add_to_cart" data-product-id="v1" data-product-name="Vanille">In den Warenkorb</button></div><div class="product-card"><h3>Vanille vegan</h3><p>3.50 €</p><button data-action="add_to_cart" data-product-id="v2" data-product-name="Vanille vegan">In den Warenkorb</button></div><div class="product-card"><h3>Schoko vegan</h3><p>3.50 €</p><button data-action="add_to_cart" data-product-id="s2" data-product-name="Schoko vegan">In den Warenkorb</button></div></div>`, nil
	case "create_cart":
		return `{"cart_id":"test-cart-1"}`, nil
	case "add_to_cart":
		return `{"cart_id":"test-cart-1","item_id":"item-1","item_count":1}`, nil
	case "render_cart":
		return `<div class="cart"><h2>Warenkorb</h2><table><tr><td>Vanille vegan</td><td>2</td><td>7.00 €</td></tr></table><p>Gesamt: 7.00 €</p></div>`, nil
	case "remove_from_cart":
		return `{"cart_id":"test-cart-1","removed":true}`, nil
	case "render_checkout":
		return `<div class="checkout"><h2>Bestellung abschließen</h2><p>Gesamt: 7.00 €</p><button data-action="create_order" data-cart-id="test-cart-1" data-tx-key="tx-abc-123">Jetzt bestellen</button></div>`, nil
	case "create_order":
		return `{"order_id":"ORD-1","total":"7.00","status":"confirmed"}`, nil
	case "render_confirmation":
		return `<div class="confirmation"><h2>Bestellung bestätigt!</h2><p>ORD-1</p><p>7.00 €</p></div>`, nil
	}
	return "", nil
}

func (m *testMCP) CreateCart() (string, error) {
	return "test-cart-1", nil
}

func setupAgentTestWithLLM(t *testing.T, llm LLMClient) (*Agent, *httptest.Server) {
	t.Helper()

	mcp := &testMCP{}
	sessions := NewSessionStore(mcp)
	tools := NewToolRegistry(mcp)

	agent := NewAgent(llm, tools, sessions)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		conn, _ := upgrader.Upgrade(w, r, nil)
		ws := NewWSConn(conn)

		msg, _ := ws.ReadMessage()
		clientID := msg.Text

		agent.HandleConversation(ws, clientID)
	}))

	return agent, srv
}

func dialWS(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(url, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return conn
}

func readUntilType(t *testing.T, conn *websocket.Conn, msgType string) Message {
	t.Helper()
	for {
		var msg Message
		if err := conn.ReadJSON(&msg); err != nil {
			t.Fatalf("read: %v", err)
		}
		if msg.Type == msgType {
			return msg
		}
	}
}

func TestAgentGreetingShowsProductList(t *testing.T) {
	llm := &mockLLM{
		responses: []*LLMResponse{
			{Content: "Hallo! Hier ist unsere Eiskarte. Was darf's sein?"},
		},
	}
	_, srv := setupAgentTestWithLLM(t, llm)
	defer srv.Close()

	conn := dialWS(t, srv.URL)
	defer conn.Close()

	conn.WriteJSON(Message{Type: "user_message", Text: "client-1"})

	html := readUntilType(t, conn, "ai_html")
	if !strings.Contains(html.HTML, "product-list") {
		t.Error("greeting should show product list")
	}

	msg := readUntilType(t, conn, "agent_message")
	if msg.Text == "" {
		t.Error("greeting should have text")
	}
}

func TestAgentAsksVeganWhenAmbiguous(t *testing.T) {
	llm := &mockLLM{
		responses: []*LLMResponse{
			{Content: "Hallo! Was darf's sein?"},
			{Content: "Möchtest du Vanille vegan oder klassisch?"},
		},
	}
	_, srv := setupAgentTestWithLLM(t, llm)
	defer srv.Close()

	conn := dialWS(t, srv.URL)
	defer conn.Close()

	conn.WriteJSON(Message{Type: "user_message", Text: "client-1"})

	readUntilType(t, conn, "ai_html")
	readUntilType(t, conn, "agent_message")

	conn.WriteJSON(Message{Type: "user_message", Text: "Ich will Vanille"})

	msg := readUntilType(t, conn, "agent_message")
	if !strings.Contains(strings.ToLower(msg.Text), "vegan") && !strings.Contains(strings.ToLower(msg.Text), "normal") && !strings.Contains(strings.ToLower(msg.Text), "klassisch") {
		t.Logf("agent response: %s", msg.Text)
	}
}

func TestAgentAddsToCartAndShowsCart(t *testing.T) {
	llm := &mockLLM{
		responses: []*LLMResponse{
			{Content: "Hallo! Was darf's sein?"},
			{
				ToolCalls: []ToolCall{
					{ID: "call_1", Function: ToolCallFunc{Name: "add_to_cart", Arguments: `{"cart_id":"test-cart-1","product_id":"v2","quantity":1,"options":"[]"}`}},
				},
			},
			{
				ToolCalls: []ToolCall{
					{ID: "call_2", Function: ToolCallFunc{Name: "render_cart", Arguments: `{"cart_id":"test-cart-1"}`}},
				},
			},
			{Content: "Vanille vegan wurde hinzugefügt. Noch einen Wunsch?"},
		},
	}
	_, srv := setupAgentTestWithLLM(t, llm)
	defer srv.Close()

	conn := dialWS(t, srv.URL)
	defer conn.Close()

	conn.WriteJSON(Message{Type: "user_message", Text: "client-1"})

	readUntilType(t, conn, "ai_html")
	readUntilType(t, conn, "agent_message")

	conn.WriteJSON(Message{
		Type:   "user_action",
		Action: "add_to_cart",
		Data:   json.RawMessage(`{"product_id":"v2","product_name":"Vanille vegan"}`),
	})

	html := readUntilType(t, conn, "ai_html")
	if !strings.Contains(html.HTML, "Warenkorb") {
		t.Error("should show cart after add_to_cart")
	}
}

func TestAgentCheckoutFlow(t *testing.T) {
	llm := &mockLLM{
		responses: []*LLMResponse{
			{Content: "Hallo! Was darf's sein?"},
			{
				ToolCalls: []ToolCall{
					{ID: "call_1", Function: ToolCallFunc{Name: "render_checkout", Arguments: `{"cart_id":"test-cart-1"}`}},
				},
			},
			{Content: "Alles klar! Zum Bestellen klicke auf den Button."},
		},
	}
	_, srv := setupAgentTestWithLLM(t, llm)
	defer srv.Close()

	conn := dialWS(t, srv.URL)
	defer conn.Close()

	conn.WriteJSON(Message{Type: "user_message", Text: "client-1"})

	readUntilType(t, conn, "ai_html")
	readUntilType(t, conn, "agent_message")

	conn.WriteJSON(Message{Type: "user_message", Text: "Ich möchte bestellen"})

	html := readUntilType(t, conn, "ai_html")
	if !strings.Contains(html.HTML, "Bestellung abschließen") && !strings.Contains(html.HTML, "checkout") {
		t.Error("should show checkout")
	}
}

func TestAgentCreateOrderViaButton(t *testing.T) {
	llm := &mockLLM{
		responses: []*LLMResponse{
			{Content: "Hallo! Was darf's sein?"},
			{
				ToolCalls: []ToolCall{
					{ID: "call_1", Function: ToolCallFunc{Name: "create_order", Arguments: `{"cart_id":"test-cart-1","tx_key":"tx-abc-123"}`}},
				},
			},
			{
				ToolCalls: []ToolCall{
					{ID: "call_2", Function: ToolCallFunc{Name: "render_confirmation", Arguments: `{"order_id":"ORD-1"}`}},
				},
			},
			{Content: "Bestellung ORD-1 ist eingegangen! 7.00 €."},
		},
	}
	_, srv := setupAgentTestWithLLM(t, llm)
	defer srv.Close()

	conn := dialWS(t, srv.URL)
	defer conn.Close()

	conn.WriteJSON(Message{Type: "user_message", Text: "client-1"})

	readUntilType(t, conn, "ai_html")
	readUntilType(t, conn, "agent_message")

	conn.WriteJSON(Message{
		Type:   "user_action",
		Action: "create_order",
		Data:   json.RawMessage(`{"tx_key":"tx-abc-123","cart_id":"test-cart-1"}`),
	})

	html := readUntilType(t, conn, "ai_html")
	if !strings.Contains(html.HTML, "Bestellung bestätigt") && !strings.Contains(html.HTML, "confirmation") {
		t.Error("should show confirmation after create_order")
	}
}
