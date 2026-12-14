// Activity: what happened while nobody was looking (chests, lives that
// started, bonuses bought, accounts that need to sign in again).
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var st = { filter: "all" };
  var GROUP = { live: "lives", chest: "chests", bonus: "bonus", reward: "bonus", login: "accounts", account: "accounts", update: "accounts" };
  var ICON = { live: "tv", chest: "chest", bonus: "gift", reward: "gift", login: "lock", account: "user", update: "download" };
  var FILTERS = ["all", "lives", "chests", "bonus", "accounts"];

  function time(at) {
    var d = new Date(at * 1000);
    return (d.getHours() < 10 ? "0" : "") + d.getHours() + ":" + (d.getMinutes() < 10 ? "0" : "") + d.getMinutes();
  }

  function text(e) {
    switch (e.kind) {
      case "live": return [t("act.live", { ch: e.channel }), e.platform === "kick" ? "Kick" : "Twitch"];
      case "chest":
        var parts = Object.keys(e.parts || {}).sort(function (x, y) { return e.parts[y] - e.parts[x]; })
          .map(function (k) { return k + " ×" + e.parts[k]; });
        return [t(e.n === 1 ? "act.chest1" : "act.chest", { n: I.num(e.n) }), parts.slice(0, 4).join(", ")];
      case "bonus": return [t("act.bonus", { acct: e.account }), t("act.bonusDetail", { kind: t("bonus." + e.detail), h: e.n })];
      case "reward": return [t("act.reward", { acct: e.account }), e.detail + " ×" + e.n];
      case "login": return [t("act.login", { acct: e.account }), e.platform === "kick" ? "Kick" : "Twitch"];
      case "account": return [t("act.account", { acct: e.account }), e.platform === "kick" ? "Kick" : "Twitch"];
      case "update": return [t("act.update", { v: e.detail }), ""];
    }
    return [e.kind, ""];
  }

  // eventRow is one line of the list (also used on Home).
  I.eventRow = function (e) {
    var tx = text(e);
    var cls = e.kind === "login" ? " warn" : e.kind === "chest" || e.kind === "bonus" || e.kind === "reward" ? " good" : "";
    return '<div class="ev' + cls + '"><span class="when">' + time(e.at) + "</span>" + I.icon(ICON[e.kind] || "info") +
      '<span class="what ellip"><b>' + esc(tx[0]) + "</b>" + (tx[1] ? '<span class="muted"> ' + esc(tx[1]) + "</span>" : "") + "</span></div>";
  };

  // unread counts the events newer than the last visit to this page.
  I.unread = function (S) {
    var seen = Number(localStorage.getItem("itl.seen") || 0);
    return ((S.stats || {}).activity || []).filter(function (e) { return e.at > seen; }).length;
  };

  function dayLabel(at) {
    var d = new Date(at * 1000), now = new Date();
    var key = function (x) { return x.getFullYear() + "-" + x.getMonth() + "-" + x.getDate(); };
    if (key(d) === key(now)) return t("act.today");
    var y = new Date(now.getTime() - 864e5);
    if (key(d) === key(y)) return t("act.yesterday");
    return d.toLocaleDateString(I.lang === "en" ? "en-US" : I.lang === "es" ? "es-ES" : "pt-BR", { day: "numeric", month: "long" });
  }

  function render(S, shown) {
    var all = (S.stats || {}).activity || [];
    if (shown && all.length) localStorage.setItem("itl.seen", String(all[0].at));
    var n = {};
    all.forEach(function (e) { var g = GROUP[e.kind]; n[g] = (n[g] || 0) + 1; });
    var list = all.filter(function (e) { return st.filter === "all" || GROUP[e.kind] === st.filter; });
    var html = '<p class="sub">' + esc(t("act.intro")) + '</p><div class="fchips">' + FILTERS.map(function (f) {
      var c = f === "all" ? all.length : n[f] || 0;
      return '<button class="fchip' + (st.filter === f ? " on" : "") + '" data-filter="' + f + '">' + esc(t("act.f." + f)) +
        (c ? '<span class="n">' + c + "</span>" : "") + "</button>";
    }).join("") + "</div>";
    if (!list.length) {
      html += '<div class="card muted">' + esc(t("act.empty")) + "</div>";
    } else {
      var last = "";
      html += '<div class="feed-wrap">';
      list.forEach(function (e) {
        var d = dayLabel(e.at);
        if (d !== last) { html += (last ? "</div>" : "") + '<div class="day">' + esc(d) + '</div><div class="card feed">'; last = d; }
        html += I.eventRow(e);
      });
      html += "</div></div>";
    }
    I.setHTML(I.$("activity"), html);
  }

  function click(b, a) {
    if (a("data-filter")) { st.filter = a("data-filter"); render(I.S, true); return true; }
    return false;
  }

  I.views.activity = { render: render, click: click };
})();
