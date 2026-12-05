const routes = {
  "post-gif": "/api/v1/post",
  "picker-start": "/api/v1/picker/start",
  "picker-refresh": "/api/v1/picker/refresh",
  "picker-search": "/api/v1/picker/search",
  "picker-tap": "/api/v1/picker/tap",
  "picker-scroll": "/api/v1/picker/scroll",
  "picker-post": "/api/v1/picker/post",
  "picker-cancel": "/api/v1/picker/cancel"
};

chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
  const route = Object.hasOwn(routes, message?.type) ? routes[message.type] : undefined;
  if (!route) return;

  chrome.storage.local.get(["bridgeUrl", "apiKey"], async (settings) => {
    const bridgeUrl = (settings.bridgeUrl || "http://127.0.0.1:8765").replace(/\/+$/, "");
    if (!settings.apiKey) {
      sendResponse({ ok: false, error: "Set the bridge API key in the extension options." });
      return;
    }

    try {
      const response = await fetch(`${bridgeUrl}${route}`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-API-Key": settings.apiKey
        },
        body: JSON.stringify(message.payload || {})
      });
      const result = await response.json();
      if (!response.ok) {
        sendResponse({
          ok: false,
          error: result.error || `Bridge returned HTTP ${response.status}.`,
          code: result.code
        });
        return;
      }
      sendResponse({ ok: true, result });
    } catch (error) {
      sendResponse({ ok: false, error: `Cannot reach the local bridge: ${error.message}` });
    }
  });
  return true;
});
