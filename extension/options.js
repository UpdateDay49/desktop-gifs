const bridgeUrl = document.querySelector("#bridgeUrl");
const apiKey = document.querySelector("#apiKey");
const status = document.querySelector("#status");

chrome.storage.local.get(["bridgeUrl", "apiKey"], (settings) => {
  if (settings.bridgeUrl) bridgeUrl.value = settings.bridgeUrl;
  if (settings.apiKey) apiKey.value = settings.apiKey;
});

document.querySelector("#save").addEventListener("click", () => {
  const url = bridgeUrl.value.trim().replace(/\/+$/, "");
  if (!/^http:\/\/(127\.0\.0\.1|localhost)(:\d+)?$/.test(url)) {
    status.textContent = "Use a loopback URL such as http://127.0.0.1:8765.";
    return;
  }
  chrome.storage.local.set({ bridgeUrl: url, apiKey: apiKey.value.trim() }, () => {
    status.textContent = "Saved.";
    window.setTimeout(() => { status.textContent = ""; }, 2000);
  });
});
