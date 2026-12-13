// Games: up to 4 slots, each opening a game in its own window with its own
// login (separate browser profile).
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var st = { editing: 0 };
  var COLORS = ["#2f8fd8", "#8b5cf6", "#d9822b", "#2aa876"];

  function host(u) {
    try { return new URL(u).host.replace(/^www\./, ""); } catch (e) { return u || ""; }
  }
  function isGame(u) { return host(u) === "play.idletamer.com"; }

  // site checks the address typed for a slot: https only; empty means the
  // Idle Tamer game.
  function site(raw) {
    raw = (raw || "").trim();
    if (!raw) return "";
    if (raw.indexOf("://") < 0) raw = "https://" + raw;
    try { var u = new URL(raw); return u.protocol === "https:" && u.host ? u.href : null; } catch (e) { return null; }
  }

  function name(c) { return c.name || (isGame(c.url) ? "Idle Tamer" : host(c.url)); }

  function slot(c, i) {
    var n = name(c);
    var mono = '<span class="mono" style="background:' + COLORS[i % COLORS.length] + '">' + esc((n[0] || "?").toUpperCase()) + "</span>";
    if (st.editing === c.id) {
      return '<div class="card slot editing"><div class="head">' + mono + '<div class="grow"><div class="name">' +
        esc(t("games.slot", { n: c.id })) + "</div></div></div>" +
        '<label class="field"><span>' + esc(t("games.name")) + '</span><input type="text" maxlength="24" id="gName" value="' + esc(c.name || "") + '"></label>' +
        '<label class="field"><span>' + esc(t("games.site")) + '</span><input type="text" maxlength="300" id="gSite" placeholder="' +
        esc(t("games.siteHint")) + '" value="' + esc(isGame(c.url) ? "" : c.url) + '"></label>' +
        '<div class="actions end"><button class="btn ghost" data-edit-cancel="1">' + esc(t("games.cancel")) + "</button>" +
        '<button class="btn primary" data-edit-save="' + c.id + '">' + esc(t("games.save")) + "</button></div></div>";
    }
    var state = c.open
      ? '<div class="state"><span class="dot live"></span>' + esc(t("games.isOpen")) + "</div>"
      : '<div class="state"><span class="dot"></span>' + esc(t("games.closed")) + "</div>";
    var btns = c.open
      ? '<button class="btn primary" data-show="' + c.id + '">' + I.icon("window") + esc(t("games.show")) + "</button>" +
        '<button class="btn" data-close="' + c.id + '">' + esc(t("games.close")) + "</button>"
      : '<button class="btn primary" data-play="' + c.id + '">' + I.icon("play") + esc(t("games.play")) + "</button>" +
        '<button class="btn" data-edit="' + c.id + '" title="' + esc(t("games.edit")) + '">' + I.icon("edit") + "</button>";
    return '<div class="card slot' + (c.open ? " open" : "") + '"><div class="head">' + mono +
      '<div class="grow"><div class="name ellip">' + esc(n) + '</div><div class="host ellip">' + esc(t("games.slot", { n: c.id })) +
      (isGame(c.url) ? "" : " · " + esc(host(c.url))) + "</div></div></div>" + state + '<div class="btns">' + btns + "</div></div>";
  }

  function render(S) {
    var el = I.$("games");
    if (st.editing && el.querySelector("#gName")) return;
    var html = '<div class="lead narrow-only">' + esc(t("games.title")) + '</div><p class="sub games-head">' + esc(t("games.intro")) + "</p>" +
      '<div class="slots">' + (S.deck || []).map(slot).join("") + "</div>" +
      '<p class="foot-note">' + esc(t("games.foot")) + "</p>";
    I.setHTML(el, html);
  }

  function click(b, a) {
    var id;
    if ((id = a("data-play") || a("data-show"))) {
      I.busy(b, I.api("POST", "/api/deck/open", { id: Number(id) })).then(function () { setTimeout(I.refresh, 600); });
      return true;
    }
    if ((id = a("data-close"))) {
      I.busy(b, I.api("POST", "/api/deck/close", { id: Number(id) })).then(function () { setTimeout(I.refresh, 900); });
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
