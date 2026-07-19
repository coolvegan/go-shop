package main

import (
	"testing"
)

type mockMCPClient struct {
	carts map[string]string
}

func (m *mockMCPClient) CreateCart() (string, error) {
	return "cart-1", nil
}

func TestGetOrCreateCartSameClient(t *testing.T) {
	mock := &mockMCPClient{carts: make(map[string]string)}
	store := NewSessionStore(mock)

	cart1, err := store.GetOrCreateCart("client-1")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}

	cart2, err := store.GetOrCreateCart("client-1")
	if err != nil {
		t.Fatalf("second call: %v", err)
	}

	if cart1 != cart2 {
		t.Errorf("expected same cart, got %s and %s", cart1, cart2)
	}
}
