Voice-Shop AI Agent — Grobkonzept

Ziel

Ein KI-gesteuerter Eis-Shop, bei dem der User per Sprache oder Text bestellt. Der AI-Agent steuert den Sichtbereich per WebSocket, ruft Backend-Funktionen per MCP (SSE) auf und führt den User durch den gesamten Kaufprozess. Kein Auth, kein echtes Payment — create_order schreibt nur einen Verkaufsposten in SQLite.

Architektur-Übersicht

┌──────────────────────────────────────────────────────────┐
│  FRONTEND (Browser — statisches HTML/JS)                 │
│                                                          │
│  ┌────────────────────────────────────────────────────┐  │
│  │  Chat-Panel (oben)                                  │  │
│  │  - Input-Feld, Mikrofon-Button, Chat-Verlauf        │  │
│  │  - Web Speech API (STT)                             │  │
│  └────────────────────────────────────────────────────┘  │
│  ┌────────────────────────────────────────────────────┐  │
│  │  <ai> Bereich (unten)                               │  │
│  │  - innerHTML aus ai_html-Nachrichten                │  │
│  │  - Event-Delegation auf data-action-Attributen       │  │
│  └────────────────────────────────────────────────────┘  │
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
│  │      send_to_frontend(agent_message, text)          │  │
│  │      wait_for_user_input()                          │  │
│  └─────────────────────────────────────────────────────┘  │
│                                                           │
│  ┌─────────────────────────────────────────────────────┐  │
│  │  Session-Management                                 │  │
│  │  map[client_id] → cart_id  (in-memory)              │  │
│  └─────────────────────────────────────────────────────┘  │
│                                                           │
│  ┌─────────────────────────────────────────────────────┐  │
│  │  MCP-Client (SSE)                                   │  │
│  │  Verbindet sich per SSE zum MCP-Server-Shop         │  │
│  │  Leitet Tool-Calls des LLM an den MCP-Server weiter │  │
│  └─────────────────────────────────────────────────────┘  │
└──────────────────────────────────────────────────────────┘
             │
             │ SSE (HTTP)
             ▼
┌──────────────────────────────────────────────────────────┐
│  MCP-SERVER-SHOP (Go — Port 3335)                        │
│                                                          │
│  Tools (alle liefern fertiges HTML, kein JSON):          │
│                                                          │
│  render_product_list()                                   │
│    → HTML: Produktkarte mit data-action="add_to_cart"    │
│                                                          │
│  add_to_cart(cart_id, product_id, qty, options)          │
│    → {cart_id, item_count}                               │
│                                                          │
│  render_cart(cart_id)                                    │
│    → HTML: Warenkorb mit data-action="remove_from_cart"  │
│                                                          │
│  remove_from_cart(cart_id, item_id)                      │
│    → {cart_id, item_count}                               │
│                                                          │
│  render_checkout(cart_id)                                │
│    → HTML: Zusammenfassung + "Bestellen"-Button           │
│    → Enthält tx_key (Idempotenz)                         │
│                                                          │
│  create_order(cart_id, tx_key)                           │
│    → {order_id, total}                                   │
│    → Prüft tx_key, schreibt Verkaufsposten in DB         │
│                                                          │
│  render_confirmation(order_id)                           │
│    → HTML: Bestellbestätigung                            │
│                                                          │
│  Datenhaltung: SQLite                                    │
│  Tabellen: products, carts, cart_items, orders           │
└──────────────────────────────────────────────────────────┘


Session-Management (KISS)

- Frontend generiert client_id (UUID) beim ersten Besuch → localStorage
- Sendet client_id bei jedem WebSocket-Connect mit
- Agent-Server: map[string]string — client_id → cart_id (in-memory)
- Reconnect → gleiche client_id → gleiche Cart
- Kein Expiry, kein Cleanup, kein Auth


WebSocket-Protokoll

// Client → Server
{"type": "user_message", "text": "2 Kugeln Vanille im Becher"}
{"type": "user_action", "action": "add_to_cart", "data": {"product_id": "v1", "qty": 2}}
{"type": "user_action", "action": "remove_from_cart", "data": {"item_id": "..."}}
{"type": "user_action", "action": "create_order", "data": {"tx_key": "..."}}

// Server → Client
{"type": "agent_message", "text": "Vanille vegan oder klassisch?"}
{"type": "ai_html", "html": "<div class='products'>...</div>"}


Event-Delegation im Frontend

Das <ai>-Element hat einen einzigen Event-Listener:

aiElement.addEventListener("click", (e) => {
    const btn = e.target.closest("[data-action]");
    if (!btn) return;

    const action = btn.dataset.action;
    const data = {};
    for (const [key, value] of Object.entries(btn.dataset)) {
        if (key !== "action") data[key] = value;
    }

    ws.send(JSON.stringify({
        type: "user_action",
        action: action,
        data: data,
    }));
});

Der LLM muss kein HTML generieren. Die MCP-Tools liefern fertiges HTML
mit data-action-Attributen. Das Frontend dispatched Klicks per WebSocket
zurück zum Agent.


Idempotenz

render_checkout generiert einen tx_key (UUID), der im HTML eingebettet wird.
create_order prüft den tx_key — wird er ein zweites Mal verwendet, lehnt der
MCP-Server ab. Verhindert Doppel-Bestellungen durch doppelte Klicks.


Beispiel-Durchlauf

User öffnet Seite
  → Frontend generiert client_id, speichert in localStorage
  → WebSocket-Connect mit client_id
  → Agent: render_product_list()
  → ai_html: Produktkarte mit allen Eissorten
  → agent_message: "Hallo! Hier ist unsere Eiskarte. Was darf's sein?"

User: "2 Kugeln Vanille vegan im Becher"
  → Agent (LLM): add_to_cart(cart_id, "v1", 2, "becher")
  → Agent (LLM): render_cart(cart_id)
  → ai_html: Warenkorb mit 2x Vanille vegan, 7,00€
  → agent_message: "2x Vanille vegan im Becher für 7,00€. Noch einen Wunsch?"

User: "Nein, das reicht. Bestellen."
  → Agent (LLM): render_checkout(cart_id)
  → ai_html: Zusammenfassung + "Bestellen"-Button (mit tx_key)
  → agent_message: "Alles klar! 7,00€. Zum Bestellen klicke auf den Button."

User klickt "Bestellen" (data-action="create_order", data-tx-key="abc123")
  → Frontend sendet user_action
  → Agent (LLM): create_order(cart_id, "abc123")
  → Agent (LLM): render_confirmation(order_id)
  → ai_html: Bestellbestätigung
  → agent_message: "Bestellung ORD-42 ist eingegangen! 7,00€. Dein Eis kommt."


System-Prompt (Kern)

Du bist ein Eisverkäufer. Du hilfst Kunden, Eis zu bestellen.

Regeln:
- Sei freundlich, kurz, hilfreich.
- Zu Beginn: rufe render_product_list auf, um die Karte zu zeigen.
- Bei "Vanille" oder "Schoko" ohne Spezifikation: frag nach vegan/normal.
- Frag nach Becher oder Waffel.
- Nach jeder Warenkorb-Änderung: rufe render_cart auf.
- Vor der Bestellung: rufe render_checkout auf und warte auf den Klick.
- NIEMALS selbstständig create_order aufrufen. Nur nach user_action "create_order".
- Bei Unklarheiten: frag nach, statt zu raten.


Dateien & Deployment

/var/www/shop/           ← Caddy static files
  index.html             ← Frontend (Chat + <ai>-Bereich)
  shop.js                ← WebSocket-Client + Event-Delegation
  shop.css               ← Dark-Theme, Eis-Design

/var/shop-agent/         ← Go-Agent
  main.go                ← Server + LLM-Loop + Session-Management
  mcp_client.go          ← MCP-Client (SSE)
  tools.go               ← Tool-Registry (leitet an MCP-Server weiter)

/var/shop-mcp/           ← MCP-Server
  main.go                ← MCP-Server (SSE/HTTP)
  db.go                  ← SQLite-Queries
  templates.go           ← HTML-Templates
  products.sqlite        ← Produktdaten

/etc/caddy/conf.d/shop.marcokittel.de  ← Caddy-Konfig


Offene Fragen

1. LLM-Provider: DeepSeek, OpenRouter, oder lokal mit llama.cpp?
2. TTS: Server-seitig (Edge TTS) oder Client-seitig (Web Speech API)?
3. Produktkatalog: Echte Eis-Produkte oder Demo-Daten?
