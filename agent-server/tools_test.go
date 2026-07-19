package main

import (
	"testing"
)

func TestAsOpenAITools(t *testing.T) {
	reg := NewToolRegistry(nil)
	RegisterAllTools(reg)

	tools := reg.AsOpenAITools()
	if len(tools) != 10 {
		t.Errorf("expected 10 tools, got %d", len(tools))
	}

	names := make(map[string]bool)
	for _, tool := range tools {
		names[tool.Function.Name] = true
	}
	expected := []string{"render_product_list", "create_cart", "add_to_cart", "render_cart", "remove_from_cart", "render_checkout", "create_order", "render_confirmation"}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("missing tool: %s", name)
		}
	}
}

func TestIsHTMLResult(t *testing.T) {
	reg := NewToolRegistry(nil)

	if !reg.IsHTMLResult("<div>test</div>") {
		t.Error("should detect HTML")
	}
	if reg.IsHTMLResult(`{"key":"value"}`) {
		t.Error("should not detect JSON as HTML")
	}
	if reg.IsHTMLResult("plain text") {
		t.Error("should not detect plain text as HTML")
	}
}
