package main

import (
	"sync"
)

type CartCreator interface {
	CreateCart() (string, error)
}

type SessionStore struct {
	mu      sync.RWMutex
	cartMap map[string]string
	mcp     CartCreator
}

func NewSessionStore(mcp CartCreator) *SessionStore {
	return &SessionStore{
		cartMap: make(map[string]string),
		mcp:     mcp,
	}
}

func (s *SessionStore) GetOrCreateCart(clientID string) (string, error) {
	s.mu.RLock()
	cartID, ok := s.cartMap[clientID]
	s.mu.RUnlock()
	if ok {
		return cartID, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if cartID, ok := s.cartMap[clientID]; ok {
		return cartID, nil
	}

	cartID, err := s.mcp.CreateCart()
	if err != nil {
		return "", err
	}

	s.cartMap[clientID] = cartID
	return cartID, nil
}
