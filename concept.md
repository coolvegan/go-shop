[12.07.26 22:16] Digital: Hier ist das Konzept:

---

Voice-Shop AI Agent — Architekturkonzept

Ziel

Ein KI-gesteuerter Shop, bei dem der User per Sprache oder Text bestellt. Der AI-Agent steuert den Sichtbereich (Produktbilder, Warenkorb, Checkout) per WebSocket, ruft Backend-Funktionen per MCP auf und führt den User durch den gesamten Kaufprozess — von der Produktsuche bis zur Zahlung.

Architektur-Übersicht

┌──────────────────────────────────────────────────────────┐
│  FRONTEND (Browser — statisches HTML/JS)                 │
│                                                          │
│  ┌────────────────────┐  ┌────────────────────────────┐  │
│  │  Chat-Panel         │  │  Sichtbereich              │  │
│  │  - Input-Feld        │  │  - Produktbilder           │  │
│  │  - Chat-Verlauf      │  │  - Warenkorb               │  │
│  │  - Mikrofon-Button   │  │  - Checkout-Formular       │  │
│  │  - Web Speech API    │  │  - Auth-Modal              │  │
│  └─────────┬──────────┘  └─────────────┬──────────────┘  │
│            │                           ▲                  │
│            │ WebSocket                 │ WebSocket        │
└────────────┼───────────────────────────┼──────────────────┘
             │                           │
             ▼                           │
┌────────────────────────────────────────┴──────────────────┐
│  AGENT-SERVER (Go — Port 3334)                            │
│                                                           │
│  ┌─────────────────────────────────────────────────────┐  │
│  │  LLM-Loop                                           │  │
│  │                                                     │  │
│  │  while not done:                                    │  │
│  │    response = LLM.chat(messages, tools)             │  │
│  │    if response.is_tool_call:                        │  │
│  │      result = execute_tool(response.tool_call)      │  │
│  │      messages.append(result)                        │  │
│  │    else:                                            │  │
│  │      send_to_frontend(response.text)                │  │
│  │      wait_for_user_input()                          │  │
│  └─────────────────────────────────────────────────────┘  │
│                                                           │
│  ┌─────────────────────────────────────────────────────┐  │
│  │  Tool Registry                                       │  │
│  │                                                     │  │
│  │  MCP-Tools (Backend):                               │  │
│  │    search_products(q)     → MCP-Server-Shop          │  │
│  │    get_product(id)        → MCP-Server-Shop          │  │
│  │    check_inventory(id)    → MCP-Server-Shop          │  │
│  │    add_to_cart(id,qty,opts) → MCP-Server-Shop        │  │
│  │    get_cart()             → MCP-Server-Shop          │  │
│  │    remove_from_cart(id)   → MCP-Server-Shop          │  │
│  │    create_order()         → MCP-Server-Shop          │  │
│  │                                                     │  │
│  │  UI-Tools (Frontend):                               │  │
│  │    show_products(products) → WebSocket               │  │
│  │    show_cart(cart)         → WebSocket               │  │
│  │    show_checkout()         → WebSocket               │  │
│  │    request_auth()          → WebSocket               │  │
│  │    show_confirmation(order)→ WebSocket               │  │
│  └─────────────────────────────────────────────────────┘  │
└──────────────────────────────────────────────────────────┘


Komponenten

1. Frontend (Single HTML-Datei, ~300 Zeilen)

Technologien:
- Vanilla JS + WebSocket
- Web Speech API für STT (SpeechRecognition)
- SpeechSynthesis für TTS (optional, kann auch Server-TTS sein)

UI-Komponenten:
- chat-panel: Input-Feld, Mikrofon-Button, Chat-Verlauf
- view-area: Dynamischer Sichtbereich, gesteuert durch UI-Tools
- cart-widget: Warenkorb-Anzeige (Badge mit Anzahl)

WebSocket-Protokoll: (1/3)
[12.07.26 22:16] Digital: // Client → Server
{"type": "user_message", "text": "2 Kugeln Vanille im Becher"}
{"type": "user_action", "action": "confirm_order"}
{"type": "user_action", "action": "auth_complete", "token": "..."}

// Server → Client
{"type": "agent_message", "text": "Vanille ist verfügbar. Becher oder Waffel?"}
{"type": "ui_update", "component": "products", "data": [...]}
{"type": "ui_update", "component": "cart", "data": {...}}
{"type": "ui_update", "component": "checkout", "data": {...}}
{"type": "ui_action", "action": "request_auth"}


2. Agent-Server (Go, ~500 Zeilen)

Kern-Loop:
func (a *Agent) HandleConversation(ws *websocket.Conn, userID string) {
    messages := []Message{
        {Role: "system", Content: systemPrompt},
    }

    for {
        // Warte auf User-Input
        userMsg := readFromWS(ws)
        messages = append(messages, Message{Role: "user", Content: userMsg})

        // LLM-Loop: solange Tool-Calls kommen
        for {
            resp := a.llm.Chat(messages, a.tools.AsOpenAITools())

            if resp.ToolCalls != nil {
                for _, tc := range resp.ToolCalls {
                    result := a.tools.Execute(tc.Name, tc.Arguments)
                    messages = append(messages, Message{
                        Role:       "tool",
                        Content:    result,
                        ToolCallID: tc.ID,
                    })
                }
                continue // nächste LLM-Runde
            }

            // Text-Antwort an User
            sendToWS(ws, "agent_message", resp.Content)
            messages = append(messages, Message{
                Role: "assistant", Content: resp.Content,
            })
            break // warte auf nächsten User-Input
        }
    }
}


System-Prompt (Kern):
Du bist ein Eisverkäufer. Du hilfst Kunden, Eis zu bestellen.

Regeln:
- Sei freundlich, kurz, hilfreich.
- Zeige Produkte IMMER mit show_products an, bevor du sie beschreibst.
- Bei "Vanille" oder "Schoko" ohne Spezifikation: frag nach vegan/normal.
- Frag nach Becher oder Waffel.
- Aktualisiere den Warenkorb nach jeder Änderung mit show_cart.
- Vor der Bestellung: zeige show_checkout und warte auf Bestätigung.
- NIEMALS selbstständig bestellen. create_order nur nach explizitem "Ja".
- Bei Unklarheiten: frag nach, statt zu raten.

Produkte:
- Vanille (vegan: 3,50€, normal: 3,00€)
- Schoko (vegan: 3,50€, normal: 3,00€)
- Erdbeere (vegan: 3,50€)
- Vegane Waffel: +0,50€


3. MCP-Server-Shop (Go, ~400 Zeilen)

Tools:

search_products
• Parameter: q (string)
• Return: [{id, name, price, vegan, image_url}]

get_product
• Parameter: id (string)
• Return: {id, name, price, vegan, image_url, in_stock}

check_inventory
• Parameter: id (string)
• Return: {in_stock: bool, quantity: int}

add_to_cart
• Parameter: id, quantity, container, vegan
• Return: {cart_id, item_count}

get_cart
• Parameter: —
• Return: {items: [...], total: float}

remove_from_cart
• Parameter: id
• Return: {cart_id, item_count}

create_order
• Parameter: payment_method
• Return: {order_id, total, status}

Datenhaltung:
- SQLite (eine DB-Datei)
- Tabellen: products, inventory, carts, cart_items, orders
- Kein Auth im MCP-Server — Auth läuft im Frontend/Agent

4. UI-Tools (im Agent-Server, kein MCP)

Diese Tools rufen keine externe API — sie pushen direkt per WebSocket ans Frontend:

func (a *Agent) showProducts(args map[string]any) string {
    products := args["products"].([]Product)
    a.ws.Send(UIUpdate{
        Component: "products",
        Data:      products,
    })
    return "Produkte angezeigt"
}


Sicherheits-Design

Kritische Operationen mit User-Bestätigung:
 (2/3)
[12.07.26 22:16] Digital: User sagt "Ja, bestellen"
  → LLM ruft show_checkout()  // UI zeigt Zusammenfassung + "Jetzt zahlen?"-Button
  → User klickt "Jetzt zahlen"
  → Frontend sendet {"type": "user_action", "action": "confirm_checkout"}
  → LLM ruft request_auth()   // UI zeigt Login/2FA
  → User authentifiziert sich
  → Frontend sendet {"type": "user_action", "action": "auth_complete"}
  → LLM ruft create_order()
  → LLM ruft show_confirmation()


Der LLM kann NIEMALS:
- create_order ohne vorheriges user_action "confirm_checkout"
- Zahlungsdaten sehen oder verarbeiten
- Auth-Tokens erhalten

Beispiel-Durchlauf

User: "Ich hätte gern 2 Kugeln Vanille im Becher"

Agent (LLM):
  → search_products("Vanille")
  ← [{id: "v1", name: "Vanille vegan", price: 3.50}, {id: "v2", name: "Vanille", price: 3.00}]
  → show_products([...])          // UI zeigt beide Vanille-Sorten
  → "Wir haben Vanille vegan (3,50€) und klassisch (3,00€). Welche darf's sein?"

User: "Vegan"

Agent:
  → add_to_cart("v1", quantity=2, container="becher")
  → get_cart()
  → show_cart({items: [{name: "Vanille vegan", qty: 2, price: 7.00}], total: 7.00})
  → "2x Vanille vegan im Becher für 7,00€. Noch einen Wunsch?"

User: "Nein, das reicht"

Agent:
  → show_checkout()
  → "Alles klar! 7,00€. Zum Bezahlen bitte auf 'Jetzt zahlen' klicken."

User: klickt "Jetzt zahlen"

Agent:
  → request_auth()
  → [User authentifiziert sich]
  → create_order("paypal")
  → show_confirmation({order_id: "ORD-42", total: 7.00})
  → "Bestellung ORD-42 ist eingegangen! 7,00€. Dein Eis kommt. 🍦"


Dateien & Deployment

/var/www/shop/           ← Caddy static files
  index.html             ← Frontend (eine Datei)
  shop.js                ← WebSocket-Client + UI-Logik
  shop.css               ← Dark-Theme, Eis-Design

/var/shop-agent/         ← Go-Agent
  main.go                ← Server + LLM-Loop + UI-Tools
  mcp_client.go          ← MCP-Client (stdio)
  tools.go               ← Tool-Registry

/var/shop-mcp/           ← MCP-Server
  main.go                ← MCP-Server (stdio)
  db.go                  ← SQLite-Queries
  products.sqlite        ← Produktdaten

/etc/caddy/conf.d/shop.marcokittel.de  ← Caddy-Konfig


Offene Fragen

1. LLM-Provider: DeepSeek, OpenRouter, oder lokal mit llama.cpp?
2. Payment-Integration: PayPal, Stripe, oder erstmal Fake-Checkout?
3. Session-Management: Pro WebSocket-Connection eine Cart — oder User-Login mit persistenter Cart?
4. Produktkatalog: Echte Eis-Produkte oder Demo-Daten?
5. TTS: Server-seitig (Edge TTS wie jetzt) oder Client-seitig (Web Speech API)? (3/3)
