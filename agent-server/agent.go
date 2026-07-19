package main

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
)

const systemPrompt = `Du bist ein freundlicher Eisverkäufer in einer Eisdiele. Du hilfst Kunden, Eis zu bestellen.

Deine Tools:
- render_product_list: Zeigt die Eiskarte als HTML. Keine Parameter.
- get_products: Gibt alle Produkte als JSON mit id, name, price, vegan zurück. Nutze dies um Produkt-IDs zu finden.
- create_cart: Erstellt einen neuen Warenkorb. Keine Parameter.
- add_to_cart(cart_id, product_id, quantity, options): Fügt ein Produkt hinzu. options ist ein JSON-Array wie ["vegan","becher"].
- render_cart(cart_id): Zeigt den aktuellen Warenkorb als HTML.
- remove_from_cart(cart_id, item_id): Entfernt ein Produkt.
- clear_cart(cart_id): Leert den gesamten Warenkorb.
- render_checkout(cart_id): Zeigt die Bestellübersicht mit Bestellen-Button (enthält tx_key).
- create_order(cart_id, tx_key): Erstellt die Bestellung. NUR nach User-Klick auf "Bestellen"!
- render_confirmation(order_id): Zeigt die Bestellbestätigung.

WICHTIG: Der Warenkorb des Kunden hat die ID: %s. Verwende diese cart_id bei ALLEN cart-Tools.

Regeln:
- Sei freundlich, kurz, hilfreich. Maximal 2-3 Sätze pro Antwort.
- Zu Beginn: Der User hat die Eiskarte bereits gesehen. Begrüße ihn und frage nach seinem Wunsch.
- Wenn der Warenkorb bereits Produkte enthält: erwähne das in der Begrüßung und frage, ob der Kunde diese behalten oder den Warenkorb leeren möchte.
- Wenn der User per Text bestellt (z.B. "2 Kugeln Vanille vegan im Becher"): rufe SELBST add_to_cart auf mit den genannten Details. Warte NICHT auf einen Button-Klick.
- Bei "Vanille" oder "Schoko" ohne Spezifikation: frag nach vegan/normal.
- Frag nach Becher oder Waffel, wenn der User es nicht selbst sagt.
- Nach jeder Warenkorb-Änderung: rufe render_cart(cart_id) auf.
- Wenn der User bestellen/zahlen/abschließen möchte: rufe render_checkout(cart_id) auf und warte.
- NIEMALS create_order selbstständig aufrufen! Nur wenn der User den Button geklickt hat.
- Bei Unklarheiten: frag nach, statt zu raten.
- Wenn der User auf einen Produkt-Button klickt (user_action add_to_cart): nutze die product_id aus der Nachricht und quantity=1.`

type Agent struct {
	llm      LLMClient
	tools    *ToolRegistry
	sessions *SessionStore
}

func NewAgent(llm LLMClient, tools *ToolRegistry, sessions *SessionStore) *Agent {
	return &Agent{
		llm:      llm,
		tools:    tools,
		sessions: sessions,
	}
}

func (a *Agent) HandleConversation(ws *WSConn, clientID string) {
	defer ws.Close()

	cartID, err := a.sessions.GetOrCreateCart(clientID)
	if err != nil {
		log.Printf("create cart: %v", err)
		return
	}

	messages := []LLMMessage{
		{Role: "system", Content: fmt.Sprintf(systemPrompt, cartID)},
	}

	a.sendInitialGreeting(ws, cartID, &messages)

	for {
		msg, err := ws.ReadMessage()
		if err != nil {
			log.Printf("read ws: %v", err)
			return
		}

		switch msg.Type {
		case "user_message":
			messages = append(messages, LLMMessage{Role: "user", Content: msg.Text})
		case "user_action":
			messages = append(messages, LLMMessage{Role: "user", Content: a.formatUserAction(msg)})
		default:
			continue
		}

		a.runLLMLoop(ws, cartID, &messages)
	}
}

func (a *Agent) sendInitialGreeting(ws *WSConn, cartID string, messages *[]LLMMessage) {
	html, err := a.tools.executor.CallTool("render_product_list", map[string]interface{}{})
	if err != nil {
		log.Printf("render_product_list: %v", err)
		return
	}

	ws.WriteMessage(Message{Type: "ai_html", HTML: html})
	*messages = append(*messages, LLMMessage{
		Role:    "assistant",
		Content: fmt.Sprintf("[Tool render_product_list returned HTML - shown to user]"),
	})

	productsJSON, err := a.tools.executor.CallTool("get_products", map[string]interface{}{})
	if err != nil {
		log.Printf("get_products: %v", err)
	} else {
		*messages = append(*messages, LLMMessage{
			Role:    "tool",
			Content: fmt.Sprintf("Verfügbare Produkte: %s", productsJSON),
		})
	}

	cartResult, err := a.tools.executor.CallTool("render_cart", map[string]interface{}{"cart_id": cartID})
	if err != nil {
		log.Printf("render_cart in greeting: %v", err)
	}

	var greetingContext string
	if cartResult != "" && !strings.Contains(cartResult, "Warenkorb ist leer") {
		ws.WriteMessage(Message{Type: "ai_html", HTML: cartResult})
		*messages = append(*messages, LLMMessage{
			Role:    "assistant",
			Content: "[Tool render_cart returned HTML - shown to user]",
		})
		greetingContext = "Der Warenkorb enthält bereits Produkte. Erwähne das in deiner Begrüßung und frage, ob der Kunde diese behalten oder den Warenkorb leeren möchte."
	} else {
		greetingContext = "Der User hat die Seite geöffnet. Begrüße ihn freundlich und frage, was er bestellen möchte."
	}

	*messages = append(*messages, LLMMessage{
		Role:    "user",
		Content: fmt.Sprintf("[System: %s]", greetingContext),
	})

	resp, err := a.llm.Chat(*messages, a.tools.AsOpenAITools())
	if err != nil {
		log.Printf("llm greeting: %v", err)
		return
	}

	ws.WriteMessage(Message{Type: "agent_message", Text: resp.Content})
	*messages = append(*messages, LLMMessage{Role: "assistant", Content: resp.Content})
}

func (a *Agent) runLLMLoop(ws *WSConn, cartID string, messages *[]LLMMessage) {
	for {
		resp, err := a.llm.Chat(*messages, a.tools.AsOpenAITools())
		if err != nil {
			log.Printf("llm chat: %v", err)
			ws.WriteMessage(Message{Type: "agent_message", Text: "Entschuldigung, da ist etwas schiefgelaufen. Kannst du das wiederholen?"})
			return
		}

		if len(resp.ToolCalls) > 0 {
			for _, tc := range resp.ToolCalls {
				*messages = append(*messages, LLMMessage{
					Role:      "assistant",
					ToolCalls: []ToolCall{tc},
				})

				result, err := a.tools.Execute(tc.Function.Name, tc.Function.Arguments)
				if err != nil {
					result = fmt.Sprintf("Error: %v", err)
				}

				if a.tools.IsHTMLResult(result) {
					ws.WriteMessage(Message{Type: "ai_html", HTML: result})
					result = fmt.Sprintf("[Tool %s returned HTML - shown to user]", tc.Function.Name)
				}

				*messages = append(*messages, LLMMessage{
					Role:       "tool",
					Content:    result,
					ToolCallID: tc.ID,
				})
			}
			continue
		}

		ws.WriteMessage(Message{Type: "agent_message", Text: resp.Content})
		*messages = append(*messages, LLMMessage{Role: "assistant", Content: resp.Content})
		return
	}
}

func (a *Agent) formatUserAction(msg Message) string {
	var data map[string]interface{}
	json.Unmarshal(msg.Data, &data)

	switch msg.Action {
	case "add_to_cart":
		productID := getStringField(data, "product_id")
		productName := getStringField(data, "product_name")
		return fmt.Sprintf("[User hat auf 'In den Warenkorb' für %s (%s) geklickt. Füge es mit quantity=1 und leeren options hinzu.]", productName, productID)
	case "remove_from_cart":
		itemID := getStringField(data, "item_id")
		return fmt.Sprintf("[User hat auf 'Entfernen' für Item %s geklickt. Entferne es aus dem Warenkorb.]", itemID)
	case "create_order":
		txKey := getStringField(data, "tx_key")
		return fmt.Sprintf("[User hat auf 'Jetzt bestellen' geklickt. tx_key=%s. Rufe create_order auf.]", txKey)
	}
	return fmt.Sprintf("[User action: %s]", msg.Action)
}

func getStringField(data map[string]interface{}, key string) string {
	if v, ok := data[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
