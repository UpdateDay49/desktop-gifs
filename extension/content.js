(() => {
  const BUTTON_ID = "yt-desktop-gif-button";
  const STYLE_ID = "yt-desktop-gif-style";
  const MODAL_ID = "yt-desktop-gif-modal";

  function currentVideoId() {
    const url = new URL(location.href);
    const queryVideoId = url.searchParams.get("v");
    if (queryVideoId) return queryVideoId;
    return url.pathname.match(/^\/(?:shorts|live|embed)\/([A-Za-z0-9_-]{11})(?:\/|$)/)?.[1] || null;
  }

  function addStyle() {
    if (document.getElementById(STYLE_ID)) return;
    const style = document.createElement("style");
    style.id = STYLE_ID;
    style.textContent = `
      #${BUTTON_ID} {
        margin-left: 8px; padding: 8px 14px; border: 0; border-radius: 18px;
        background: #065fd4; color: white; font: 500 14px Roboto, Arial, sans-serif;
        cursor: pointer; white-space: nowrap;
      }
      #${BUTTON_ID}[data-placement="comment"] { margin-left: 0; margin-right: 8px; }
      #${BUTTON_ID}:disabled { opacity: .65; cursor: wait; }
      #${BUTTON_ID}[data-state="success"] { background: #188038; }
      #${BUTTON_ID}[data-state="error"] { background: #b3261e; }
      #${MODAL_ID} {
        position: fixed; inset: 0; z-index: 2147483647; display: grid;
        place-items: center; padding: 20px; box-sizing: border-box;
        background: rgba(0, 0, 0, .72); color: #f1f1f1;
        font: 14px Roboto, Arial, sans-serif;
      }
      #${MODAL_ID} * { box-sizing: border-box; }
      #${MODAL_ID} .ytgif-panel {
        width: min(900px, 96vw); max-height: 94vh; display: flex; flex-direction: column;
        gap: 12px; padding: 18px; border-radius: 14px; background: #202124;
        box-shadow: 0 12px 48px rgba(0, 0, 0, .5);
      }
      #${MODAL_ID} .ytgif-header, #${MODAL_ID} .ytgif-row {
        display: flex; align-items: center; gap: 10px;
      }
      #${MODAL_ID} .ytgif-header { justify-content: space-between; }
      #${MODAL_ID} h2 { margin: 0; font-size: 19px; font-weight: 600; }
      #${MODAL_ID} button, #${MODAL_ID} input {
        min-height: 38px; border: 1px solid #5f6368; border-radius: 8px;
        font: inherit;
      }
      #${MODAL_ID} button {
        padding: 7px 12px; background: #303134; color: #f1f1f1; cursor: pointer;
      }
      #${MODAL_ID} button:hover:not(:disabled) { background: #424448; }
      #${MODAL_ID} button:disabled { opacity: .55; cursor: not-allowed; }
      #${MODAL_ID} .ytgif-primary { background: #065fd4; border-color: #065fd4; }
      #${MODAL_ID} .ytgif-primary:hover:not(:disabled) { background: #0b57c5; }
      #${MODAL_ID} input {
        flex: 1; min-width: 0; padding: 8px 10px; background: #121212; color: #f1f1f1;
      }
      #${MODAL_ID} .ytgif-status { min-height: 20px; margin: 0; color: #c4c7c5; }
      #${MODAL_ID} .ytgif-screen-wrap {
        min-height: 160px; max-height: 61vh; overflow: auto; display: grid;
        place-items: center; border: 1px solid #5f6368; border-radius: 10px;
        background: #111;
      }
      #${MODAL_ID} .ytgif-screen {
        display: block; max-width: 100%; max-height: 61vh; object-fit: contain;
        cursor: crosshair;
      }
      #${MODAL_ID} .ytgif-screen[hidden] { display: none; }
      #${MODAL_ID} .ytgif-comment { display: flex; align-items: center; gap: 10px; }
      #${MODAL_ID} .ytgif-comment label { white-space: nowrap; }
      #${MODAL_ID} .ytgif-footer {
        display: flex; justify-content: space-between; align-items: center; gap: 12px;
        color: #bdc1c6; font-size: 12px;
      }
      #${MODAL_ID} .ytgif-actions { display: flex; gap: 8px; }
      @media (max-width: 600px) {
        #${MODAL_ID} { padding: 6px; }
        #${MODAL_ID} .ytgif-panel { width: 100%; max-height: 98vh; padding: 12px; }
        #${MODAL_ID} .ytgif-comment { align-items: stretch; flex-direction: column; }
      }
    `;
    document.documentElement.append(style);
  }

  function setButtonStatus(button, label, state = "") {
    button.textContent = label;
    button.dataset.state = state;
  }

  function sendBridge(type, payload = {}) {
    return chrome.runtime.sendMessage({ type, payload }).then((response) => {
      if (!response?.ok) {
        const error = new Error(response?.error || "The local bridge did not respond.");
        error.code = response?.code;
        throw error;
      }
      return response.result;
    });
  }

  function openPicker(button) {
    const videoId = currentVideoId();
    if (!videoId) {
      setButtonStatus(button, "Open a video first", "error");
      window.setTimeout(() => setButtonStatus(button, "GIF"), 4000);
      return;
    }
    if (document.getElementById(MODAL_ID)) return;

    addStyle();
    const modal = document.createElement("div");
    modal.id = MODAL_ID;
    modal.innerHTML = `
      <section class="ytgif-panel" role="dialog" aria-modal="true" aria-labelledby="ytgif-title">
        <header class="ytgif-header">
          <h2 id="ytgif-title">YouTube GIF picker</h2>
          <button type="button" data-action="close" aria-label="Close picker">Close</button>
        </header>
        <form class="ytgif-row" data-action="search">
          <input type="search" name="query" placeholder="Search Tenor" aria-label="Search Tenor GIFs" maxlength="200">
          <button class="ytgif-primary" type="submit">Search</button>
        </form>
        <p class="ytgif-status" role="status" aria-live="polite">Opening the Android GIF picker…</p>
        <div class="ytgif-screen-wrap">
          <img class="ytgif-screen" alt="Mirrored Android YouTube GIF picker" hidden>
        </div>
        <div class="ytgif-row">
          <button type="button" data-action="refresh">Refresh screen</button>
          <button type="button" data-action="scroll">More GIFs</button>
        </div>
        <div class="ytgif-comment">
          <label for="ytgif-comment-text">Comment text</label>
          <input id="ytgif-comment-text" type="text" maxlength="2000" placeholder="Optional text">
        </div>
        <footer class="ytgif-footer">
          <span>GIF results are shown from YouTube’s Android Tenor picker.</span>
          <span class="ytgif-actions">
            <button type="button" data-action="cancel">Cancel</button>
            <button class="ytgif-primary" type="button" data-action="post" disabled>Post GIF</button>
          </span>
        </footer>
      </section>
    `;
    document.body.append(modal);

    const status = modal.querySelector(".ytgif-status");
    const image = modal.querySelector(".ytgif-screen");
    const queryInput = modal.querySelector('input[name="query"]');
    const commentInput = modal.querySelector("#ytgif-comment-text");
    const postButton = modal.querySelector('[data-action="post"]');
    const controls = [...modal.querySelectorAll("button, input")];
    const state = { sessionId: "", width: 0, height: 0, busy: false, completed: false, closed: false };

    function setBusy(busy) {
      state.busy = busy;
      controls.forEach((control) => {
        if (control.dataset.action !== "close" && control.dataset.action !== "cancel") {
          control.disabled = busy || (control === postButton && image.dataset.selectionReady !== "true");
        }
      });
      image.style.pointerEvents = busy || image.dataset.selectionReady === "true" ? "none" : "auto";
    }

    function renderSnapshot(snapshot) {
      state.sessionId = snapshot.sessionId;
      state.width = snapshot.width;
      state.height = snapshot.height;
      image.hidden = false;
      image.src = `data:image/png;base64,${snapshot.image}`;
      image.dataset.selectionReady = String(snapshot.selectionReady);
      image.alt = `Android YouTube GIF picker, ${snapshot.width} by ${snapshot.height}`;
      image.style.pointerEvents = snapshot.selectionReady ? "none" : "auto";
      image.style.cursor = snapshot.selectionReady ? "default" : "crosshair";
      postButton.disabled = state.busy || !snapshot.selectionReady;
      status.textContent = snapshot.selectionReady
        ? "GIF selected. Add optional comment text, then post."
        : "Tap a GIF in the mirrored Android picker. Search and scrolling are available above.";
    }

    async function runAction(action, payload = {}) {
      if (!state.sessionId && action !== "picker-start") return;
      setBusy(true);
      status.textContent = action === "picker-start" ? "Opening Android YouTube…" : "Updating Android picker…";
      try {
        const result = await sendBridge(action, {
          ...payload,
          ...(state.sessionId ? { sessionId: state.sessionId } : {})
        });
        if (state.closed) {
          if (action === "picker-start" && result?.sessionId) {
            sendBridge("picker-cancel", { sessionId: result.sessionId }).catch((error) => {
              console.warn("Could not close the Android GIF picker:", error);
            });
          }
          return result;
        }
        if (result?.image) renderSnapshot(result);
        return result;
      } catch (error) {
        status.textContent = error.code === "no_gif_access"
          ? "GIF comments are not enabled for the active YouTube account."
          : error.message;
        if (error.code === "picker_expired") {
          state.sessionId = "";
          image.removeAttribute("src");
        }
        throw error;
      } finally {
        setBusy(false);
        if (image.dataset.selectionReady === "true") postButton.disabled = false;
      }
    }

    function closePicker(cancelSession = true) {
      state.closed = true;
      document.removeEventListener("keydown", handleKeyDown);
      if (cancelSession && state.sessionId && !state.completed) {
        sendBridge("picker-cancel", { sessionId: state.sessionId }).catch((error) => {
          console.warn("Could not close the Android GIF picker:", error);
        });
      }
      modal.remove();
      if (!state.completed) setButtonStatus(button, "GIF");
    }

    function handleKeyDown(event) {
      if (event.key === "Escape") closePicker();
    }

    modal.querySelector('[data-action="close"]').addEventListener("click", () => closePicker());
    modal.querySelector('[data-action="cancel"]').addEventListener("click", () => closePicker());
    modal.addEventListener("click", (event) => {
      if (event.target === modal) closePicker();
    });
    document.addEventListener("keydown", handleKeyDown);

    modal.querySelector('[data-action="search"]').addEventListener("submit", (event) => {
      event.preventDefault();
      const query = queryInput.value.trim();
      if (!query) {
        status.textContent = "Enter a search term.";
        return;
      }
      runAction("picker-search", { query }).catch(() => {});
    });
    modal.querySelector('[data-action="refresh"]').addEventListener("click", () => {
      runAction("picker-refresh").catch(() => {});
    });
    modal.querySelector('[data-action="scroll"]').addEventListener("click", () => {
      runAction("picker-scroll").catch(() => {});
    });
    image.addEventListener("click", (event) => {
      if (!state.sessionId || state.busy || !state.width || !state.height) return;
      const rect = image.getBoundingClientRect();
      if (!rect.width || !rect.height) return;
      const x = Math.min(state.width - 1, Math.max(0,
        Math.floor((event.clientX - rect.left) * state.width / rect.width)));
      const y = Math.min(state.height - 1, Math.max(0,
        Math.floor((event.clientY - rect.top) * state.height / rect.height)));
      runAction("picker-tap", { x, y }).catch(() => {});
    });
    postButton.addEventListener("click", async () => {
      if (postButton.disabled) return;
      setBusy(true);
      status.textContent = "Posting GIF comment…";
      try {
        await sendBridge("picker-post", {
          sessionId: state.sessionId,
          commentText: commentInput.value
        });
        state.completed = true;
        setButtonStatus(button, "Posted!", "success");
        status.textContent = "GIF comment posted.";
        window.setTimeout(() => setButtonStatus(button, "GIF"), 5000);
        window.setTimeout(() => closePicker(false), 1200);
      } catch (error) {
        status.textContent = error.message;
      } finally {
        setBusy(false);
      }
    });

    button.disabled = true;
    setButtonStatus(button, "Opening…");
    runAction("picker-start", { videoId })
      .then(() => { setButtonStatus(button, "GIF"); })
      .catch(() => {
        setButtonStatus(button, "GIF unavailable", "error");
        window.setTimeout(() => setButtonStatus(button, "GIF"), 5000);
      })
      .finally(() => { button.disabled = false; });
  }

  function findCommentButtonTarget() {
    const buttons = document.querySelector(
      "ytd-commentbox #buttons, ytd-comment-simplebox-renderer #buttons"
    );
    const submit = buttons?.querySelector("#submit-button") || document.querySelector(
      "ytd-commentbox #submit-button, ytd-comment-simplebox-renderer #submit-button"
    );
    if (!buttons && !submit) return null;
    const target = buttons || submit.parentElement;
    const cancel = target.querySelector("#cancel-button");
    const before = cancel?.parentElement === target ? cancel :
      submit?.parentElement === target ? submit : null;
    return { target, before };
  }

  function installButton() {
    const commentTarget = findCommentButtonTarget();
    const target = commentTarget || {
      target: document.querySelector("#top-level-buttons-computed"),
      before: null
    };
    if (!target.target) return;

    addStyle();
    let button = document.getElementById(BUTTON_ID);
    if (!button) {
      button = document.createElement("button");
      button.id = BUTTON_ID;
      button.type = "button";
      button.textContent = "GIF";
      button.addEventListener("click", () => openPicker(button));
    }

    button.dataset.placement = commentTarget ? "comment" : "actions";
    if (button.parentElement === target.target) return;
    target.target.insertBefore(button, target.before);
  }

  const observer = new MutationObserver(installButton);
  observer.observe(document.documentElement, { childList: true, subtree: true });
  installButton();
})();
