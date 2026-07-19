package main

import (
	"encoding/json"
	"strings"
)

type ToolExecutor interface {
	CallTool(name string, args map[string]interface{}) (string, error)
}

type ToolRegistry struct {
	tools    []Tool
	executor ToolExecutor
}

func NewToolRegistry(executor ToolExecutor) *ToolRegistry {
	return &ToolRegistry{executor: executor}
}

func (r *ToolRegistry) Register(tool Tool) {
	r.tools = append(r.tools, tool)
}

func (r *ToolRegistry) AsOpenAITools() []OpenAITool {
	var result []OpenAITool
	for _, t := range r.tools {
		result = append(result, OpenAITool{
			Type: "function",
			Function: FunctionDef{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}
	return result
}

func (r *ToolRegistry) Execute(name string, argsJSON string) (string, error) {
	var args map[string]interface{}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		args = make(map[string]interface{})
	}
	return r.executor.CallTool(name, args)
}

func (r *ToolRegistry) IsHTMLResult(result string) bool {
	return strings.HasPrefix(strings.TrimSpace(result), "<")
}

func RegisterAllTools(reg *ToolRegistry) {
	tools := []Tool{
		{
			Name:        "render_product_list",
			Description: "Zeigt die Produktliste als HTML an. Keine Parameter nötig.",
			InputSchema: InputSchema{Type: "object", Properties: map[string]Property{}},
		},
		{
			Name:        "get_products",
			Description: "Gibt alle Produkte als JSON-Liste mit id, name, price, vegan zurück. Nutze dies um Produkt-IDs zu finden.",
			InputSchema: InputSchema{Type: "object", Properties: map[string]Property{}},
		},
		{
			Name:        "create_cart",
			Description: "Erstellt einen neuen leeren Warenkorb und gibt die cart_id zurück.",
			InputSchema: InputSchema{Type: "object", Properties: map[string]Property{}},
		},
		{
			Name:        "add_to_cart",
			Description: "Fügt ein Produkt zum Warenkorb hinzu. options ist ein JSON-Array mit Strings wie [\"vegan\",\"becher\"].",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id":    {Type: "string", Description: "Die Warenkorb-ID"},
					"product_id": {Type: "string", Description: "Die Produkt-ID"},
					"quantity":   {Type: "integer", Description: "Anzahl"},
					"options":    {Type: "string", Description: "JSON-Array mit Optionen, z.B. [\"vegan\",\"becher\"]"},
				},
				Required: []string{"cart_id", "product_id", "quantity", "options"},
			},
		},
		{
			Name:        "render_cart",
			Description: "Zeigt den Warenkorb als HTML an.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id": {Type: "string", Description: "Die Warenkorb-ID"},
				},
				Required: []string{"cart_id"},
			},
		},
		{
			Name:        "remove_from_cart",
			Description: "Entfernt ein Produkt aus dem Warenkorb.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id": {Type: "string", Description: "Die Warenkorb-ID"},
					"item_id": {Type: "string", Description: "Die Cart-Item-ID"},
				},
				Required: []string{"cart_id", "item_id"},
			},
		},
		{
			Name:        "render_checkout",
			Description: "Zeigt die Bestellübersicht mit einem Bestellen-Button an. Generiert einen tx_key für Idempotenz.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id": {Type: "string", Description: "Die Warenkorb-ID"},
				},
				Required: []string{"cart_id"},
			},
		},
		{
			Name:        "clear_cart",
			Description: "Leert den gesamten Warenkorb. Entfernt alle Items.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id": {Type: "string", Description: "Die Warenkorb-ID"},
				},
				Required: []string{"cart_id"},
			},
		},
		{
			Name:        "create_order",
			Description: "Erstellt eine Bestellung. Darf NUR nach explizitem User-Klick auf 'Bestellen' aufgerufen werden.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"cart_id": {Type: "string", Description: "Die Warenkorb-ID"},
					"tx_key":  {Type: "string", Description: "Der Transaktions-Key aus dem Checkout"},
				},
				Required: []string{"cart_id", "tx_key"},
			},
		},
		{
			Name:        "render_confirmation",
			Description: "Zeigt die Bestellbestätigung als HTML an.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"order_id": {Type: "string", Description: "Die Bestell-ID"},
				},
				Required: []string{"order_id"},
			},
		},
	}
	for _, t := range tools {
		reg.Register(t)
	}
}
