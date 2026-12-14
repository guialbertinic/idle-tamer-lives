// A game's streamers: its official list (partner game) and the ones the
// player added, who is watching each one, the points of each account, and
// the history of the points earned.
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var st = { filter: "all", days: 7 };

  function state(c) {
    var watching = c.accts.some(function (a) { return a.watching; });
    if (watching) return ["is-on", t("chs.watching")];
    if (c.live === true) return ["is-live", t("chs.queue")];
    if (c.live === false) return ["", t("ch.offline")];
    return ["", t("ch.unknown")];
  }

  function row(c) {
    var s = state(c);
    var del = c.official ? "" : '<button class="icon-btn small" data-ch-remove="' + esc(c.platform + "/" + c.login) + '" title="' +
      esc(t("gm.removeCh")) + '">' + I.icon("x") + "</button>";
    var chips = c.accts.map(function (a) {
      var pts = a.points != null ? I.num(a.points) : "–";
      return '<span class="acc-chip' + (a.watching ? " on" : "") + '"><span class="dot' + (a.watching ? " live" : "") + '"></span>' +
        esc(a.login) + " <b>" + esc(pts) + "</b>" + (a.today ? '<span class="gain">+' + esc(I.num(a.today)) + "</span>" : "") + "</span>";
    }).join("");
    return '<div class="ch-row ' + s[0] + '">' + I.avatar(c.platform, c.login, c.avatar) +
      '<div class="grow"><div class="ch-name"><a class="ellip" data-open-url="' + esc(c.url) + '">' + esc(c.login) + "</a></div>" +
      '<div class="ch-state ' + s[0] + '">' + esc(s[1]) + (c.today ? " · +" + esc(I.num(c.today)) + " " + esc(t("chs.today")) : "") + "</div>" +
      (chips ? '<div class="chips-row">' + chips + "</div>" : "") + "</div>" + del + "</div>";
  }

  function options(S, g, list) {
    var official = list.filter(function (c) { return c.official; }).length;
    var note = "";
    if (g.partner) {
      note = '<div class="opt official">' + I.icon("check") + "<span>" + esc(t("gm.official", { game: g.name, n: official })) +
        (g.error ? " " + esc(t("gm.officialErr")) : "") + "</span></div>";
    }
    return '<div class="card opts">' + note +
      '<div class="opt grow add-ch"><input type="text" id="cAdd" maxlength="120" placeholder="' + esc(t("chs.addHint")) + '">' +
      '<button class="btn" id="cAddBtn">' + I.icon("plus") + esc(t("chs.add")) + "</button></div></div>" +
      (g.on ? "" : '<div class="notice">' + I.icon("info") + "<div>" + esc(t("gm.offNote")) + "</div></div>");
  }

  function side(S, g, list) {
    var s = S.stats || {};
    var hist = (s.history || []).slice(-st.days);
    var max = Math.max.apply(null, hist.map(function (d) { return d.points; }).concat([1]));
    var total = hist.reduce(function (n, d) { return n + d.points; }, 0);
    var best = hist.reduce(function (b, d) { return d.points > b.points ? d : b; }, { points: 0, day: "" });
    var bars = hist.map(function (d) {
      var h = Math.round(d.points / max * 100);
      return '<div class="bar" title="' + esc(d.day.slice(8) + "/" + d.day.slice(5, 7) + ": " + I.num(d.points)) + '"><i style="height:' + h + '%"></i></div>';
    }).join("");
    var mine = {};
    list.forEach(function (c) { mine[c.platform + ":" + c.login] = true; });
    var top = (s.top || []).filter(function (c) { return mine[c.platform + ":" + c.login]; });
    var topMax = top.length ? top[0].points : 1;
    return '<div class="card panel"><h3>' + esc(t("gm.todayGame")) + '</h3><div class="kv">' +
      '<div><span>' + esc(t("chs.points")) + "</span><b>+" + esc(I.num(g.today || 0)) + "</b></div>" +
      '<div><span>' + esc(t("chs.livesNow")) + "</span><b>" + g.watching + "</b></div>" +
      '<div><span>' + esc(t("ch.live")) + "</span><b>" + g.live + "</b></div>" +
      '<div><span>' + esc(t("gm.tab.streamers")) + "</span><b>" + g.count + "</b></div></div></div>" +
      '<div class="card panel"><div class="panel-head"><h3>' + esc(t("chs.historyAll")) + '</h3><div class="seg small">' +
      [7, 30].map(function (n) { return '<button data-days="' + n + '"' + (st.days === n ? ' class="on"' : "") + ">" + esc(t("chs.days", { n: n })) + "</button>"; }).join("") +
      '</div></div><div class="kv two-col"><div><span>' + esc(t("chs.lastDays", { n: st.days })) + "</span><b>+" + esc(I.num(total)) + "</b></div>" +
      "<div><span>" + esc(t("chs.best")) + "</span><b>" + (best.points ? "+" + esc(I.num(best.points)) : "–") + "</b></div></div>" +
      '<div class="bars' + (st.days > 7 ? " thin" : "") + '">' + bars + "</div></div>" +
      '<div class="card panel"><h3>' + esc(t("chs.byChannel")) + "</h3>" + (top.length ? top.map(function (c) {
        return '<div class="top-row">' + I.avatar(c.platform, c.login, c.avatar) + '<div class="grow"><div class="row-line"><span class="ellip">' +
          esc(c.login) + "</span><b>" + esc(I.num(c.points)) + '</b></div><div class="meter"><i style="width:' +
          Math.max(2, Math.round(c.points / topMax * 100)) + '%"></i></div></div></div>';
      }).join("") : '<p class="muted small">' + esc(t("chs.noHistory")) + "</p>") + "</div>";
  }

  function render(S) {
    var g = I.curGame(S);
    if (!g) return;
    var all = (S.channels || []).filter(function (c) { return c.game === g.id; });
    var list = all.filter(function (c) { return st.filter === "all" || c.platform === st.filter; });
    var rank = function (c) { return c.accts.some(function (a) { return a.watching; }) ? 0 : c.live === true ? 1 : c.live == null ? 2 : 3; };
    list = list.slice().sort(function (x, y) { return rank(x) - rank(y); });
    var liveN = function (p) { return all.filter(function (c) { return c.live === true && (p === "all" || c.platform === p); }).length; };
    var chips = ["all", "twitch", "kick"].map(function (f) {
      return '<button class="fchip' + (st.filter === f ? " on" : "") + '" data-chfilter="' + f + '">' +
        esc(f === "all" ? t("act.f.all") : f === "twitch" ? "Twitch" : "Kick") + '<span class="n">' + liveN(f) + "</span></button>";
    }).join("");
    var html = options(S, g, all) + '<div class="dash"><div class="dash-main"><div class="sec-head"><div class="fchips">' + chips + '</div><span class="count">' +
      esc(t("ch.count", { live: liveN("all"), n: all.length })) + "</span></div>" +
      (list.length ? '<div class="card ch-list">' + list.slice(0, 300).map(row).join("") + "</div>"
        : '<div class="card muted">' + esc(t("gm.noStreamers")) + "</div>") +
      '</div><aside class="dash-side">' + side(S, g, all) + "</aside></div>";
    var el = I.$("channels");
    var add = I.$("cAdd"), keep = add ? add.value : "", focused = add && document.activeElement === add;
    I.setHTML(el, html);
    add = I.$("cAdd");
    if (add && add.value !== keep) { add.value = keep; if (focused) add.focus(); }
  }

  // parseChannel reads "twitch.tv/name", "kick.com/name" or their full links.
  function parseChannel(raw) {
    var m = String(raw || "").trim().toLowerCase().match(/^(?:https?:\/\/)?(?:www\.)?(twitch\.tv|kick\.com)\/([a-z0-9_]{2,40})\/?$/);
    return m ? m[1] + "/" + m[2] : null;
  }

  // lineKey reads a line of a game's list the way the program does, so a
  // channel can be taken out of it.
  function lineKeys(line) {
    var l = line.trim().toLowerCase().replace(/^https?:\/\//, "").replace(/^(www\.|m\.)/, "").replace(/\/+$/, "");
    if (!l || l[0] === "#") return [];
    var m = l.match(/^(twitch\.tv\/|kick\.com\/|twitch:|kick:)?([^/?#]+)/);
    if (!m) return [];
    var who = m[2];
    if (!m[1]) return ["twitch/" + who, "kick/" + who];
    return [(m[1].indexOf("twitch") === 0 ? "twitch/" : "kick/") + who];
  }

  function saveList(g, text, btn) {
    return I.busy(btn, I.api("POST", "/api/game/channels", { id: g.id, channels: text })).then(I.refresh);
  }

  function click(b, a) {
    var g = I.curGame(I.S);
    if (a("data-chfilter")) { st.filter = a("data-chfilter"); render(I.S); return true; }
    if (a("data-days")) { st.days = Number(a("data-days")); render(I.S); return true; }
    if (b.id === "cAddBtn" && g) {
      var ch = parseChannel(I.$("cAdd").value);
      if (!ch) { I.toast(t("chs.badChannel")); return true; }
      var key = ch.replace(".tv", "").replace(".com", "");
      var has = (g.channels || "").split("\n").some(function (l) { return lineKeys(l).indexOf(key) >= 0; });
      if (has) { I.$("cAdd").value = ""; return true; }
      var text = ((g.channels || "").trim() ? g.channels.trim() + "\n" : "") + ch;
      saveList(g, text, b).then(function () { I.$("cAdd").value = ""; I.toast(t("chs.added"), true); });
      return true;
    }
    if (a("data-ch-remove") && g) {
      var k = a("data-ch-remove");
      var kept = (g.channels || "").split("\n").filter(function (l) { return lineKeys(l).indexOf(k) < 0; });
      saveList(g, kept.join("\n"), b);
      return true;
    }
    return false;
  }

  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Enter" && ev.target.id === "cAdd") { var b = I.$("cAddBtn"); if (b) b.click(); }
  });
  document.addEventListener("click", function (ev) {
    var a = ev.target.closest("[data-open-url]");
    if (a) I.api("POST", "/api/open", { url: a.getAttribute("data-open-url") }).catch(function () {});
  });

  I.views.channels = { render: render, click: click };
})();
