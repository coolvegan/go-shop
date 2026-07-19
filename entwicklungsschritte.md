# Entwicklungsschritte — Voice-Shop AI Agent

## Phase 1: MCP-Server-Shop (Go, Port 3335)

### 1.1 Projekt-Grundgerüst
1. `go mod init` im Verzeichnis `/var/shop-mcp/`
2. `main.go` anlegen — HTTP-Server auf Port 3335 starten, Health-Endpoint `/health`
3. Server starten und `curl localhost:3335/health` → 200 OK prüfen

### 1.2 Datenbank
4. `schema.sql` schreiben — Tabellen: `products`, `carts`, `cart_items`, `orders`
5. `seed.sql` schreiben — Demo-Produkte (Vanille, Vanille vegan, Schoko, Schoko vegan, Erdbeere, Waffel-Aufpreis)
6. `db.go` anlegen — `OpenDB(path string) (*sql.DB, error)`, führt `schema.sql` und `seed.sql` aus
7. `db.go` — Funktion `GetAllProducts() ([]Product, error)`
8. `db.go` — Funktion `CreateCart() (cartID string, error)`
9. `db.go` — Funktion `AddCartItem(cartID, productID string, qty int, options string) error`
10. `db.go` — Funktion `GetCartItems(cartID string) ([]CartItem, error)`
11. `db.go` — Funktion `RemoveCartItem(cartID, itemID string) error`
12. `db.go` — Funktion `CreateOrder(cartID, txKey string) (orderID string, total float64, error)` — prüft txKey auf Dopplung
13. `db.go` — Funktion `GetOrder(orderID string) (Order, error)`
14. `db.go` — Funktion `MarkTxKeyUsed(txKey string) error`
15. `db.go` — Unit-Test: `GetAllProducts` liefert 6 Produkte
16. `db.go` — Unit-Test: `CreateCart` → `AddCartItem` → `GetCartItems` → `RemoveCartItem` → `GetCartItems` (leer)
17. `db.go` — Unit-Test: `CreateOrder` mit gleichem `txKey` zweimal → zweiter Aufruf schlägt fehl

### 1.3 HTML-Templates
18. `templates.go` anlegen — `Product` und `CartItem` Structs
19. `templates.go` — Funktion `RenderProductList(products []Product) string` → HTML mit `data-action="add_to_cart"` pro Produkt
20. `templates.go` — Funktion `RenderCart(cartID string, items []CartItem) string` → HTML mit `data-action="remove_from_cart"` pro Item
21. `templates.go` — Funktion `RenderCheckout(cartID string, items []CartItem, txKey string) string` → HTML mit `data-action="create_order"` und `data-tx-key`
22. `templates.go` — Funktion `RenderConfirmation(order Order) string` → HTML mit Bestellbestätigung
23. `templates.go` — Unit-Test: `RenderProductList` enthält `data-action="add_to_cart"`
24. `templates.go` — Unit-Test: `RenderCheckout` enthält `data-tx-key`

### 1.4 MCP-SSE-Endpunkte
25. MCP-SSE-Transport implementieren — `GET /sse` → SSE-Stream, `POST /message` → JSON-RPC
26. Tool `render_product_list` registrieren — ruft `GetAllProducts` + `RenderProductList`, returned HTML-String
27. Tool `add_to_cart` registrieren — Parameter: `cart_id`, `product_id`, `qty`, `options` → ruft `AddCartItem`
28. Tool `render_cart` registrieren — Parameter: `cart_id` → ruft `GetCartItems` + `RenderCart`
29. Tool `remove_from_cart` registrieren — Parameter: `cart_id`, `item_id` → ruft `RemoveCartItem`
30. Tool `render_checkout` registrieren — Parameter: `cart_id` → generiert `txKey`, ruft `GetCartItems` + `RenderCheckout`
31. Tool `create_order` registrieren — Parameter: `cart_id`, `tx_key` → ruft `CreateOrder`
32. Tool `render_confirmation` registrieren — Parameter: `order_id` → ruft `GetOrder` + `RenderConfirmation`
33. Integrationstest: MCP-Server starten, `curl POST /message` mit `tools/list` → 7 Tools
34. Integrationstest: `tools/call` → `render_product_list` → HTML-String mit Produkten
35. Integrationstest: `tools/call` → `add_to_cart` → `render_cart` → `render_checkout` → `create_order` → `render_confirmation` (End-to-End)

---

## Phase 2: Agent-Server (Go, Port 3334)

### 2.1 Projekt-Grundgerüst
36. `go mod init` im Verzeichnis `/var/shop-agent/`
37. `main.go` anlegen — HTTP-Server auf Port 3334, WebSocket-Upgrade auf `/ws`
38. Server starten, `wscat -c ws://localhost:3334/ws` → Verbindung steht

### 2.2 WebSocket-Handling
39. `ws.go` anlegen — `WSConn` Struct (Read/Write mit JSON)
40. `ws.go` — Funktion `ReadMessage(conn) → Message` (blockierend, parsed JSON)
41. `ws.go` — Funktion `WriteMessage(conn, msg)` (JSON-encode + write)
42. `ws.go` — Unit-Test: `WriteMessage` → `ReadMessage` Roundtrip

### 2.3 Session-Management
43. `session.go` anlegen — `SessionStore` Struct mit `map[string]string` (client_id → cart_id)
44. `session.go` — Funktion `GetOrCreateCart(clientID string) string` — existierende Cart zurück oder neue per MCP `CreateCart` anlegen
45. `session.go` — Unit-Test: zweimal `GetOrCreateCart` mit gleicher clientID → gleiche cartID

### 2.4 MCP-Client (SSE)
46. `mcp_client.go` anlegen — Verbindung zum MCP-Server per SSE aufbauen
47. `mcp_client.go` — Funktion `ListTools() ([]Tool, error)`
48. `mcp_client.go` — Funktion `CallTool(name string, args map[string]any) (string, error)`
49. `mcp_client.go` — Unit-Test: `ListTools` → 7 Tools
50. `mcp_client.go` — Unit-Test: `CallTool("render_product_list", {})` → HTML-String

### 2.5 LLM-Client
51. `llm.go` anlegen — `LLMClient` Interface: `Chat(messages, tools) → (Response, error)`
52. `llm.go` — OpenAI-kompatible Implementierung (DeepSeek/OpenRouter), konfigurierbar per Env
53. `llm.go` — `Response` Struct: `Content string`, `ToolCalls []ToolCall`
54. `llm.go` — Unit-Test: Mock-LLM, der Tool-Call returned
55. `llm.go` — Unit-Test: Mock-LLM, der Text returned

### 2.6 Tool-Registry
56. `tools.go` anlegen — `ToolRegistry` Struct, hält Tool-Definitionen (Name, Description, Parameters)
57. `tools.go` — Funktion `Register(tool Tool)`
58. `tools.go` — Funktion `AsOpenAITools() []OpenAITool` — konvertiert ins OpenAI-Format
59. `tools.go` — Funktion `Execute(name string, args map[string]any) string` — dispatched an MCP-Client
60. `tools.go` — Alle 7 MCP-Tools registrieren (mit Beschreibungen für den LLM)
61. `tools.go` — Unit-Test: `AsOpenAITools` liefert 7 Tools im OpenAI-Format

### 2.7 LLM-Loop
62. `agent.go` anlegen — `Agent` Struct (LLMClient, ToolRegistry, SessionStore, MCPClient)
63. `agent.go` — Funktion `HandleConversation(ws *WSConn, clientID string)`
64. `agent.go` — System-Prompt als Konstante
65. `agent.go` — Initialer Aufruf: `render_product_list` → `ai_html` an Frontend + Begrüßungstext
66. `agent.go` — Haupt-Loop: User-Input lesen → LLM aufrufen → Tool-Calls ausführen → Ergebnisse an LLM zurück → Text-Antwort an Frontend
67. `agent.go` — `ai_html`-Erkennung: wenn Tool-Result HTML enthält → als `ai_html`-Message an Frontend senden
68. `agent.go` — `user_action`-Handling: `add_to_cart`, `remove_from_cart`, `create_order` → als User-Nachricht in den LLM-Loop einspeisen
69. `agent.go` — Integrationstest: Mock-WebSocket + Mock-LLM → "2 Kugeln Vanille" → Tool-Call `add_to_cart` → Tool-Call `render_cart` → `ai_html` + `agent_message`

### 2.8 Verdrahtung
70. `main.go` — WebSocket-Handler: `client_id` aus erster Nachricht extrahieren, `Agent.HandleConversation` starten
71. `main.go` — MCP-Client beim Start verbinden, Tools registrieren
72. `main.go` — Env-Vars: `LLM_API_KEY`, `LLM_BASE_URL`, `LLM_MODEL`, `MCP_SERVER_URL`

---

## Phase 3: Frontend (HTML/JS/CSS)

### 3.1 HTML-Grundgerüst
73. `index.html` anlegen — Grundstruktur: `<div id="chat">` + `<ai></ai>`
74. `index.html` — Chat-Panel: `<div id="messages">` + `<input id="user-input">` + `<button id="send-btn">`
75. `index.html` — Mikrofon-Button `<button id="mic-btn">`
76. `index.html` — `<ai>`-Element (leer, wird per innerHTML befüllt)

### 3.2 CSS
77. `shop.css` anlegen — Dark-Theme, Grundfarben, Schrift
78. `shop.css` — Chat-Panel: Nachrichten-Styling (User rechts, Agent links), Input-Feld
79. `shop.css` — `<ai>`-Bereich: Produktkarten, Warenkorb-Tabelle, Checkout-Formular, Buttons
80. `shop.css` — Mobile-Responsive: max-width, flex-direction column

### 3.3 WebSocket-Client
81. `shop.js` anlegen — `client_id` aus localStorage oder neu generieren
82. `shop.js` — WebSocket-Verbindung zu `ws://localhost:3334/ws` aufbauen
83. `shop.js` — `client_id` als erste Nachricht nach Connect senden
84. `shop.js` — Reconnect-Logik: bei Verbindungsabbruch nach 2s neu verbinden
85. `shop.js` — Nachrichten-Parser: `agent_message` → Chat anzeigen, `ai_html` → `<ai>`-innerHTML setzen

### 3.4 Chat-Panel
86. `shop.js` — `sendMessage(text)` → `{"type": "user_message", "text": text}` per WS senden
87. `shop.js` — Enter-Taste im Input-Feld → `sendMessage`
88. `shop.js` — Send-Button → `sendMessage`
89. `shop.js` — `agent_message` empfangen → als Chat-Bubble im `#messages`-Div rendern
90. `shop.js` — Eigene Nachrichten als Chat-Bubble rendern
91. `shop.js` — Auto-Scroll zum neuesten Chat-Eintrag

### 3.5 AI-Bereich + Event-Delegation
92. `shop.js` — `ai_html` empfangen → `document.querySelector("ai").innerHTML = data.html`
93. `shop.js` — Event-Listener auf `<ai>`: `click` → `data-action` auslesen
94. `shop.js` — `data-*`-Attribute als Payload sammeln, `user_action` per WS senden
95. `shop.js` — Test: Button mit `data-action="add_to_cart" data-product-id="v1"` klicken → WS-Nachricht prüfen

### 3.6 Sprach-Eingabe (STT)
96. `shop.js` — Mikrofon-Button: `SpeechRecognition` starten/stoppen
97. `shop.js` — `onresult` → Transkript in Input-Feld schreiben + automatisch senden
98. `shop.js` — Mikrofon-Button visuelles Feedback (aktiv/inaktiv)

### 3.7 Integration
99. `index.html` — `shop.css` und `shop.js` einbinden
100. Browser-Test: Seite öffnen → WebSocket verbindet → `client_id` gesendet → `ai_html` mit Produktliste erscheint → Chat-Nachricht "Hallo!" erscheint
101. Browser-Test: Text eingeben → Antwort vom Agent erscheint
102. Browser-Test: Produkt-Button klicken → `user_action` gesendet → Warenkorb erscheint
103. Browser-Test: "Bestellen" klicken → Bestellbestätigung erscheint
104. Browser-Test: Seite neuladen → gleiche `client_id` → Cart persistiert

---

## Phase 4: System-Prompt & Feintuning

105. System-Prompt in `agent.go` verfeinern — Tool-Beschreibungen präzise, Edge-Cases abdecken
106. Test-Durchlauf: "Ich will Eis" → Produktliste erscheint
107. Test-Durchlauf: "Vanille" → Agent fragt vegan/normal
108. Test-Durchlauf: "2 Kugeln Schoko vegan in der Waffel" → korrekt im Warenkorb
109. Test-Durchlauf: "Bestellen" → Checkout → Button-Klick → Bestätigung
110. Test-Durchlauf: Doppelklick auf "Bestellen" → nur eine Order, zweiter Versuch schlägt fehl
