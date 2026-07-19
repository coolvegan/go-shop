package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func setupMCPServer(t *testing.T) *MCPServer {
	t.Helper()
	db := setupTestDB(t)
	return NewMCPServer(db)
}

func TestToolsList(t *testing.T) {
	srv := setupMCPServer(t)

	req := MCPRequest{JSONRPC: "2.0", ID: 1, Method: "tools/list"}
	body, _ := json.Marshal(req)

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/message", bytes.NewReader(body))
	srv.ServeHTTP(w, r)

	var resp MCPResponse
	json.NewDecoder(w.Body).Decode(&resp)

	result, ok := resp.Result.(map[string]interface{})
	if !ok {
		t.Fatal("result is not a map")
	}
	tools, ok := result["tools"].([]interface{})
	if !ok {
		t.Fatal("tools is not an array")
	}
	if len(tools) != 10 {
		t.Errorf("expected 10 tools, got %d", len(tools))
	}
}

func TestRenderProductListTool(t *testing.T) {
	srv := setupMCPServer(t)

	args, _ := json.Marshal(map[string]interface{}{})
	params, _ := json.Marshal(ToolCallParams{Name: "render_product_list", Arguments: args})

	req := MCPRequest{JSONRPC: "2.0", ID: 1, Method: "tools/call", Params: params}
	body, _ := json.Marshal(req)

	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/message", bytes.NewReader(body))
	srv.ServeHTTP(w, r)

	var resp MCPResponse
	json.NewDecoder(w.Body).Decode(&resp)

	result, ok := resp.Result.(map[string]interface{})
	if !ok {
		t.Fatal("result is not a map")
	}
	content, ok := result["content"].([]interface{})
	if !ok {
		t.Fatal("content is not an array")
	}
	text := content[0].(map[string]interface{})["text"].(string)

	if !strings.Contains(text, "product-list") {
		t.Error("render_product_list should return HTML with product-list")
	}
	if !strings.Contains(text, "data-action=\"add_to_cart\"") {
		t.Error("render_product_list should contain add_to_cart buttons")
	}
}

func TestEndToEndFlow(t *testing.T) {
	srv := setupMCPServer(t)

	call := func(name string, args map[string]interface{}) string {
		argsJSON, _ := json.Marshal(args)
		params, _ := json.Marshal(ToolCallParams{Name: name, Arguments: argsJSON})
		req := MCPRequest{JSONRPC: "2.0", ID: 1, Method: "tools/call", Params: params}
		body, _ := json.Marshal(req)

		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/message", bytes.NewReader(body))
		srv.ServeHTTP(w, r)

		var resp MCPResponse
		json.NewDecoder(w.Body).Decode(&resp)
		if resp.Error != nil {
			t.Fatalf("tool %s error: %s", name, resp.Error.Message)
		}
		result := resp.Result.(map[string]interface{})
		content := result["content"].([]interface{})
		return content[0].(map[string]interface{})["text"].(string)
	}

	products, _ := GetAllProducts(srv.db)
	vanilleID := products[0].ID

	cartID, _ := CreateCart(srv.db)

	addResult := call("add_to_cart", map[string]interface{}{
		"cart_id":    cartID,
		"product_id": vanilleID,
		"quantity":   2,
		"options":    `["vegan","becher"]`,
	})
	if !strings.Contains(addResult, cartID) {
		t.Error("add_to_cart should return cart_id")
	}

	cartHTML := call("render_cart", map[string]interface{}{"cart_id": cartID})
	if !strings.Contains(cartHTML, "Warenkorb") {
		t.Error("render_cart should show cart")
	}

	checkoutHTML := call("render_checkout", map[string]interface{}{"cart_id": cartID})
	if !strings.Contains(checkoutHTML, "data-tx-key") {
		t.Error("render_checkout should contain tx_key")
	}

	txKey := extractTxKey(checkoutHTML)

	orderResult := call("create_order", map[string]interface{}{
		"cart_id": cartID,
		"tx_key":  txKey,
	})
	if !strings.Contains(orderResult, "order_id") {
		t.Error("create_order should return order_id")
	}

	var orderResp struct {
		OrderID string `json:"order_id"`
		Total   string `json:"total"`
		Status  string `json:"status"`
	}
	json.Unmarshal([]byte(orderResult), &orderResp)

	confirmHTML := call("render_confirmation", map[string]interface{}{"order_id": orderResp.OrderID})
	if !strings.Contains(confirmHTML, orderResp.OrderID) {
		t.Error("render_confirmation should show order ID")
	}
}

func extractTxKey(html string) string {
	start := strings.Index(html, `data-tx-key="`)
	if start == -1 {
		return ""
	}
	start += len(`data-tx-key="`)
	end := strings.Index(html[start:], `"`)
	if end == -1 {
		return ""
	}
	return html[start : start+end]
}
