package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"testing"
)

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()
	connStr := os.Getenv("TEST_DB_URL")
	if connStr == "" {
		connStr = "postgres://postgres:postgres@localhost:5432/go_shop_test?sslmode=disable"
	}

	db, err := OpenDB(connStr)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	db.Exec("DROP SCHEMA public CASCADE")
	db.Exec("CREATE SCHEMA public")

	err = RunSchema(db, "../schema.sql", "../seed.sql")
	if err != nil {
		t.Fatalf("run schema: %v", err)
	}

	t.Cleanup(func() {
		db.Exec("DROP SCHEMA public CASCADE")
		db.Exec("CREATE SCHEMA public")
		db.Close()
	})

	return db
}

func TestGetAllProducts(t *testing.T) {
	db := setupTestDB(t)

	products, err := GetAllProducts(db)
	if err != nil {
		t.Fatalf("GetAllProducts: %v", err)
	}

	if len(products) != 6 {
		t.Errorf("expected 6 products, got %d", len(products))
	}

	names := make(map[string]bool)
	for _, p := range products {
		names[p.Name] = true
	}
	expected := []string{"Erdbeere", "Schoko", "Schoko vegan", "Vanille", "Vanille vegan", "Waffel (vegan)"}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("missing product: %s", name)
		}
	}
}

func TestCartFlow(t *testing.T) {
	db := setupTestDB(t)

	cartID, err := CreateCart(db)
	if err != nil {
		t.Fatalf("CreateCart: %v", err)
	}
	if cartID == "" {
		t.Fatal("cartID is empty")
	}

	products, _ := GetAllProducts(db)
	vanilleID := products[0].ID

	itemID, err := AddCartItem(db, cartID, vanilleID, 2, `["vegan","becher"]`)
	if err != nil {
		t.Fatalf("AddCartItem: %v", err)
	}
	if itemID == "" {
		t.Fatal("itemID is empty")
	}

	items, err := GetCartItems(db, cartID)
	if err != nil {
		t.Fatalf("GetCartItems: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].Quantity != 2 {
		t.Errorf("expected quantity 2, got %d", items[0].Quantity)
	}

	var sf []string
	json.Unmarshal(items[0].SpecialFeatures, &sf)
	if len(sf) != 2 || sf[0] != "vegan" || sf[1] != "becher" {
		t.Errorf("unexpected special_features: %s", items[0].SpecialFeatures)
	}

	err = RemoveCartItem(db, cartID, itemID)
	if err != nil {
		t.Fatalf("RemoveCartItem: %v", err)
	}

	items, err = GetCartItems(db, cartID)
	if err != nil {
		t.Fatalf("GetCartItems after remove: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected 0 items, got %d", len(items))
	}
}

func TestCreateOrderDuplicateTxKey(t *testing.T) {
	db := setupTestDB(t)

	cartID, _ := CreateCart(db)
	products, _ := GetAllProducts(db)
	AddCartItem(db, cartID, products[0].ID, 1, `[]`)

	orderID1, total1, err := CreateOrder(db, cartID, "550e8400-e29b-41d4-a716-446655440000")
	if err != nil {
		t.Fatalf("first CreateOrder: %v", err)
	}
	if orderID1 == "" {
		t.Fatal("orderID1 is empty")
	}
	if total1 == "" {
		t.Fatal("total1 is empty")
	}

	cartID2, _ := CreateCart(db)
	AddCartItem(db, cartID2, products[1].ID, 1, `[]`)

	_, _, err = CreateOrder(db, cartID2, "550e8400-e29b-41d4-a716-446655440000")
	if err == nil {
		t.Fatal("expected error on duplicate tx_key, got nil")
	}
}
