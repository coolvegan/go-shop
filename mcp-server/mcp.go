package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"

	"github.com/google/uuid"
)

type MCPRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type MCPResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      int         `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *MCPError   `json:"error,omitempty"`
}

type MCPError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type ToolDef struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	InputSchema InputSchema `json:"inputSchema"`
}

type InputSchema struct {
	Type       string              `json:"type"`
	Properties map[string]Property `json:"properties"`
	Required   []string            `json:"required,omitempty"`
}

type Property struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

type ToolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type MCPServer struct {
	db    *sql.DB
	mu    sync.Mutex
	sseCh map[string]chan string
}

func NewMCPServer(db *sql.DB) *MCPServer {
	return &MCPServer{
		db:    db,
		sseCh: make(map[string]chan string),
	}
}

func (s *MCPServer) tools() []ToolDef {
	return []ToolDef{
		{
			Name:        "render_product_list",
			Description: "Zeigt die Produktliste als HTML an. Keine Parameter nötig.",
			InputSchema: InputSchema{
				Type:       "object",
				Properties: map[string]Property{},
			},
		},
		{
			Name:        "get_products",
			Description: "Gibt alle Produkte als JSON-Liste mit id, name, price, vegan zurück. Nutze dies um Produkt-IDs zu finden.",
			InputSchema: InputSchema{
				Type:       "object",
				Properties: map[string]Property{},
			},
		},
		{
			Name:        "create_cart",
			Description: "Erstellt einen neuen leeren Warenkorb und gibt die cart_id zurück.",
			InputSchema: InputSchema{
				Type:       "object",
				Properties: map[string]Property{},
			},
		},
		{
			Name:        "add_to_cart",
			Description: "Fügt ein Produkt zum Warenkorb hinzu. options ist ein JSON-Array mit Strings wie [\"vegan\",\"becher\"].",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id":    {Type: "string", Description: "Die Warenkorb-ID"},
					"product_id": {Type: "string", Description: "Die Produkt-ID"},
					"quantity":   {Type: "integer", Description: "Anzahl"},
					"options":    {Type: "string", Description: "JSON-Array mit Optionen, z.B. [\"vegan\",\"becher\"]"},
				},
				Required: []string{"cart_id", "product_id", "quantity", "options"},
			},
		},
		{
			Name:        "render_cart",
			Description: "Zeigt den Warenkorb als HTML an.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id": {Type: "string", Description: "Die Warenkorb-ID"},
				},
				Required: []string{"cart_id"},
			},
		},
		{
			Name:        "remove_from_cart",
			Description: "Entfernt ein Produkt aus dem Warenkorb.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id": {Type: "string", Description: "Die Warenkorb-ID"},
					"item_id": {Type: "string", Description: "Die Cart-Item-ID"},
				},
				Required: []string{"cart_id", "item_id"},
			},
		},
		{
			Name:        "render_checkout",
			Description: "Zeigt die Bestellübersicht mit einem Bestellen-Button an. Generiert einen tx_key für Idempotenz.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id": {Type: "string", Description: "Die Warenkorb-ID"},
				},
				Required: []string{"cart_id"},
			},
		},
		{
			Name:        "clear_cart",
			Description: "Leert den gesamten Warenkorb. Entfernt alle Items.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id": {Type: "string", Description: "Die Warenkorb-ID"},
				},
				Required: []string{"cart_id"},
			},
		},
		{
			Name:        "create_order",
			Description: "Erstellt eine Bestellung. Darf NUR nach explizitem User-Klick auf 'Bestellen' aufgerufen werden.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id": {Type: "string", Description: "Die Warenkorb-ID"},
					"tx_key":  {Type: "string", Description: "Der Transaktions-Key aus dem Checkout"},
				},
				Required: []string{"cart_id", "tx_key"},
			},
		},
		{
			Name:        "render_confirmation",
			Description: "Zeigt die Bestellbestätigung als HTML an.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"order_id": {Type: "string", Description: "Die Bestell-ID"},
				},
				Required: []string{"order_id"},
			},
		},
	}
}

func (s *MCPServer) callTool(name string, args map[string]interface{}) (string, error) {
	switch name {
	case "render_product_list":
		products, err := GetAllProducts(s.db)
		if err != nil {
			return "", err
		}
		return RenderProductList(products), nil

	case "get_products":
		products, err := GetAllProducts(s.db)
		if err != nil {
			return "", err
		}
		data, err := json.Marshal(products)
		if err != nil {
			return "", err
		}
		return string(data), nil

	case "create_cart":
		cartID, err := CreateCart(s.db)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`{"cart_id":"%s"}`, cartID), nil

	case "add_to_cart":
		cartID := getStringArg(args, "cart_id")
		productID := getStringArg(args, "product_id")
		quantity := getIntArg(args, "quantity")
		options := getStringArg(args, "options")
		itemID, err := AddCartItem(s.db, cartID, productID, quantity, options)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`{"cart_id":"%s","item_id":"%s","item_count":%d}`, cartID, itemID, quantity), nil

	case "render_cart":
		cartID := getStringArg(args, "cart_id")
		items, err := GetCartItems(s.db, cartID)
		if err != nil {
			return "", err
		}
		return RenderCart(cartID, items), nil

	case "remove_from_cart":
		cartID := getStringArg(args, "cart_id")
		itemID := getStringArg(args, "item_id")
		if err := RemoveCartItem(s.db, cartID, itemID); err != nil {
			return "", err
		}
		return fmt.Sprintf(`{"cart_id":"%s","item_id":"%s","removed":true}`, cartID, itemID), nil

	case "clear_cart":
		cartID := getStringArg(args, "cart_id")
		if err := ClearCart(s.db, cartID); err != nil {
			return "", err
		}
		return fmt.Sprintf(`{"cart_id":"%s","cleared":true}`, cartID), nil

	case "render_checkout":
		cartID := getStringArg(args, "cart_id")
		items, err := GetCartItems(s.db, cartID)
		if err != nil {
			return "", err
		}
		txKey := uuid.New().String()
		return RenderCheckout(cartID, items, txKey), nil

	case "create_order":
		cartID := getStringArg(args, "cart_id")
		txKey := getStringArg(args, "tx_key")
		orderID, total, err := CreateOrder(s.db, cartID, txKey)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`{"order_id":"%s","total":"%s","status":"confirmed"}`, orderID, total), nil

	case "render_confirmation":
		orderID := getStringArg(args, "order_id")
		order, err := GetOrder(s.db, orderID)
		if err != nil {
			return "", err
		}
		return RenderConfirmation(order), nil

	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

func getStringArg(args map[string]interface{}, key string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func getIntArg(args map[string]interface{}, key string) int {
	if v, ok := args[key]; ok {
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		}
	}
	return 1
}

func (s *MCPServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.URL.Path == "/sse" {
		s.handleSSE(w, r)
		return
	}
	if r.Method == "POST" && r.URL.Path == "/message" {
		s.handleMessage(w, r)
		return
	}
	if r.URL.Path == "/health" {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
		return
	}
	http.NotFound(w, r)
}

func (s *MCPServer) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	sessionID := uuid.New().String()
	ch := make(chan string, 10)
	s.mu.Lock()
	s.sseCh[sessionID] = ch
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.sseCh, sessionID)
		s.mu.Unlock()
	}()

	fmt.Fprintf(w, "data: {\"session_id\":\"%s\"}\n\n", sessionID)
	flusher.Flush()

	ctx := r.Context()
	for {
		select {
		case msg := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		case <-ctx.Done():
			return
		}
	}
}

func (s *MCPServer) handleMessage(w http.ResponseWriter, r *http.Request) {
	var req MCPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, req.ID, -32700, "Parse error")
		return
	}

	switch req.Method {
	case "tools/list":
		s.handleToolsList(w, req.ID)
	case "tools/call":
		s.handleToolsCall(w, req.ID, req.Params)
	default:
		writeError(w, req.ID, -32601, "Method not found")
	}
}

func (s *MCPServer) handleToolsList(w http.ResponseWriter, id int) {
	writeResult(w, id, map[string]interface{}{
		"tools": s.tools(),
	})
}

func (s *MCPServer) handleToolsCall(w http.ResponseWriter, id int, paramsRaw json.RawMessage) {
	var params ToolCallParams
	if err := json.Unmarshal(paramsRaw, &params); err != nil {
		writeError(w, id, -32602, "Invalid params")
		return
	}

	var args map[string]interface{}
	if err := json.Unmarshal(params.Arguments, &args); err != nil {
		args = make(map[string]interface{})
	}

	result, err := s.callTool(params.Name, args)
	if err != nil {
		writeResult(w, id, map[string]interface{}{
			"content": []map[string]interface{}{
				{"type": "text", "text": fmt.Sprintf("Error: %v", err)},
			},
			"isError": true,
		})
		return
	}

	writeResult(w, id, map[string]interface{}{
		"content": []map[string]interface{}{
			{"type": "text", "text": result},
		},
	})
}

func writeResult(w http.ResponseWriter, id int, result interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(MCPResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	})
}

func writeError(w http.ResponseWriter, id int, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(MCPResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &MCPError{Code: code, Message: message},
	})
}

func StartMCPServer(db *sql.DB, addr string) error {
	srv := NewMCPServer(db)
	log.Printf("MCP-Server-Shop listening on %s", addr)
	return http.ListenAndServe(addr, srv)
}
