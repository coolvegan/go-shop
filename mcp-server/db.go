package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	_ "github.com/lib/pq"
)

type Product struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Price           string          `json:"price"`
	SpecialFeatures json.RawMessage `json:"special_features"`
	Vegan           bool            `json:"vegan"`
	ImageURL        string          `json:"image_url"`
}

type CartItem struct {
	ID              string          `json:"id"`
	Quantity        int             `json:"quantity"`
	SpecialFeatures json.RawMessage `json:"special_features"`
	ProductID       string          `json:"product_id"`
	CartID          string          `json:"cart_id"`
	ProductName     string          `json:"product_name"`
	ProductPrice    string          `json:"product_price"`
	ProductVegan    bool            `json:"product_vegan"`
	ProductImageURL string          `json:"product_image_url"`
}

type Order struct {
	ID          string          `json:"id"`
	TotalAmount string          `json:"total_amount"`
	Products    json.RawMessage `json:"products"`
	TxKey       string          `json:"tx_key"`
}

func OpenDB(connStr string) (*sql.DB, error) {
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}
	return db, nil
}

func RunSchema(db *sql.DB, schemaPath, seedPath string) error {
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		return fmt.Errorf("read schema: %w", err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		return fmt.Errorf("exec schema: %w", err)
	}

	seed, err := os.ReadFile(seedPath)
	if err != nil {
		return fmt.Errorf("read seed: %w", err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		return fmt.Errorf("exec seed: %w", err)
	}
	return nil
}

func GetAllProducts(db *sql.DB) ([]Product, error) {
	rows, err := db.Query(`SELECT id, name, price::text, special_features, vegan, image_url FROM products ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("query products: %w", err)
	}
	defer rows.Close()

	var products []Product
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &p.SpecialFeatures, &p.Vegan, &p.ImageURL); err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		p.Price = cleanMoney(p.Price)
		products = append(products, p)
	}
	return products, rows.Err()
}

func CreateCart(db *sql.DB) (string, error) {
	var id string
	err := db.QueryRow(`INSERT INTO carts DEFAULT VALUES RETURNING id`).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("create cart: %w", err)
	}
	return id, nil
}

func AddCartItem(db *sql.DB, cartID, productID string, quantity int, specialFeatures string) (string, error) {
	var id string
	err := db.QueryRow(
		`INSERT INTO cart_items (fk_cart_id, fk_product_id, quantity, special_features) VALUES ($1, $2, $3, $4) RETURNING id`,
		cartID, productID, quantity, specialFeatures,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("add cart item: %w", err)
	}
	return id, nil
}

func GetCartItems(db *sql.DB, cartID string) ([]CartItem, error) {
	rows, err := db.Query(`
		SELECT ci.id, ci.quantity, ci.special_features, ci.fk_product_id, ci.fk_cart_id,
		       p.name, p.price::text, p.vegan, p.image_url
		FROM cart_items ci
		JOIN products p ON p.id = ci.fk_product_id
		WHERE ci.fk_cart_id = $1
		ORDER BY ci.created_at`, cartID)
	if err != nil {
		return nil, fmt.Errorf("query cart items: %w", err)
	}
	defer rows.Close()

	var items []CartItem
	for rows.Next() {
		var item CartItem
		if err := rows.Scan(&item.ID, &item.Quantity, &item.SpecialFeatures, &item.ProductID, &item.CartID,
			&item.ProductName, &item.ProductPrice, &item.ProductVegan, &item.ProductImageURL); err != nil {
			return nil, fmt.Errorf("scan cart item: %w", err)
		}
		item.ProductPrice = cleanMoney(item.ProductPrice)
		items = append(items, item)
	}
	return items, rows.Err()
}

func RemoveCartItem(db *sql.DB, cartID, itemID string) error {
	result, err := db.Exec(`DELETE FROM cart_items WHERE id = $1 AND fk_cart_id = $2`, itemID, cartID)
	if err != nil {
		return fmt.Errorf("remove cart item: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return fmt.Errorf("cart item not found")
	}
	return nil
}

func ClearCart(db *sql.DB, cartID string) error {
	_, err := db.Exec(`DELETE FROM cart_items WHERE fk_cart_id = $1`, cartID)
	if err != nil {
		return fmt.Errorf("clear cart: %w", err)
	}
	return nil
}

func CreateOrder(db *sql.DB, cartID, txKey string) (string, string, error) {
	items, err := GetCartItems(db, cartID)
	if err != nil {
		return "", "", fmt.Errorf("get cart items: %w", err)
	}
	if len(items) == 0 {
		return "", "", fmt.Errorf("cart is empty")
	}

	productsJSON, err := json.Marshal(items)
	if err != nil {
		return "", "", fmt.Errorf("marshal products: %w", err)
	}

	total := calculateTotal(items)

	var orderID string
	err = db.QueryRow(
		`INSERT INTO orders (total_amount, products, tx_key) VALUES ($1::money, $2, $3) RETURNING id`,
		total, productsJSON, txKey,
	).Scan(&orderID)
	if err != nil {
		if isUniqueViolation(err) {
			return "", "", fmt.Errorf("duplicate tx_key: order already exists")
		}
		return "", "", fmt.Errorf("create order: %w", err)
	}

	return orderID, total, nil
}

func GetOrder(db *sql.DB, orderID string) (Order, error) {
	var o Order
	err := db.QueryRow(
		`SELECT id, total_amount::text, products, tx_key FROM orders WHERE id = $1`, orderID,
	).Scan(&o.ID, &o.TotalAmount, &o.Products, &o.TxKey)
	if err != nil {
		return Order{}, fmt.Errorf("get order: %w", err)
	}
	o.TotalAmount = cleanMoney(o.TotalAmount)
	return o, nil
}

func calculateTotal(items []CartItem) string {
	var sum float64
	for _, item := range items {
		price := parseMoney(item.ProductPrice)
		sum += price * float64(item.Quantity)
	}
	return fmt.Sprintf("%.2f", sum)
}

func parseMoney(s string) float64 {
	s = strings.TrimPrefix(s, "$")
	s = strings.TrimPrefix(s, "€")
	s = strings.ReplaceAll(s, ",", ".")
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}

func cleanMoney(s string) string {
	s = strings.TrimPrefix(s, "$")
	s = strings.TrimPrefix(s, "€")
	return s
}

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique")
}
