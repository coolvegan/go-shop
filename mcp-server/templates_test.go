package main

import (
	"strings"
	"testing"
)

func TestRenderProductListContainsDataAction(t *testing.T) {
	products := []Product{
		{ID: "p1", Name: "Vanille", Price: "3.00", Vegan: false, ImageURL: "/img/vanille.png"},
		{ID: "p2", Name: "Vanille vegan", Price: "3.50", Vegan: true, ImageURL: "/img/vanille-vegan.png"},
	}

	html := RenderProductList(products)

	if !strings.Contains(html, `data-action="add_to_cart"`) {
		t.Error("RenderProductList missing data-action='add_to_cart'")
	}
	if !strings.Contains(html, `data-product-id="p1"`) {
		t.Error("RenderProductList missing data-product-id")
	}
	if !strings.Contains(html, "Vanille") {
		t.Error("RenderProductList missing product name")
	}
}

func TestRenderCheckoutContainsTxKey(t *testing.T) {
	items := []CartItem{
		{ID: "ci1", Quantity: 2, ProductName: "Vanille vegan", ProductPrice: "3.50"},
	}

	html := RenderCheckout("cart1", items, "abc-123")

	if !strings.Contains(html, `data-tx-key="abc-123"`) {
		t.Error("RenderCheckout missing data-tx-key")
	}
	if !strings.Contains(html, `data-action="create_order"`) {
		t.Error("RenderCheckout missing data-action='create_order'")
	}
}

func TestRenderCartEmpty(t *testing.T) {
	html := RenderCart("cart1", nil)
	if !strings.Contains(html, "Warenkorb ist leer") {
		t.Error("RenderCart should show empty message")
	}
}

func TestRenderCheckoutEmpty(t *testing.T) {
	html := RenderCheckout("cart1", nil, "tx")
	if !strings.Contains(html, "Kein Warenkorb") {
		t.Error("RenderCheckout should show empty message")
	}
}

func TestRenderConfirmation(t *testing.T) {
	order := Order{ID: "ORD-42", TotalAmount: "7.00"}
	html := RenderConfirmation(order)
	if !strings.Contains(html, "ORD-42") {
		t.Error("RenderConfirmation missing order ID")
	}
	if !strings.Contains(html, "7.00") {
		t.Error("RenderConfirmation missing total")
	}
}
