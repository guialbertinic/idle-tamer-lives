// Idle Tamer Lives window. It only shows the background program's state
// and sends it commands through /api (the window process adds the key).
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var current = "home";
  var ORDER = ["home", "activity", "channels", "accounts", "bonus", "games", "settings"];
  I.view = current;

  function guessLang() {
    var n = (navigator.language || "en").toLowerCase();
    return n.indexOf("pt") === 0 ? "pt" : n.indexOf("es") === 0 ? "es" : "en";
  }

  function applyStatic() {
    document.documentElement.lang = I.lang;
    document.querySelectorAll("[data-t]").forEach(function (el) { el.textContent = t(el.getAttribute("data-t")); });
    document.querySelectorAll("[data-ico]").forEach(function (el) {
      if (!el.firstChild) el.outerHTML = I.icon(el.getAttribute("data-ico"));
    });
    I.$("gear").title = t("nav.settings");
    I.$("acctBtn").title = t("nav.accounts");
    I.$("topAdd").title = t("gm.add");
    I.$("pageTitle").textContent = t("nav." + current);
  }

  I.setLang = function (l) {
    if (l === I.lang) return;
    I.lang = l;
    applyStatic();
    ORDER.forEach(function (v) {
      var view = I.views[v];
      if (view.reset) view.reset();
      I.$(v).__html = "";
    });
    I.render();
  };

  // go shows a view (the gear opens Settings, which has no tab).
  I.go = function (v) {
    if (ORDER.indexOf(v) < 0) return;
    current = v;
    I.view = v;
    document.querySelectorAll("#tabs button, .side-nav button, .top .icon-btn").forEach(function (b) {
      b.classList.toggle("on", b.getAttribute("data-view") === v);
    });
    ORDER.forEach(function (id) { I.$(id).classList.toggle("on", id === v); });
    document.body.className = "v-" + v + (I.isGameView(v) ? " gv" : "");
    I.$("pageTitle").textContent = t("nav." + v);
    I.$("main").scrollTop = 0;
    if (I.S) { I.views[v].render(I.S, true); header(I.S); }
    if (I.gameLayout) I.gameLayout(v === "games");
  };

  var lastLive = "";
  function header(S) {
    // With several games, the status says whose streamers the lives play.
    var lg = I.multiGame(S) && I.liveGame(S);
    setStatus(S.status, lg ? t("live.status", { game: lg.name }) + (S.status === "ok" ? "" : " · " + t("status." + S.status))
      : t("status." + S.status));
    if (lastLive && S.liveGame !== lastLive && lg && I.liveExpect !== S.liveGame) I.toast(t("live.moved", { game: lg.name }), true);
    if (S.liveGame !== lastLive) I.liveExpect = "";
    lastLive = S.liveGame;
    var s = S.stats || {};
    I.setHTML(I.$("sideData"), '<div class="side-pts"><span>' + esc(t("home.pointsToday")) + "</span><b>+" +
      esc(I.num((s.twitch || 0) + (s.kick || 0))) + "</b></div>");
    var n = I.unread(S);
    document.querySelectorAll("[data-unread]").forEach(function (el) {
      el.textContent = n > 99 ? "99+" : n ? String(n) : "";
    });
    I.setHTML(I.$("gameMenu"), I.gameMenu(S));
    I.renderGameHead(S);
    var u = S.usage || {}, parts = [];
    if (u.ramMb) {
      parts.push(t("foot.program", { n: I.num(u.programMb) }));
      parts.push(t("foot.pc", { cpu: I.num(Math.round(u.cpu)), used: I.gb(u.ramUsedMb), total: I.gb(u.ramMb) }));
    }
    parts.push(t("foot.net", { n: I.num(Math.round(S.mbToday)) }));
    var lives = 0;
    (S.accounts || []).forEach(function (a) { lives += a.lives.length; });
    parts.push(t("foot.lives", { n: lives }));
    I.setHTML(I.$("footBar"), "<span>" + parts.map(esc).join("</span><span>") + '</span><span class="grow"></span><span>' +
      esc(t("set.version", { v: S.version })) + "</span>");
    var u = S.update || {};
    var bar = I.$("updateBar");
    if (u.version) {
      bar.hidden = false;
      I.setHTML(bar, I.icon("download") + '<span class="grow">' + esc(t("upd.ready", { v: u.version })) + "</span>" +
        '<button class="btn primary small" data-upd-install="1"' + (u.busy ? ' disabled' : "") + ">" + esc(t("upd.install")) + "</button>");
    } else {
      bar.hidden = true;
    }
  }

  function setStatus(cls, text) {
    document.querySelectorAll("[data-status]").forEach(function (el) {
      el.querySelector(".dot").className = "dot " + cls;
      el.querySelector(".status-text").textContent = text;
    });
  }

  I.render = function () {
    var S = I.S;
    if (!S) return;
    header(S);
    ORDER.forEach(function (v) { I.views[v].render(S, v === current); });
  };

  // installUpdate downloads the new version; the program restarts into it
  // and this window reopens by itself.
  I.installUpdate = function (btn) {
    I.busy(btn, I.api("POST", "/api/update/install", {})).catch(function () { I.refresh(); });
  };

  function poll() {
    I.api("GET", "/api/state").then(function (s) {
      I.S = s;
      if (s.lang && s.lang !== I.lang) I.setLang(s.lang);
      I.render();
    }).catch(function () {
      setStatus("", t("status.offline"));
    });
  }

  document.addEventListener("click", function (ev) {
    var b = ev.target.closest("button");
    if (!b || b.disabled) return;
    var a = function (name) { return b.getAttribute(name); };
    if (a("data-view")) { I.go(a("data-view")); return; }
    if (a("data-go")) { I.go(a("data-go")); return; }
    if (a("data-upd-install")) { I.installUpdate(b); return; }
    if (a("data-slot-go")) { I.views.games.click(b, a); return; }
    if (I.gamePage.click(b, a)) return;
    var v = I.views[current];
    if (v && v.click && v.click(b, a)) return;
    // buttons shared by several views (re-login from Home)
    I.views.accounts.click(b, a);
  });

  document.addEventListener("change", function (ev) {
    var v = I.views[current];
    if (v && v.change) v.change(ev.target);
  });

  document.addEventListener("input", function (ev) {
    var v = I.views[current];
    if (v && v.input) v.input(ev.target);
  });

  I.lang = guessLang();
  document.body.className = "v-home";
  applyStatic();
  if (ORDER.indexOf(location.hash.slice(1)) > 0) I.go(location.hash.slice(1));
  poll();
  setInterval(poll, 2000);
})();
