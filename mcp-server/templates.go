package main

import (
	"fmt"
	"strings"
)

func RenderProductList(products []Product) string {
	var cards strings.Builder
	for _, p := range products {
		badge := ""
		if p.Vegan {
			badge = `<span class="badge badge-vegan">vegan</span>`
		}
		cards.WriteString(fmt.Sprintf(`
			<div class="product-card">
				<img src="%s" alt="%s" class="product-img">
				<div class="product-info">
					<h3>%s %s</h3>
					<p class="product-price">%s €</p>
					<button class="btn btn-primary"
						data-action="add_to_cart"
						data-product-id="%s"
						data-product-name="%s">In den Warenkorb</button>
				</div>
			</div>`, p.ImageURL, p.Name, p.Name, badge, p.Price, p.ID, p.Name))
	}
	return fmt.Sprintf(`<div class="product-list">%s</div>`, cards.String())
}

func RenderCart(cartID string, items []CartItem) string {
	if len(items) == 0 {
		return `<div class="cart-empty"><p>Dein Warenkorb ist leer.</p></div>`
	}

	var rows strings.Builder
	var total float64
	for _, item := range items {
		price := parseMoney(item.ProductPrice)
		subtotal := price * float64(item.Quantity)
		total += subtotal
		rows.WriteString(fmt.Sprintf(`
			<tr>
				<td>%s</td>
				<td>%d</td>
				<td>%.2f €</td>
				<td>%.2f €</td>
				<td><button class="btn btn-danger btn-sm"
					data-action="remove_from_cart"
					data-item-id="%s"
					data-cart-id="%s">Entfernen</button></td>
			</tr>`, item.ProductName, item.Quantity, price, subtotal, item.ID, cartID))
	}

	return fmt.Sprintf(`<div class="cart">
		<h2>Warenkorb</h2>
		<table class="cart-table">
			<thead><tr><th>Produkt</th><th>Menge</th><th>Preis</th><th>Summe</th><th></th></tr></thead>
			<tbody>%s</tbody>
		</table>
		<p class="cart-total"><strong>Gesamt: %.2f €</strong></p>
	</div>`, rows.String(), total)
}

func RenderCheckout(cartID string, items []CartItem, txKey string) string {
	if len(items) == 0 {
		return `<div class="checkout-empty"><p>Kein Warenkorb zum Bestellen.</p></div>`
	}

	var rows strings.Builder
	var total float64
	for _, item := range items {
		price := parseMoney(item.ProductPrice)
		subtotal := price * float64(item.Quantity)
		total += subtotal
		rows.WriteString(fmt.Sprintf(`
			<tr>
				<td>%s</td>
				<td>%d</td>
				<td>%.2f €</td>
			</tr>`, item.ProductName, item.Quantity, subtotal))
	}

	return fmt.Sprintf(`<div class="checkout">
		<h2>Bestellung abschließen</h2>
		<table class="checkout-table">
			<thead><tr><th>Produkt</th><th>Menge</th><th>Summe</th></tr></thead>
			<tbody>%s</tbody>
		</table>
		<p class="checkout-total"><strong>Gesamt: %.2f €</strong></p>
		<button class="btn btn-success btn-lg"
			data-action="create_order"
			data-cart-id="%s"
			data-tx-key="%s">Jetzt bestellen</button>
	</div>`, rows.String(), total, cartID, txKey)
}

func RenderConfirmation(order Order) string {
	return fmt.Sprintf(`<div class="confirmation">
		<h2>Bestellung bestätigt!</h2>
		<p>Deine Bestellung <strong>%s</strong> über <strong>%s €</strong> ist eingegangen.</p>
		<p>Vielen Dank für deinen Einkauf!</p>
	</div>`, order.ID, order.TotalAmount)
}
