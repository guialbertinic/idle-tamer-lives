// Games: up to 4 slots, each one the game with its own login (a separate
// browser profile, in its own process). An open game shows inside this
// window, under its tab; it can also go out to a window of its own.
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var COLORS = ["#2f8fd8", "#8b5cf6", "#d9822b", "#2aa876"];
  var st = {
    active: Number(localStorage.getItem("itl.slot") || 1),
    editing: 0,
    float: readFloat(),
    closing: {},
    inside: [],
    noEmbed: false, // the window cannot hold games (test page): they open outside
    last: "",
    fastUntil: 0
  };

  function readFloat() {
    try { return JSON.parse(localStorage.getItem("itl.float") || "{}") || {}; } catch (e) { return {}; }
  }
  function saveFloat() { localStorage.setItem("itl.float", JSON.stringify(st.float)); }

  function host(u) {
    try { return new URL(u).host.replace(/^www\./, ""); } catch (e) { return u || ""; }
  }
  function isGame(u) { return host(u) === "play.idletamer.com"; }
  function site(raw) {
    raw = (raw || "").trim();
    if (!raw) return "";
    if (raw.indexOf("://") < 0) raw = "https://" + raw;
    try { var u = new URL(raw); return u.protocol === "https:" && u.host ? u.href : null; } catch (e) { return null; }
  }
  function game(c) { return isGame(c.url) ? "Idle Tamer" : host(c.url); }
  // name is what the slot is called: the name given, or "Account N".
  function name(c) { return c.name || t("games.acct", { n: c.id }); }
  function mono(c, i) {
    var n = c.name ? c.name[0].toUpperCase() : String(c.id);
    return '<span class="mono" style="background:' + COLORS[i % COLORS.length] + '">' + esc(n) + "</span>";
  }
  function card(S, id) { return (S.deck || []).filter(function (c) { return c.id === id; })[0]; }
  function isInside(id) { return st.inside.indexOf(id) >= 0; }

  // I.gameMenu lists the open games under "Games" in the side menu.
  I.gameMenu = function (S) {
    return (S.deck || []).map(function (c, i) {
      if (!c.open) return "";
      return '<button class="sub-item" data-slot-go="' + c.id + '">' + mono(c, i) + '<span class="grow ellip">' + esc(name(c)) +
        '</span><span class="muted">' + (c.mb ? I.num(c.mb) + " MB" : "") + "</span></button>";
    }).join("");
  };

  function tabs(S) {
    return (S.deck || []).map(function (c, i) {
      var on = c.id === st.active, open = c.open && !st.closing[c.id];
      return '<button class="gtab' + (on ? " on" : "") + (open ? " open" : "") + '" data-gslot="' + c.id + '">' + mono(c, i) +
        '<span class="gname ellip">' + esc(name(c)) + "</span>" +
        (open ? '<span class="dot live"></span>' + (c.muted ? '<span class="gmute" title="' + esc(t("games.muted")) + '">' + I.icon("mute") + "</span>" : "") +
          (c.mb ? '<span class="gmb">' + I.num(c.mb) + " MB</span>" : "") : "") + "</button>";
    }).join("");
  }

  function tools(c) {
    if (!c || !c.open || st.closing[c.id]) return "";
    var out = st.float[c.id] || st.noEmbed;
    return '<button class="btn small' + (c.muted ? " on" : "") + '" data-mute="' + c.id + '">' +
      I.icon(c.muted ? "mute" : "sound") + esc(t(c.muted ? "games.unmute" : "games.mute")) + "</button>" + (out
      ? (st.noEmbed ? "" : '<button class="btn small" data-dock="' + c.id + '">' + I.icon("dock") + esc(t("games.dock")) + "</button>")
      : '<button class="btn small" data-pop="' + c.id + '">' + I.icon("pop") + esc(t("games.pop")) + "</button>") +
      '<button class="btn small" data-close="' + c.id + '">' + I.icon("x") + esc(t("games.close")) + "</button>";
  }

  function body(S, c, i) {
    if (!c) return "";
    if (st.editing === c.id) {
      return '<div class="gpanel card"><div class="head">' + mono(c, i) + '<div class="grow"><div class="name">' +
        esc(t("games.slot", { n: c.id })) + "</div></div></div>" +
        '<label class="field"><span>' + esc(t("games.name")) + '</span><input type="text" maxlength="24" id="gName" value="' + esc(c.name || "") + '"></label>' +
        '<label class="field"><span>' + esc(t("games.site")) + '</span><input type="text" maxlength="300" id="gSite" placeholder="' +
        esc(t("games.siteHint")) + '" value="' + esc(isGame(c.url) ? "" : c.url) + '"></label>' +
        '<div class="actions end"><button class="btn ghost" data-edit-cancel="1">' + esc(t("games.cancel")) + "</button>" +
        '<button class="btn primary" data-edit-save="' + c.id + '">' + esc(t("games.save")) + "</button></div></div>";
    }
    if (!c.open) {
      return '<div class="gpanel card center">' + mono(c, i).replace('class="mono"', 'class="mono big"') +
        '<div class="gtitle">' + esc(game(c)) + '</div><div class="muted">' + esc(name(c)) + " · " + esc(host(c.url)) + "</div>" +
        '<div class="actions center"><button class="btn primary" data-play="' + c.id + '">' + I.icon("play") + esc(t("games.play")) + "</button>" +
        '<button class="btn" data-edit="' + c.id + '">' + I.icon("edit") + esc(t("games.edit")) + "</button></div>" +
        '<p class="muted small">' + esc(t("games.foot")) + "</p></div>";
    }
    if (st.closing[c.id]) {
      return '<div class="gpanel center"><span class="spin"></span><div class="muted">' + esc(t("games.closing")) + "</div></div>";
    }
    if (st.float[c.id] || st.noEmbed) {
      return '<div class="gpanel card center">' + I.icon("pop") + '<div class="gtitle">' + esc(t("games.outside")) + "</div>" +
        '<div class="actions center"><button class="btn primary" data-show="' + c.id + '">' + I.icon("window") + esc(t("games.show")) + "</button>" +
        (st.noEmbed ? "" : '<button class="btn" data-dock="' + c.id + '">' + I.icon("dock") + esc(t("games.dock")) + "</button>") + "</div></div>";
    }
    return isInside(c.id) ? "" : '<div class="gpanel center"><span class="spin"></span><div class="muted">' + esc(t("games.loading")) + "</div></div>";
  }

  function render(S) {
    var el = I.$("games");
    // A game stays "closing" until the program says it is gone, so it does
    // not come back into the window meanwhile.
    (S.deck || []).forEach(function (c) { if (!c.open) delete st.closing[c.id]; });
    if (st.editing && el.querySelector("#gName")) return;
    if (!card(S, st.active) && S.deck && S.deck.length) st.active = S.deck[0].id;
    var i = (S.deck || []).map(function (c) { return c.id; }).indexOf(st.active);
    var c = card(S, st.active);
    var html = '<div class="gbar"><div class="gtabs">' + tabs(S) + '</div><div class="gtools">' + tools(c) + "</div></div>" +
      '<div class="ghost-area" id="gameHost">' + body(S, c, i) + "</div>";
    I.setHTML(el, html);
    layout(false);
  }

  // layout tells the window which games stay inside and where the one on
  // screen goes. It only talks when something changed.
  var lastRect = "";
  function layout(focus) {
    var S = I.S;
    if (!S || st.noEmbed) return;
    var cards = {}, float = [];
    (S.deck || []).forEach(function (c) {
      if (!c.open || st.closing[c.id]) return;
      if (st.float[c.id]) float.push(c.id); else cards[c.id] = c.title;
    });
    var shown = I.view === "games" && st.editing !== st.active;
    var hostEl = I.$("gameHost");
    var r = hostEl && shown ? hostEl.getBoundingClientRect() : { left: 0, top: 0, width: 0, height: 0 };
    var req = { cards: cards, float: float, active: shown ? st.active : 0, focus: !!focus,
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

  // While a game is starting, look for its window often.
  function fast() {
    st.fastUntil = Date.now() + 12000;
    var tick = function () {
      if (Date.now() > st.fastUntil) return;
      st.last = "";
      layout(false);
      setTimeout(tick, 400);
    };
    setTimeout(tick, 400);
  }

  window.addEventListener("resize", function () { layout(false); });
  if (window.ResizeObserver) {
    new ResizeObserver(function () { layout(false); }).observe(document.documentElement);
  }

  function select(id) {
    st.active = id;
    st.editing = 0;
    localStorage.setItem("itl.slot", String(id));
    I.$("games").__html = "";
    render(I.S);
    layout(true);
  }

  function click(b, a) {
    var id;
    if ((id = a("data-gslot") || a("data-slot-go"))) { if (I.view !== "games") I.go("games"); select(Number(id)); return true; }
    if ((id = a("data-play"))) {
      id = Number(id);
      I.busy(b, I.api("POST", "/api/deck/open", { id: id, float: !!(st.noEmbed || st.float[id]) }))
        .then(function () { setTimeout(I.refresh, 500); fast(); });
      return true;
    }
    if ((id = a("data-show"))) { I.busy(b, I.api("POST", "/api/deck/open", { id: Number(id), float: true })); return true; }
    if ((id = a("data-pop"))) { st.float[id] = true; saveFloat(); I.$("games").__html = ""; render(I.S); return true; }
    if ((id = a("data-dock"))) { delete st.float[id]; saveFloat(); I.$("games").__html = ""; render(I.S); fast(); return true; }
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
          var c = card(I.S, id);
          if (!c || !c.open || ++tries > 30) { stop(); return; }
          setTimeout(wait, 500);
        };
        setTimeout(wait, 300);
      }, stop);
      return true;
    }
    if ((id = a("data-mute"))) {
      var c = card(I.S, Number(id));
      if (!c) return true;
      c.muted = !c.muted; // shown at once; the game follows within a second
      I.$("games").__html = "";
      render(I.S);
      I.api("POST", "/api/deck/mute", { id: c.id, muted: c.muted }).then(I.refresh, function () { c.muted = !c.muted; I.refresh(); });
      return true;
    }
    if ((id = a("data-edit"))) {
      st.editing = Number(id);
      I.$("games").__html = "";
      render(I.S);
      var f = I.$("gName"); if (f) f.focus();
      return true;
    }
    if (a("data-edit-cancel")) { st.editing = 0; I.$("games").__html = ""; render(I.S); return true; }
    if ((id = a("data-edit-save"))) {
      var url = site(I.$("gSite").value);
      if (url === null) { I.toast(t("games.badSite")); return true; }
      I.busy(b, I.api("POST", "/api/settings", { card: { id: Number(id), name: I.$("gName").value, url: url } })).then(function () {
        st.editing = 0; I.$("games").__html = ""; I.refresh();
      });
      return true;
    }
    return false;
  }

  I.views.games = { render: render, click: click };
})();
