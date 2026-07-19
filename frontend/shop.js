(function() {
  const clientID = localStorage.getItem("client_id") || (() => {
    const id = crypto.randomUUID();
    localStorage.setItem("client_id", id);
    return id;
  })();

  let ws;
  const messagesEl = document.getElementById("messages");
  const inputEl = document.getElementById("user-input");
  const sendBtn = document.getElementById("send-btn");
  const micBtn = document.getElementById("mic-btn");
  const aiEl = document.querySelector("ai");

  function connect() {
    // ws = new WebSocket("ws://localhost:3334/ws");
    ws = new WebSocket((location.protocol === "https:" ? "wss:" : "ws:") + "//" + location.host + "/ws");

    ws.onopen = () => {
      ws.send(JSON.stringify({ type: "user_message", text: clientID }));
    };

    ws.onmessage = (e) => {
      const msg = JSON.parse(e.data);
      if (msg.type === "agent_message") {
        addChatBubble(msg.text, "agent");
      } else if (msg.type === "ai_html") {
        aiEl.innerHTML = msg.html;
      }
    };

    ws.onclose = () => {
      setTimeout(connect, 2000);
    };
  }

  function addChatBubble(text, role) {
    const div = document.createElement("div");
    div.className = "chat-bubble " + role;
    div.textContent = text;
    messagesEl.appendChild(div);
    messagesEl.scrollTop = messagesEl.scrollHeight;
  }

  function sendMessage(text) {
    if (!text.trim()) return;
    addChatBubble(text, "user");
    ws.send(JSON.stringify({ type: "user_message", text: text }));
    inputEl.value = "";
  }

  sendBtn.addEventListener("click", () => sendMessage(inputEl.value));
  inputEl.addEventListener("keydown", (e) => {
    if (e.key === "Enter") sendMessage(inputEl.value);
  });

  aiEl.addEventListener("click", (e) => {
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

  let recognition = null;
  micBtn.addEventListener("click", () => {
    const SR = window.SpeechRecognition || window.webkitSpeechRecognition;
    if (!SR) {
      alert("Spracheingabe wird von diesem Browser nicht unterstützt. Bitte Chrome oder Edge verwenden.");
      return;
    }

    if (recognition) {
      recognition.stop();
      recognition = null;
      micBtn.classList.remove("active");
      return;
    }

    recognition = new SR();
    recognition.lang = "de-DE";
    recognition.interimResults = false;

    recognition.onresult = (e) => {
      const text = e.results[0][0].transcript;
      inputEl.value = text;
      sendMessage(text);
    };

    recognition.onerror = (e) => {
      console.error("Speech error:", e.error, e.message);
      if (e.error === "not-allowed") {
        alert("Mikrofon-Zugriff verweigert. Bitte in den Browser-Einstellungen erlauben.");
      }
      recognition = null;
      micBtn.classList.remove("active");
    };

    recognition.onend = () => {
      recognition = null;
      micBtn.classList.remove("active");
    };

    recognition.start();
    micBtn.classList.add("active");
  });

  connect();
})();
