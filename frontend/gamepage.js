// Games as packages: the list under "My games", the header of a game's
// pages (Accounts, Streamers, Bonus) with Start and Stop, and the windows
// to add, edit and remove a game. Several games can run, but the lives play
// one game's streamers; with one game only, nothing about it is shown.
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var GAME_VIEWS = ["games", "channels", "bonus"];
  var st = { removing: false, addAccounts: 1 };

  I.isGameView = function (v) { return GAME_VIEWS.indexOf(v) >= 0; };

  // slotName is an account's name: the one given, or "Account N" by its
  // place in its game.
  I.slotName = function (S, c) {
    if (c.name) return c.name;
    var n = ((S && S.deck) || []).filter(function (x) { return x.game === c.game; }).map(function (x) { return x.id; }).indexOf(c.id) + 1;
    return t("games.acct", { n: n || 1 });
  };

  function games(S) { return (S && S.games) || []; }
  function line(g) {
    return g.running ? t("gm.lineOn", { o: g.open, s: g.slots.length }) : t("gm.lineOff", { s: g.slots.length });
  }
  // multi: the player has more than one game, so the lives' game is shown.
  I.multiGame = function (S) { return games(S).length > 1; };
  I.liveGame = function (S) { return games(S).filter(function (g) { return g.id === S.liveGame; })[0]; };
  // playHere is the button that moves the lives to a game.
  I.playHere = function (g) {
    return '<button class="btn small" data-game-live="' + esc(g.id) + '">' + I.icon("play") + esc(t("live.playHere")) + "</button>";
  };
  function host(u) {
    try { return new URL(u).host.replace(/^www\./, ""); } catch (e) { return u || ""; }
  }

  // goGame shows a game's page (its accounts unless a view is given).
  I.goGame = function (id, view) {
    I.game = id;
    localStorage.setItem("itl.game", id);
    var g = I.curGame(I.S);
    if (!view) view = I.isGameView(I.view) ? I.view : "games";
    if (view === "bonus" && !(g && g.partner)) view = "games";
    I.go(view);
  };

  // gameMenu lists the games in the side menu, with the open accounts of
  // the game on screen under it.
  I.gameMenu = function (S) {
    var inGame = I.isGameView(I.view), cur = I.curGame(S), multi = I.multiGame(S);
    return games(S).map(function (g) {
      var on = inGame && cur && g.id === cur.id;
      var live = multi && g.id === S.liveGame;
      var html = '<button class="game-item' + (on ? " on" : "") + '" data-game-go="' + esc(g.id) + '">' + I.gameMono(g) +
        '<span class="grow gi-text"><span class="gi-name ellip">' + esc(g.name) + '</span><span class="gi-sub ellip">' +
        esc(g.running ? t("gm.on") : t("gm.off")) + "</span></span>" +
        (live ? '<span class="live-tag">' + esc(t("live.tag")) + "</span>" : "") +
        '<span class="dot' + (g.running ? " live" : "") + '"></span></button>';
      if (on) {
        var subs = (S.deck || []).filter(function (c) { return c.game === g.id && c.open; }).map(function (c) {
          return '<button class="sub-item" data-slot-go="' + c.id + '"><span class="grow ellip">' + esc(I.slotName(S, c)) +
            '</span><span class="muted">' + (c.mb ? I.num(c.mb) + " MB" : "") + "</span></button>";
        }).join("");
        if (subs) html += '<div class="sub-list">' + subs + "</div>";
      }
      return html;
    }).join("") + '<button class="game-item add" data-game-add="1"><span class="mono gmono add">' + I.icon("plus") +
      '</span><span class="grow gi-text"><span class="gi-name">' + esc(t("gm.add")) + "</span></span></button>";
  };

  // renderHead fills the header of the game pages.
  I.renderGameHead = function (S) {
    var el = I.$("gameHead"), g = I.curGame(S);
    if (!g || !I.isGameView(I.view)) { I.setHTML(el, ""); return; }
    var tabs = [["games", "gm.tab.accounts", g.slots.length], ["channels", "gm.tab.streamers", g.count]];
    if (g.partner) tabs.push(["bonus", "gm.tab.bonus", null]);
    var switcher = games(S).map(function (x) {
      return '<button class="fchip' + (x.id === g.id ? " on" : "") + '" data-game-go="' + esc(x.id) + '">' + esc(x.name) + "</button>";
    }).join("") + '<button class="fchip" data-game-add="1">' + I.icon("plus") + esc(t("gm.add")) + "</button>";
    var multi = I.multiGame(S), here = g.id === S.liveGame, lg = I.liveGame(S);
    var html = '<div class="gh-switch fchips">' + switcher + "</div>" +
      '<div class="gh-row"><div class="gh-id">' + I.gameMono(g, "big") + '<div class="grow"><div class="gh-name">' + esc(g.name) +
      (g.partner ? '<span class="tag">' + esc(t("gm.partner")) + "</span>" : "") +
      (multi && here ? '<span class="tag live">' + esc(t("live.here")) + "</span>" : "") + "</div>" +
      '<div class="gh-line"><span class="dot' + (g.running ? " live" : "") + '"></span>' + esc(line(g)) + "</div></div></div>" +
      '<div class="gh-tabs">' + tabs.map(function (x) {
        return '<button class="gh-tab' + (I.view === x[0] ? " on" : "") + '" data-gview="' + x[0] + '">' + esc(t(x[1])) +
          (x[2] != null ? '<span class="n">' + x[2] + "</span>" : "") + "</button>";
      }).join("") + "</div>" +
      '<div class="gh-acts">' + (g.partner ? "" : '<button class="btn small" data-game-edit="' + esc(g.id) + '">' + I.icon("edit") + esc(t("gm.edit")) + "</button>") +
      (g.running
        ? '<button class="btn" data-game-stop="' + esc(g.id) + '">' + I.icon("x") + esc(t("gm.stop")) + "</button>"
        : '<button class="btn primary" data-game-start="' + esc(g.id) + '">' + I.icon("play") + esc(t("gm.start")) + "</button>") +
      "</div></div>" +
      (multi && !here && lg ? '<div class="live-note">' + I.icon("info") + '<span class="grow">' + esc(t("live.elsewhere", { game: lg.name })) +
        "</span>" + I.playHere(g) + "</div>" : "");
    I.setHTML(el, html);
  };

  // ---------- add a game ----------
  function addForm() {
    st.addAccounts = 1;
    I.modal('<div class="modal-head"><h3>' + esc(t("gm.addTitle")) + '</h3><button class="icon-btn" data-modal-close="1">' + I.icon("x") + "</button></div>" +
      '<label class="field"><span>' + esc(t("gm.fName")) + '</span><input type="text" id="mName" maxlength="32" placeholder="' + esc(t("gm.fNameHint")) + '"></label>' +
      '<label class="field"><span>' + esc(t("gm.fSite")) + '</span><input type="text" id="mSite" maxlength="300" placeholder="' + esc(t("gm.fSiteHint")) + '"></label>' +
      '<label class="field"><span>' + esc(t("gm.fStreamers")) + '</span><textarea id="mStreamers" rows="4" placeholder="twitch.tv/…&#10;kick.com/…"></textarea>' +
      '<small class="muted">' + esc(t("gm.fStreamersNote")) + "</small></label>" +
      '<div class="field"><span>' + esc(t("gm.fAccounts")) + '</span><div class="seg" id="mAccts">' + [1, 2, 3, 4].map(function (n) {
        return '<button data-m-accts="' + n + '"' + (n === 1 ? ' class="on"' : "") + ">" + n + "</button>";
      }).join("") + '</div><small class="muted">' + esc(t("gm.fAccountsNote")) + "</small></div>" +
      '<div class="actions end"><button class="btn ghost" data-modal-close="1">' + esc(t("gm.cancel")) + "</button>" +
      '<button class="btn primary" id="mAdd">' + I.icon("play") + esc(t("gm.addStart")) + "</button></div>");
    I.$("mName").focus();
  }

  function siteOK(raw) {
    raw = (raw || "").trim();
    if (!raw) return false;
    if (raw.indexOf("://") < 0) raw = "https://" + raw;
    try { var u = new URL(raw); return u.protocol === "https:" && !!u.host; } catch (e) { return false; }
  }

  function add(btn) {
    var site = I.$("mSite").value;
    if (!siteOK(site)) { I.toast(t("err.badSite")); I.$("mSite").focus(); return; }
    var body = { name: I.$("mName").value, url: site, channels: I.$("mStreamers").value, accounts: st.addAccounts };
    I.busy(btn, I.api("POST", "/api/game/add", body).then(function (r) {
      return I.api("POST", "/api/game/start", { id: r.id }).then(function () { return r.id; });
    })).then(function (id) {
      I.closeModal();
      return I.refresh().then(function () { I.goGame(id, "games"); if (I.gameStarted) I.gameStarted(); });
    });
  }

  // ---------- edit or remove a game ----------
  function editForm(g) {
    st.removing = false;
    I.modal('<div class="modal-head"><h3>' + esc(t("gm.editTitle")) + '</h3><button class="icon-btn" data-modal-close="1">' + I.icon("x") + "</button></div>" +
      '<label class="field"><span>' + esc(t("gm.fName")) + '</span><input type="text" id="mName" maxlength="32" value="' + esc(g.name) + '"></label>' +
      '<label class="field"><span>' + esc(t("gm.fSite")) + '</span><input type="text" id="mSite" maxlength="300" value="' + esc(g.url) + '"></label>' +
      '<div id="mRemove" class="danger-zone"><button class="btn danger" data-m-remove="1">' + esc(t("gm.remove")) + "</button></div>" +
      '<div class="actions end"><button class="btn ghost" data-modal-close="1">' + esc(t("gm.cancel")) + "</button>" +
      '<button class="btn primary" data-m-save="' + esc(g.id) + '">' + esc(t("gm.save")) + "</button></div>");
  }

  // click handles the buttons of the game pages and of the windows above
  // them; it returns true when the click was one of them.
  function click(b, a) {
    var id;
    if (a("data-modal-close")) { I.closeModal(); return true; }
    if (a("data-game-add")) { addForm(); return true; }
    if ((id = a("data-game-go"))) { I.goGame(id); return true; }
    if ((id = a("data-gview"))) { I.go(id); return true; }
    if ((id = a("data-game-start"))) {
      I.busy(b, I.api("POST", "/api/game/start", { id: id })).then(function () { I.refresh(); if (I.gameStarted) I.gameStarted(); });
      return true;
    }
    if ((id = a("data-game-live"))) {
      I.liveExpect = id; // the player's own choice: no "the lives moved" notice
      I.busy(b, I.api("POST", "/api/game/live", { id: id })).then(I.refresh);
      return true;
    }
    if ((id = a("data-game-stop"))) {
      if (I.gameStopping) I.gameStopping(id);
      I.busy(b, I.api("POST", "/api/game/stop", { id: id })).then(I.refresh);
      return true;
    }
    if ((id = a("data-game-edit"))) {
      var g = games(I.S).filter(function (x) { return x.id === id; })[0];
      if (g) editForm(g);
      return true;
    }
    if (a("data-m-accts")) {
      st.addAccounts = Number(a("data-m-accts"));
      document.querySelectorAll("[data-m-accts]").forEach(function (x) { x.classList.toggle("on", x === b); });
      return true;
    }
    if (b.id === "mAdd") { add(b); return true; }
    if ((id = a("data-m-save"))) {
      if (!siteOK(I.$("mSite").value)) { I.toast(t("err.badSite")); return true; }
      I.busy(b, I.api("POST", "/api/game/edit", { id: id, name: I.$("mName").value, url: I.$("mSite").value }))
        .then(function () { I.closeModal(); I.refresh(); });
      return true;
    }
    if (a("data-m-remove")) {
      var cur = I.curGame(I.S);
      I.setHTML(I.$("mRemove"), '<p>' + esc(t("gm.removeAsk", { name: cur ? cur.name : "" })) + '</p><div class="actions">' +
        '<button class="btn ghost" data-m-remove-no="1">' + esc(t("gm.cancel")) + "</button>" +
        '<button class="btn solid-danger" data-m-remove-yes="' + esc(cur ? cur.id : "") + '">' + esc(t("gm.removeYes")) + "</button></div>");
      return true;
    }
    if (a("data-m-remove-no")) {
      I.setHTML(I.$("mRemove"), '<button class="btn danger" data-m-remove="1">' + esc(t("gm.remove")) + "</button>");
      return true;
    }
    if ((id = a("data-m-remove-yes"))) {
      if (I.gameStopping) I.gameStopping(id);
      I.busy(b, I.api("POST", "/api/game/remove", { id: id })).then(function () {
        I.closeModal();
        I.refresh().then(function () { I.goGame("idletamer", "games"); });
      });
      return true;
    }
    return false;
  }

  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Enter" && I.modalOpen() && ev.target.tagName === "INPUT") {
      var p = document.querySelector("#modal .btn.primary");
      if (p) p.click();
    }
  });

  I.gamePage = { click: click, host: host };
})();
