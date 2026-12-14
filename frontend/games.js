// A game's accounts: each one is the game with its own login (a separate
// browser profile, in its own process). An open account shows inside this
// window, under its tab; it can also go out to a window of its own.
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var COLORS = ["#2f8fd8", "#8b5cf6", "#d9822b", "#2aa876"];
  var st = {
    active: {}, // game id -> account on screen
    editing: 0,
    removing: 0,
    closing: {},
    inside: [],
    noEmbed: false, // the window cannot hold games (test page): they open outside
    last: "",
    fastUntil: 0
  };

  function name(c) { return I.slotName(I.S, c); }
  function mono(c, i) {
    var n = c.name ? c.name[0].toUpperCase() : String(i + 1);
    return '<span class="mono" style="background:' + COLORS[i % COLORS.length] + '">' + esc(n) + "</span>";
  }
  function slots(S) { return (S.deck || []).filter(function (c) { return c.game === I.game; }); }
  function card(S, id) { return (S.deck || []).filter(function (c) { return c.id === id; })[0]; }
  function isInside(id) { return st.inside.indexOf(id) >= 0; }
  function outside(c) { return st.noEmbed || c.float; }

  function activeOf(S) {
    var list = slots(S), want = st.active[I.game] || Number(localStorage.getItem("itl.slot." + I.game) || 0);
    if (list.some(function (c) { return c.id === want; })) return want;
    return list.length ? list[0].id : 0;
  }
  function select(id) {
    st.active[I.game] = id;
    localStorage.setItem("itl.slot." + I.game, String(id));
    st.editing = 0;
    st.removing = 0;
    I.$("games").__html = "";
    render(I.S);
    layout(true);
  }

  function tabs(S, active) {
    var list = slots(S);
    return list.map(function (c, i) {
      var on = c.id === active, open = c.open && !st.closing[c.id];
      return '<button class="gtab' + (on ? " on" : "") + (open ? " open" : "") + '" data-gslot="' + c.id + '">' + mono(c, i) +
        '<span class="gname ellip">' + esc(name(c)) + "</span>" +
        (open ? '<span class="dot live"></span>' + (c.muted ? '<span class="gmute" title="' + esc(t("games.muted")) + '">' + I.icon("mute") + "</span>" : "") +
          (c.mb ? '<span class="gmb">' + I.num(c.mb) + " MB</span>" : "") : "") + "</button>";
    }).join("") + (list.length < 4 ? '<button class="gtab add" data-slot-add="1">' + I.icon("plus") + '<span class="gname">' + esc(t("gm.newAcct")) + "</span></button>" : "");
  }

  function tools(c) {
    if (!c || !c.open || st.closing[c.id]) return "";
    return '<button class="btn small' + (c.muted ? " on" : "") + '" data-mute="' + c.id + '">' +
      I.icon(c.muted ? "mute" : "sound") + esc(t(c.muted ? "games.unmute" : "games.mute")) + "</button>" + (outside(c)
      ? (st.noEmbed ? "" : '<button class="btn small" data-dock="' + c.id + '">' + I.icon("dock") + esc(t("games.dock")) + "</button>")
      : '<button class="btn small" data-pop="' + c.id + '">' + I.icon("pop") + esc(t("games.pop")) + "</button>") +
      '<button class="btn small" data-close="' + c.id + '">' + I.icon("x") + esc(t("games.close")) + "</button>";
  }

  function body(S, g, c, i) {
    if (!c) {
      return '<div class="gpanel card center"><div class="gtitle">' + esc(t("gm.noAccounts")) + '</div><div class="actions center">' +
        '<button class="btn primary" data-slot-add="1">' + I.icon("plus") + esc(t("gm.newAcct")) + "</button></div></div>";
    }
    if (st.editing === c.id) {
      var remove = st.removing === c.id
        ? '<p>' + esc(t("gm.acctRemoveAsk", { name: name(c) })) + '</p><div class="actions"><button class="btn ghost" data-slot-remove-no="1">' +
          esc(t("gm.cancel")) + '</button><button class="btn solid-danger" data-slot-remove-yes="' + c.id + '">' + esc(t("gm.removeYes")) + "</button></div>"
        : '<button class="btn danger" data-slot-remove="' + c.id + '">' + esc(t("gm.acctRemove")) + "</button>";
      return '<div class="gpanel card"><div class="head">' + mono(c, i) + '<div class="grow"><div class="name">' + esc(name(c)) + "</div></div></div>" +
        '<label class="field"><span>' + esc(t("gm.acctName")) + '</span><input type="text" maxlength="24" id="gName" placeholder="' +
        esc(t("games.acct", { n: i + 1 })) + '" value="' + esc(c.name || "") + '"></label>' +
        '<div class="danger-zone">' + remove + "</div>" +
        '<div class="actions end"><button class="btn ghost" data-edit-cancel="1">' + esc(t("games.cancel")) + "</button>" +
        '<button class="btn primary" data-edit-save="' + c.id + '">' + esc(t("games.save")) + "</button></div></div>";
    }
    if (!c.open) {
      return '<div class="gpanel card center">' + mono(c, i).replace('class="mono"', 'class="mono big"') +
        '<div class="gtitle">' + esc(name(c)) + '</div><div class="muted">' + esc(g.name) + " · " + esc(I.gamePage.host(g.url)) + "</div>" +
        '<div class="actions center"><button class="btn primary" data-play="' + c.id + '">' + I.icon("play") + esc(t("games.play")) + "</button>" +
        '<button class="btn" data-edit="' + c.id + '">' + I.icon("edit") + esc(t("games.edit")) + "</button></div>" +
        '<p class="muted small">' + esc(t("games.foot")) + "</p></div>";
    }
    if (st.closing[c.id]) {
      return '<div class="gpanel center"><span class="spin"></span><div class="muted">' + esc(t("games.closing")) + "</div></div>";
    }
    if (outside(c)) {
      return '<div class="gpanel card center">' + I.icon("pop") + '<div class="gtitle">' + esc(t("games.outside")) + "</div>" +
        '<div class="actions center"><button class="btn primary" data-show="' + c.id + '">' + I.icon("window") + esc(t("games.show")) + "</button>" +
        (st.noEmbed ? "" : '<button class="btn" data-dock="' + c.id + '">' + I.icon("dock") + esc(t("games.dock")) + "</button>") + "</div></div>";
    }
    return isInside(c.id) ? "" : '<div class="gpanel center"><span class="spin"></span><div class="muted">' + esc(t("games.loading")) + "</div></div>";
  }

  function render(S) {
    var el = I.$("games");
    // An account stays "closing" until the program says it is gone, so it
    // does not come back into the window meanwhile.
    (S.deck || []).forEach(function (c) { if (!c.open) delete st.closing[c.id]; });
    if (st.editing && el.querySelector("#gName")) return;
    var g = I.curGame(S);
    if (!g) return;
    var active = activeOf(S), list = slots(S);
    var i = list.map(function (c) { return c.id; }).indexOf(active);
    var c = card(S, active);
    var html = '<div class="gbar"><div class="gtabs">' + tabs(S, active) + '</div><div class="gtools">' + tools(c) + "</div></div>" +
      '<div class="ghost-area" id="gameHost">' + body(S, g, c, i) + "</div>";
    I.setHTML(el, html);
    layout(false);
  }

  // layout tells the window which accounts (of every game) stay inside and
  // where the one on screen goes. It only talks when something changed.
  function layout(focus) {
    var S = I.S;
    if (!S || st.noEmbed) return;
    var cards = {}, float = [];
    (S.deck || []).forEach(function (c) {
      if (!c.open || st.closing[c.id]) return;
      if (c.float) float.push(c.id); else cards[c.id] = c.title;
    });
    var active = activeOf(S);
    var shown = I.view === "games" && st.editing !== active && !I.modalOpen();
    var hostEl = I.$("gameHost");
    var r = hostEl && shown ? hostEl.getBoundingClientRect() : { left: 0, top: 0, width: 0, height: 0 };
    var req = { cards: cards, float: float, active: shown ? active : 0, focus: !!focus,
      x: r.left, y: r.top, w: r.width, h: r.height, dpr: window.devicePixelRatio || 1 };
    var key = JSON.stringify(req);
    var missing = Object.keys(cards).some(function (id) { return !isInside(Number(id)); });
    if (key === st.last && !missing && !focus) return;
    st.last = key;
    fetch("/ui/layout", { method: "POST", headers: { "Content-Type": "application/json" }, body: key })
      .then(function (res) {
        if (res.status === 404) { st.noEmbed = true; I.$("games").__html = ""; render(I.S); return null; }
        return res.json();
      })
      .then(function (j) {
        if (!j) return;
        var was = st.inside.join(",");
        st.inside = j.inside || [];
        if (st.inside.join(",") !== was && I.view === "games") { I.$("games").__html = ""; render(I.S); }
      })
      .catch(function () {});
  }
  I.gameLayout = layout;

  // While accounts are starting, look for their windows often.
  function fast() {
    st.fastUntil = Date.now() + 12000;
    var tick = function () {
      if (Date.now() > st.fastUntil) return;
      st.last = "";
      layout(false);
      setTimeout(tick, 400);
    };
    tick();
  }
  I.gameStarted = function () { setTimeout(I.refresh, 500); fast(); };
  // gameStopping hides a game's accounts at once while they close.
  I.gameStopping = function (gameID) {
    (I.S.deck || []).forEach(function (c) { if (c.game === gameID && c.open) st.closing[c.id] = true; });
    layout(false);
    I.$("games").__html = "";
    render(I.S);
  };
  // A window over the page (add or edit a game) hides the game below it.
  var modalWas = false;
  setInterval(function () {
    var open = I.modalOpen();
    if (open !== modalWas) { modalWas = open; layout(false); }
  }, 200);

  var lastRect = "";
  function onResize() {
    var h = I.$("gameHost");
    if (!h || I.view !== "games") return;
    var r = h.getBoundingClientRect(), k = [r.left, r.top, r.width, r.height].join(",");
    if (k !== lastRect) { lastRect = k; layout(false); }
  }
  window.addEventListener("resize", onResize);
  if (window.ResizeObserver) new ResizeObserver(onResize).observe(document.body);

  function setFloat(c, float) {
    c.float = float; // shown at once
    I.$("games").__html = "";
    render(I.S);
    I.api("POST", "/api/slot/float", { id: c.id, float: float }).then(I.refresh, I.refresh);
    if (!float) fast();
  }

  function click(b, a) {
    var id, c;
    if ((id = a("data-slot-go"))) {
      c = card(I.S, Number(id));
      if (c && c.game !== I.game) { I.game = c.game; localStorage.setItem("itl.game", c.game); }
      if (I.view !== "games") I.go("games");
      select(Number(id));
      return true;
    }
    if ((id = a("data-gslot"))) { select(Number(id)); return true; }
    if (a("data-slot-add")) {
      I.busy(b, I.api("POST", "/api/game/slot", { id: I.game })).then(function (r) {
        return I.refresh().then(function () { select(r.id); });
      });
      return true;
    }
    if ((id = a("data-play"))) {
      c = card(I.S, Number(id));
      I.busy(b, I.api("POST", "/api/deck/open", { id: Number(id), float: !!(st.noEmbed || (c && c.float)) }))
        .then(function () { setTimeout(I.refresh, 500); fast(); });
      return true;
    }
    if ((id = a("data-show"))) { I.busy(b, I.api("POST", "/api/deck/open", { id: Number(id), float: true })); return true; }
    if ((id = a("data-pop")) && (c = card(I.S, Number(id)))) { setFloat(c, true); return true; }
    if ((id = a("data-dock")) && (c = card(I.S, Number(id)))) { setFloat(c, false); return true; }
    if ((id = a("data-close"))) {
      id = Number(id);
      st.closing[id] = true;
      layout(false); // out of the window first (hidden at once), then asked to close
      I.$("games").__html = "";
      render(I.S);
      var stop = function () { delete st.closing[id]; I.$("games").__html = ""; I.refresh(); };
      I.api("POST", "/api/deck/close", { id: id }).then(function () {
        var tries = 0;
        var wait = function () {
          I.refresh();
          var x = card(I.S, id);
          if (!x || !x.open || ++tries > 30) { stop(); return; }
          setTimeout(wait, 500);
        };
        setTimeout(wait, 300);
      }, stop);
      return true;
    }
    if ((id = a("data-mute")) && (c = card(I.S, Number(id)))) {
      c.muted = !c.muted; // shown at once; the game follows within a second
      I.$("games").__html = "";
      render(I.S);
      I.api("POST", "/api/deck/mute", { id: c.id, muted: c.muted }).then(I.refresh, function () { c.muted = !c.muted; I.refresh(); });
      return true;
    }
    if ((id = a("data-edit"))) {
      st.editing = Number(id);
      st.removing = 0;
      I.$("games").__html = "";
      render(I.S);
      var f = I.$("gName"); if (f) f.focus();
      return true;
    }
    if (a("data-edit-cancel")) { st.editing = 0; st.removing = 0; I.$("games").__html = ""; render(I.S); return true; }
    if ((id = a("data-edit-save"))) {
      I.busy(b, I.api("POST", "/api/slot/name", { id: Number(id), name: I.$("gName").value })).then(function () {
        st.editing = 0; I.$("games").__html = ""; I.refresh();
      });
      return true;
    }
    if ((id = a("data-slot-remove"))) { st.removing = Number(id); redrawEdit(); return true; }
    if (a("data-slot-remove-no")) { st.removing = 0; redrawEdit(); return true; }
    if ((id = a("data-slot-remove-yes"))) {
      st.closing[Number(id)] = true;
      layout(false);
      I.busy(b, I.api("POST", "/api/slot/remove", { id: Number(id) })).then(function () {
        st.editing = 0; st.removing = 0; I.$("games").__html = ""; I.refresh();
      });
      return true;
    }
    return false;
  }

  // redrawEdit redraws the edit panel without losing what was typed.
  function redrawEdit() {
    var v = I.$("gName") ? I.$("gName").value : "";
    var el = I.$("games"), g = I.curGame(I.S), active = activeOf(I.S), list = slots(I.S);
    var i = list.map(function (c) { return c.id; }).indexOf(active);
    var host = I.$("gameHost");
    if (host && g) host.innerHTML = body(I.S, g, card(I.S, active), i);
    el.__html = "";
    if (I.$("gName")) I.$("gName").value = v;
  }

  I.views.games = { render: render, click: click };
})();
