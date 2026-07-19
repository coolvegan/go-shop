package main

import (
	"testing"
)

type mockLLM struct {
	responses []*LLMResponse
	callCount int
}

func (m *mockLLM) Chat(messages []LLMMessage, tools []OpenAITool) (*LLMResponse, error) {
	if m.callCount >= len(m.responses) {
		return &LLMResponse{Content: "done"}, nil
	}
	resp := m.responses[m.callCount]
	m.callCount++
	return resp, nil
}

func TestMockLLMToolCall(t *testing.T) {
	mock := &mockLLM{
		responses: []*LLMResponse{
			{
				ToolCalls: []ToolCall{
					{ID: "call_1", Function: ToolCallFunc{Name: "render_product_list", Arguments: "{}"}},
				},
			},
		},
	}

	resp, err := mock.Chat(nil, nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if len(resp.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(resp.ToolCalls))
	}
	if resp.ToolCalls[0].Function.Name != "render_product_list" {
		t.Errorf("expected render_product_list, got %s", resp.ToolCalls[0].Function.Name)
	}
}

func TestMockLLMText(t *testing.T) {
	mock := &mockLLM{
		responses: []*LLMResponse{
			{Content: "Hallo! Was darf's sein?"},
		},
	}

	resp, err := mock.Chat(nil, nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Content != "Hallo! Was darf's sein?" {
		t.Errorf("expected greeting, got %s", resp.Content)
	}
}
