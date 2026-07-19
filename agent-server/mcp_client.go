package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type MCPClient struct {
	baseURL string
}

type Tool struct {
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

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type toolCallResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError,omitempty"`
}

func NewMCPClient(baseURL string) *MCPClient {
	return &MCPClient{baseURL: strings.TrimRight(baseURL, "/")}
}

func (c *MCPClient) call(method string, params interface{}) (json.RawMessage, error) {
	var paramsRaw json.RawMessage
	if params != nil {
		var err error
		paramsRaw, err = json.Marshal(params)
		if err != nil {
			return nil, fmt.Errorf("marshal params: %w", err)
		}
	}

	req := mcpRequest{JSONRPC: "2.0", ID: 1, Method: method, Params: paramsRaw}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	resp, err := http.Post(c.baseURL+"/message", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("post: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}

	var mcpResp mcpResponse
	if err := json.Unmarshal(respBody, &mcpResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	if mcpResp.Error != nil {
		return nil, fmt.Errorf("mcp error: %s", mcpResp.Error.Message)
	}

	return mcpResp.Result, nil
}

func (c *MCPClient) ListTools() ([]Tool, error) {
	result, err := c.call("tools/list", nil)
	if err != nil {
		return nil, err
	}

	var wrapper struct {
		Tools []Tool `json:"tools"`
	}
	if err := json.Unmarshal(result, &wrapper); err != nil {
		return nil, fmt.Errorf("unmarshal tools: %w", err)
	}
	return wrapper.Tools, nil
}

func (c *MCPClient) CallTool(name string, args map[string]interface{}) (string, error) {
	argsJSON, err := json.Marshal(args)
	if err != nil {
		return "", fmt.Errorf("marshal args: %w", err)
	}

	params := toolCallParams{Name: name, Arguments: argsJSON}
	result, err := c.call("tools/call", params)
	if err != nil {
		return "", err
	}

	var tcResult toolCallResult
	if err := json.Unmarshal(result, &tcResult); err != nil {
		return "", fmt.Errorf("unmarshal tool result: %w", err)
	}

	if len(tcResult.Content) == 0 {
		return "", fmt.Errorf("empty tool result")
	}

	if tcResult.IsError {
		return "", fmt.Errorf("tool error: %s", tcResult.Content[0].Text)
	}

	return tcResult.Content[0].Text, nil
}

func (c *MCPClient) CreateCart() (string, error) {
	result, err := c.CallTool("create_cart", map[string]interface{}{})
	if err != nil {
		return "", err
	}
	var wrapper struct {
		CartID string `json:"cart_id"`
	}
	if err := json.Unmarshal([]byte(result), &wrapper); err != nil {
		return "", fmt.Errorf("unmarshal cart_id: %w", err)
	}
	return wrapper.CartID, nil
}
