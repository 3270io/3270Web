// Session tabs.
//
// A business user routinely keeps three to six host sessions open — one for
// the application they work in, one for a lookup, one for TSO — and until now
// a browser could hold exactly one. Every desktop emulator is tabbed.
//
// Switching a tab reloads the page rather than swapping the screen in place.
// That is deliberate: a session owns not just the screen but the OIA, the
// recording and chaos state, the SSE stream and the Copilot conversation, and
// a full reload is the one way to guarantee none of the outgoing session's
// state is left pointing at the incoming one. Sessions stay live on the
// server across the reload, so nothing is lost by it.
(function () {
  "use strict";

  var bar = null;
  var list = null;
  var sessions = [];
  var maxSessions = 6;
  // Whether this account picks its host from the selection screen. Told by the
  // server, because the rule is the server's — see selectionScreenApplies.
  var sessionManager = false;
  var busy = false;

  function notify(message, type, options) {
    if (window.ThreeSeventyWeb && typeof window.ThreeSeventyWeb.notify === "function") {
      window.ThreeSeventyWeb.notify(message, type, options);
    }
  }

  function post(url, params) {
    var body = new URLSearchParams(params || {});
    return fetch(url, {
      method: "POST",
      headers: {
        "Content-Type": "application/x-www-form-urlencoded;charset=UTF-8",
        Accept: "application/json"
      },
      credentials: "same-origin",
      body: body.toString()
    }).then(function (response) {
      return response
        .json()
        .catch(function () {
          return {};
        })
        .then(function (payload) {
          if (!response.ok) {
            throw new Error(payload.error || "request failed");
          }
          return payload;
        });
    });
  }

  var CLOSE_ICON = '<svg viewBox="0 0 16 16" aria-hidden="true" focusable="false"><path d="M4 4l8 8M12 4l-8 8"/></svg>';
  var drawn = "";
  var renaming = false;

  function stateOf(s) {
    return s.dropped ? "disconnected" : s.activity || "";
  }

  // The bar is drawn even for a single session. It is the only place the UI
  // says "sessions are a thing you can have more than one of", and it cannot
  // say that from behind a hidden attribute that only lifts once you already
  // have two.
  function render() {
    if (!bar || !list) {
      return;
    }
    bar.hidden = false;
    renderNewButton();
    watchMenuTabs();

    // Redrawing replaces the buttons, so it waits for a name being typed and
    // is skipped when nothing has changed.
    var next = JSON.stringify(sessions);
    if (renaming || next === drawn) {
      return;
    }
    drawn = next;

    var focused = list.contains(document.activeElement) ? document.activeElement : null;
    var focusedTab = focused && focused.closest("[data-session-id]");
    var focusedId = focusedTab ? focusedTab.getAttribute("data-session-id") : "";
    var focusedClose = !!focused && focused.classList.contains("session-tab-close");

    list.innerHTML = "";
    sessions.forEach(function (s, i) {
      var name = s.label || s.target || "Session";
      var state = stateOf(s);
      var tab = document.createElement("li");
      tab.className = "session-tab" + (s.active ? " is-active" : "");
      tab.setAttribute("data-session-id", s.id);

      var button = document.createElement("button");
      button.type = "button";
      button.className = "session-tab-label";
      if (state) {
        var mark = document.createElement("span");
        mark.className = "session-tab-state";
        mark.setAttribute("data-state", state);
        mark.setAttribute("aria-hidden", "true");
        button.appendChild(mark);
      }
      var text = document.createElement("span");
      text.className = "session-tab-name";
      text.textContent = name;
      button.appendChild(text);
      if (state) {
        var spoken = document.createElement("span");
        spoken.className = "visually-hidden";
        spoken.textContent = ", " + state;
        button.appendChild(spoken);
      }
      if (s.active) {
        button.setAttribute("aria-current", "true");
      }
      var hint = [name];
      if (s.target && s.target !== name) {
        hint.push(s.target);
      }
      if (state) {
        hint.push(state.charAt(0).toUpperCase() + state.slice(1));
      }
      if (i < 9) {
        button.setAttribute("aria-keyshortcuts", "Alt+" + (i + 1));
        hint.push(s.active ? "Double-click or F2 to rename" : "Alt+" + (i + 1) + " to switch");
      }
      button.title = hint.join("\n");
      tab.appendChild(button);

      // No × on a lone tab. Closing the only session is disconnecting, and
      // Disconnect is already sitting in the Session menu saying so.
      if (sessions.length > 1) {
        var close = document.createElement("button");
        close.type = "button";
        close.className = "session-tab-close";
        close.innerHTML = CLOSE_ICON;
        close.setAttribute("aria-label", "Close session " + name);
        close.title = "Close " + name + (s.active ? " (Alt+W)" : "");
        tab.appendChild(close);
      }
      list.appendChild(tab);

      if (s.id === focusedId) {
        (focusedClose ? tab.lastChild : button).focus({ preventScroll: true });
      }
    });
    revealActive();
  }

  // Keeps the current tab in view. The list is scrolled rather than the tab
  // asked to scroll itself, which would take the page along with it.
  function revealActive() {
    var tab = list.querySelector(".session-tab.is-active");
    if (tab) {
      var listBox = list.getBoundingClientRect();
      var box = tab.getBoundingClientRect();
      if (box.left < listBox.left) {
        list.scrollLeft -= listBox.left - box.left;
      } else if (box.right > listBox.right) {
        list.scrollLeft += box.right - listBox.right;
      }
    }
    markOverflow();
  }

  // Which ends of the list have more tabs past them, for the fade.
  function markOverflow() {
    var room = list.scrollWidth - list.clientWidth;
    list.toggleAttribute("data-more-before", list.scrollLeft > 1);
    list.toggleAttribute("data-more-after", list.scrollLeft < room - 1);
  }

  function find(id) {
    return sessions.filter(function (s) {
      return s.id === id;
    })[0];
  }

  function tabFor(id) {
    return list ? list.querySelector('[data-session-id="' + CSS.escape(id) + '"]') : null;
  }

  // Switching is a page load, so the tab that was asked for says so until it
  // arrives.
  function setPending(id, pending) {
    var tab = tabFor(id);
    if (tab) {
      tab.classList.toggle("is-pending", pending);
      tab.setAttribute("aria-busy", pending ? "true" : "false");
    }
  }

  // A roster pushed over the screen stream. A tab that has gone without being
  // closed here — reaped, or closed elsewhere — is worth a word.
  function update(next) {
    if (busy || !Array.isArray(next)) {
      return;
    }
    sessions.forEach(function (s) {
      var gone = !next.some(function (n) {
        return n.id === s.id;
      });
      if (gone && !s.active) {
        notify("The session “" + (s.label || s.target) + "” has ended.", "info");
      }
    });
    sessions = next;
    render();
  }

  // ask puts a question in the Disconnect dialog, with Cancel focused.
  function ask(options) {
    var dialog = window.ThreeSeventyWeb && window.ThreeSeventyWeb.askBeforeEnding;
    if (dialog) {
      dialog(options);
    } else if (window.confirm(options.text)) {
      options.onConfirm();
    }
  }

  // What is typed into the screen stays in the page until Enter or a PF key
  // sends it, so leaving the page leaves it behind.
  function hasUnsentInput() {
    var fields = document.querySelectorAll(
      ".screen-container form.renderer-form input[data-x], .screen-container textarea.unformatted"
    );
    for (var i = 0; i < fields.length; i++) {
      if (fields[i].value !== fields[i].defaultValue) {
        return true;
      }
    }
    return false;
  }

  function leaving(title, confirm, go) {
    if (!hasUnsentInput()) {
      go();
      return;
    }
    ask({
      title: title,
      text: "What you typed on this screen has not been sent, and will be lost.",
      confirm: confirm,
      onConfirm: go
    });
  }

  // A tab on the selection screen is named for the menu, and stops being one
  // the moment its operator chooses a system — at which point the tab is
  // showing a mainframe under a label that says "Session manager".
  //
  // Nothing announces the change: the terminal submits without navigating and
  // paints the new screen itself, so the tab bar would carry the wrong name
  // until something else reloaded the page. Asking again while any tab is
  // still on a menu costs a small JSON request every couple of seconds, for
  // the few seconds somebody spends choosing, and stops on its own the moment
  // none of them is.
  var menuWatch = null;

  function watchMenuTabs() {
    var onMenu = false;
    for (var i = 0; i < sessions.length; i++) {
      if (sessions[i].menu) {
        onMenu = true;
        break;
      }
    }
    if (!onMenu) {
      if (menuWatch) {
        window.clearInterval(menuWatch);
        menuWatch = null;
      }
      return;
    }
    if (menuWatch) {
      return;
    }
    menuWatch = window.setInterval(function () {
      load().catch(function () {
        /* The bar is stale, not broken; the next tick tries again. */
      });
    }, 2000);
  }

  // Only the hint moves here — the button's visible words stay put, so its
  // accessible name does not change under a screen reader between one call
  // and the next.
  function renderNewButton() {
    var trigger = document.querySelector("[data-session-new]");
    if (!trigger) {
      return;
    }
    var full = sessions.length >= maxSessions;
    // Not `disabled`: a disabled button cannot be focused, hovered or asked
    // why. Pressing it says.
    trigger.setAttribute("aria-disabled", full ? "true" : "false");
    var hint = full ? fullMessage() : "Open another host session (Alt+N)";
    if (trigger._tippy) {
      trigger._tippy.setContent(hint);
    } else {
      trigger.setAttribute("title", hint);
    }
  }

  function fullMessage() {
    return "All " + maxSessions + " sessions are open. Close one to open another.";
  }

  function load() {
    return fetch("/sessions", {
      headers: { Accept: "application/json", "Cache-Control": "no-cache" },
      credentials: "same-origin"
    })
      .then(function (response) {
        if (!response.ok) {
          throw new Error("sessions unavailable");
        }
        return response.json();
      })
      .then(function (payload) {
        sessions = payload && Array.isArray(payload.sessions) ? payload.sessions : [];
        if (payload && typeof payload.max === "number") {
          maxSessions = payload.max;
        }
        sessionManager = !!(payload && payload.sessionManager);
        render();
        return sessions;
      });
  }

  function switchTo(id) {
    if (busy) {
      return;
    }
    leaving("Switch session?", "Switch and lose it", function () {
      busy = true;
      setPending(id, true);
      post("/sessions/switch", { id: id }).then(
        function () {
          window.location.href = "/screen";
        },
        function (err) {
          busy = false;
          setPending(id, false);
          notify((err && err.message) || "Could not switch session.", "error");
          load();
        }
      );
    });
  }

  // Closing a tab hangs up on a live host, the same as Disconnect, so it asks
  // the same way.
  function closeSession(id, label) {
    if (busy) {
      return;
    }
    var s = find(id) || { label: label };
    var name = s.label || s.target || label;
    var text = "This ends the session with the host.";
    if (s.activity === "recording") {
      text += " Its recording is discarded unless you have saved it.";
    } else if (s.activity === "exploring") {
      text += " The exploration running in it stops.";
    }
    ask({
      title: "Close “" + name + "”?",
      text: s.dropped ? "The host has already disconnected." : text,
      confirm: "Close session",
      onConfirm: function () {
        endSession(id, name, !!s.active);
      }
    });
  }

  function endSession(id, name, active) {
    if (busy) {
      return;
    }
    busy = true;
    setPending(id, true);
    post("/sessions/close", { id: id }).then(
      function (payload) {
        // Another tab: this one is untouched, so the page stays as it is.
        if (!active && payload && Array.isArray(payload.sessions)) {
          busy = false;
          sessions = payload.sessions;
          render();
          notify("Closed “" + name + "”.", "info");
          return;
        }
        if (payload && payload.remaining > 0) {
          window.location.href = "/screen";
          return;
        }
        // That was the last one; there is no terminal left to show. Marked as
        // a disconnect so the landing page asks where to go next instead of
        // dialling the one host this account is assigned — see HomeHandler.
        window.location.href = "/?disconnected=1";
      },
      function (err) {
        busy = false;
        setPending(id, false);
        notify((err && err.message) || "Could not close “" + name + "”.", "error");
        load();
      }
    );
  }

  // rename swaps the tab's label for a text box. Enter or leaving it saves,
  // Escape does not, and an empty name puts the automatic one back.
  function rename(id) {
    var tab = tabFor(id);
    var button = tab && tab.querySelector(".session-tab-label");
    var s = find(id);
    if (!button || !s || renaming || busy) {
      return;
    }
    renaming = true;
    var input = document.createElement("input");
    input.type = "text";
    input.className = "session-tab-rename";
    input.maxLength = 40;
    input.value = s.label || "";
    input.setAttribute("aria-label", "Session name");
    button.hidden = true;
    tab.insertBefore(input, button);
    input.focus();
    input.select();

    var finished = false;
    function finish(save, refocus) {
      if (finished) {
        return;
      }
      finished = true;
      var name = input.value.trim();
      input.remove();
      button.hidden = false;
      renaming = false;
      if (refocus) {
        button.focus();
      }
      if (!save || name === s.label) {
        render();
        return;
      }
      post("/sessions/rename", { id: id, name: name }).then(
        function (payload) {
          sessions = payload.sessions || sessions;
          render();
        },
        function (err) {
          notify((err && err.message) || "Could not rename the session.", "error");
          load();
        }
      );
    }
    input.addEventListener("keydown", function (event) {
      event.stopPropagation();
      if (event.key === "Enter" || event.key === "Escape") {
        event.preventDefault();
        finish(event.key === "Enter", true);
      }
    });
    input.addEventListener("blur", function () {
      finish(true, false);
    });
  }

  function renameActive() {
    var current = activeSession();
    if (current) {
      rename(current.id);
    }
  }

  function connect(params, label) {
    leaving("Open another session?", "Open and lose it", function () {
      startConnecting(params, label);
    });
  }

  function startConnecting(params, label) {
    busy = true;
    notify("Connecting to " + label + "…", "info", { duration: 2000 });
    post("/sessions/new", params).then(
      function () {
        window.location.href = "/screen";
      },
      function (err) {
        busy = false;
        notify((err && err.message) || "Could not open a session to " + label + ".", "error");
        load();
      }
    );
  }

  // openNew asks where to connect rather than assuming the current host —
  // opening a second window onto the same host is a real use case, but so is
  // opening a different one, and silently defaulting would hide the second.
  //
  // It always asks in the picker, which offers the connection profiles, the
  // bundled sample apps and a box to type an address into. It used to fall
  // through to a window.prompt whenever there were no profiles yet, which is
  // the state a fresh instance is in: the one thing that instance can connect
  // to is a sample app, and a sample app's address — "sampleapp:<id>" on a
  // port that is not 3270 — is not something the prompt could tell anybody.
  // A prompt is also silently refused inside a sandboxed frame, so an
  // embedded terminal had no second session at all.
  //
  // The picker is the "Open a connection" dialog. The Session menu's item of
  // that name asks for it outright (dialogOnly), because a menu item labelled
  // for a dialog that sometimes opens a selection screen instead is not what
  // it says; "+ New session" and Alt+N leave the choice of chooser to the rule
  // below.
  function openNew(dialogOnly) {
    if (busy) {
      return;
    }
    if (sessions.length >= maxSessions) {
      notify(fullMessage(), "info");
      return;
    }
    // Where the selection screen is what this account meets at sign-in, it is
    // what another session should be too. Offering our own picker instead
    // would be a second host list beside the one the instance built — branded,
    // audience-filtered, and the only one an operator here has been taught.
    if (sessionManager && dialogOnly !== true) {
      connect({ menu: "1" }, "the session manager");
      return;
    }
    var picker = window.ThreeSeventyWeb && window.ThreeSeventyWeb.connectionProfiles;
    if (picker && typeof picker.pick === "function") {
      picker.pick(function (choice) {
        // A profile is named, and the name is what the server wants: it
        // carries TLS, LU, model and code page. A sample app or a typed
        // address is a target and nothing more.
        if (choice && choice.name) {
          connect({ profile: choice.name }, choice.label || choice.name);
          return;
        }
        if (choice && choice.target) {
          connect({ hostname: choice.target }, choice.label || choice.target);
        }
      });
      return;
    }
    promptForHost();
  }

  function promptForHost() {
    var suggestion = "";
    for (var i = 0; i < sessions.length; i++) {
      if (sessions[i].active) {
        suggestion = sessions[i].target || "";
        break;
      }
    }
    var hostname = window.prompt("Open a session to which host?", suggestion);
    if (hostname === null) {
      return;
    }
    hostname = hostname.trim();
    if (!hostname) {
      return;
    }
    connect({ hostname: hostname }, hostname);
  }

  function activeSession() {
    for (var i = 0; i < sessions.length; i++) {
      if (sessions[i].active) {
        return sessions[i];
      }
    }
    return null;
  }

  // closeActive exists for the command palette, which has no tab to click.
  function closeActive() {
    var current = activeSession();
    if (current) {
      closeSession(current.id, current.label || current.target);
    }
  }

  // A keystroke aimed at a text box is typing, not a shortcut — but "is this
  // a text box" cannot be answered by the tag alone here. The 3270 screen is
  // built out of <input> elements: every unprotected field on it is one, so a
  // plain tag test suppresses these chords in the one place an operator
  // actually presses them, which is with the terminal focused.
  //
  // So the terminal is explicitly not typing for this purpose. Alt is not how
  // characters are entered into a 3270 field — the only Alt chords the host
  // gets are Alt+F1..F3 for the PA keys, and those are function keys. An
  // ordinary text box anywhere else on the page — the AI chat composer, a
  // settings field, the find box — is left alone.
  function isTypingTarget(target) {
    if (!target || !target.tagName) {
      return false;
    }
    var tag = target.tagName.toLowerCase();
    var editable = tag === "input" || tag === "textarea" || tag === "select" || !!target.isContentEditable;
    if (!editable) {
      return false;
    }
    if (typeof target.closest === "function" && target.closest(".terminal-shell")) {
      return false;
    }
    return true;
  }

  // Alt+N / Alt+W / Alt+1…9 / Alt+PageUp and PageDown, the tabbed-emulator convention. Alt rather than
  // Ctrl because Ctrl+N, Ctrl+W and Ctrl+T belong to the browser and cannot
  // reliably be taken back, and because Alt is already the terminal's own
  // modifier here — Alt+F1..F3 are the PA keys, and those are function keys,
  // so no chord below collides with one.
  //
  // A user who has remapped the same chord to a host action in the keymap
  // editor wins: their binding is explicit and this one is a default.
  function claimedByKeymap(event) {
    var keymap = window.ThreeSeventyWeb && window.ThreeSeventyWeb.keymap;
    return !!(keymap && typeof keymap.resolve === "function" && keymap.resolve(event));
  }

  function onShortcut(event) {
    if (!event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) {
      return;
    }
    if (isTypingTarget(event.target) || claimedByKeymap(event)) {
      return;
    }
    // A question on screen is answered before another is asked.
    if (document.querySelector("[data-disconnect-modal]:not([hidden])")) {
      return;
    }

    var key = event.key || "";
    var handled = false;

    if (key === "n" || key === "N") {
      handled = true;
      openNew();
    } else if (key === "w" || key === "W") {
      // Only when there is something to fall back to. Alt+W on a lone
      // session would be a disconnect wearing a close button's clothes.
      if (sessions.length > 1) {
        handled = true;
        closeActive();
      }
    } else if (key === "PageDown" || key === "PageUp") {
      if (sessions.length > 1) {
        handled = true;
        var at = sessions.indexOf(activeSession());
        var step = key === "PageDown" ? 1 : sessions.length - 1;
        switchTo(sessions[(at + step) % sessions.length].id);
      }
    } else if (key >= "1" && key <= "9") {
      var index = Number(key) - 1;
      if (index < sessions.length) {
        handled = true;
        if (!sessions[index].active) {
          switchTo(sessions[index].id);
        }
      }
    }

    if (handled) {
      event.preventDefault();
      event.stopPropagation();
    }
  }

  document.addEventListener("DOMContentLoaded", function () {
    bar = document.querySelector("[data-session-tabs]");
    if (!bar) {
      return;
    }
    list = bar.querySelector("[data-session-tab-list]") || bar;

    var trigger = document.querySelector("[data-session-new]");
    if (trigger) {
      trigger.addEventListener("click", function () {
        openNew();
      });
    }

    // On the list rather than on each tab, so the tabs the server drew work
    // before the roster arrives.
    list.addEventListener("click", function (event) {
      var tab = event.target.closest("[data-session-id]");
      if (!tab) {
        return;
      }
      var id = tab.getAttribute("data-session-id");
      if (event.target.closest(".session-tab-close")) {
        closeSession(id, tab.querySelector(".session-tab-name").textContent);
      } else if (event.target.closest(".session-tab-label") && !tab.classList.contains("is-active")) {
        switchTo(id);
      }
    });
    list.addEventListener("auxclick", function (event) {
      var tab = event.target.closest("[data-session-id]");
      if (event.button === 1 && tab && sessions.length > 1) {
        event.preventDefault();
        closeSession(tab.getAttribute("data-session-id"));
      }
    });
    list.addEventListener("dblclick", function (event) {
      var tab = event.target.closest(".session-tab.is-active");
      if (tab && event.target.closest(".session-tab-label")) {
        rename(tab.getAttribute("data-session-id"));
      }
    });
    list.addEventListener("keydown", function (event) {
      var tab = event.target.closest("[data-session-id]");
      if (event.key === "F2" && tab && event.target.closest(".session-tab-label")) {
        event.preventDefault();
        event.stopPropagation();
        rename(tab.getAttribute("data-session-id"));
      }
    });
    list.addEventListener("scroll", markOverflow, { passive: true });
    window.addEventListener("resize", revealActive);
    revealActive();

    // Capture phase, ahead of the terminal's own key handling — the same
    // way focus mode claims Alt+Enter.
    document.addEventListener("keydown", onShortcut, true);

    load().catch(function () {
      /* The terminal still works without a tab bar; no need to shout. */
    });
  });

  window.ThreeSeventyWeb = window.ThreeSeventyWeb || {};
  window.ThreeSeventyWeb.sessionTabs = {
    reload: load,
    update: update,
    renameActive: renameActive,
    open: openNew,
    // The "Open a connection" dialog itself, whatever chooser the account
    // would be given for "+ New session".
    openDialog: function () {
      openNew(true);
    },
    switchTo: switchTo,
    close: closeSession,
    closeActive: closeActive,
    list: function () {
      return sessions.slice();
    }
  };
})();
