// The Bonus page of the games other than Idle Tamer: the rewards on sale in
// the game's streamers. The player marks which ones belong to the game,
// picks one, how many times and the accounts, checks the cost and confirms.
// Nothing is spent before "Confirm".
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var st = { game: "", built: "", shop: null, busy: false, key: "", times: 1, picked: {}, plan: null, result: null };

  function okAccounts() { return (I.S.accounts || []).filter(function (a) { return a.status === "ok"; }); }
  function pickedIDs() {
    return okAccounts().filter(function (a) { return st.picked[a.id] !== false; }).map(function (a) { return a.id; });
  }

  // offers groups the rewards of every account's channels by their title.
  function offers() {
    var by = {};
    (st.shop || []).forEach(function (a) {
      (a.channels || []).forEach(function (c) {
        (c.items || []).forEach(function (it) {
          var o = by[it.key] || (by[it.key] = { key: it.key, title: it.title, min: it.cost, chans: {}, input: false, kickBlocked: false });
          o.min = Math.min(o.min, it.cost);
          o.chans[a.platform + ":" + c.channel] = true;
          if (it.input) o.input = true;
          if (it.blocked) o.kickBlocked = true;
        });
      });
    });
    return by;
  }
  function nChans(o) { return Object.keys(o.chans).length; }

  function build(el) {
    el.innerHTML = '<div class="two"><div class="col">' +
      "<h2>" + esc(t("rw.q1")) + '</h2><div id="rList"></div>' +
      "<h2>" + esc(t("rw.q2")) + '</h2><div class="stepper">' +
      '<button data-rw-times="-1" title="' + esc(t("bonus.less")) + '">' + I.icon("minus") + "</button>" +
      '<input type="number" id="rTimes" min="1" max="20">' +
      '<button data-rw-times="1" title="' + esc(t("bonus.more")) + '">' + I.icon("plus") + "</button></div>" +
      "<h2>" + esc(t("bonus.q3")) + '</h2><div id="rPicks"></div>' +
      '<div class="actions"><button class="btn primary block" id="rCheck">' + esc(t("bonus.check")) + "</button></div></div>" +
      '<div class="col"><div id="rPlan"></div>' +
      "<h2>" + esc(t("rw.all")) + '</h2><div id="rAll"></div></div></div>';
    I.$("rTimes").value = st.times;
    st.built = I.lang + "|" + st.game;
  }

  function list(g) {
    var by = offers(), marked = g.rewards || [], html;
    if (!st.shop) html = '<div class="card"><span class="spin"></span> ' + esc(t("rw.loading")) + "</div>";
    else if (!marked.length) html = '<div class="card muted">' + esc(t("rw.none")) + "</div>";
    else {
      html = '<div class="tiles rw">' + marked.map(function (k) {
        var o = by[k];
        if (!o) {
          return '<button class="tile" disabled><b class="ellip">' + esc(k) + "</b><span>" + esc(t("rw.gone")) + "</span></button>";
        }
        return '<button class="tile' + (st.key === k ? " on" : "") + '" data-rw-key="' + esc(k) + '"><b class="ellip">' + esc(o.title) + "</b><span>" +
          esc(t("rw.offer", { cost: I.num(o.min), n: nChans(o) })) + (o.input ? " · " + esc(t("rw.text")) : "") + "</span></button>";
      }).join("") + "</div>";
    }
    I.setHTML(I.$("rList"), html);
  }

  function picks(g) {
    var accts = okAccounts(), o = offers()[st.key], nicks = g.nicks || {};
    if (!accts.length) { I.setHTML(I.$("rPicks"), '<div class="card muted">' + esc(t("bonus.noAccounts")) + "</div>"); return; }
    var html = '<div class="picks">' + accts.map(function (a) {
      var on = st.picked[a.id] !== false;
      return '<button class="pick' + (on ? " on" : "") + '" data-rw-pick="' + esc(a.id) + '"><span class="box">' +
        (on ? I.icon("check") : "") + "</span>" + I.plat(a.platform, true) + "<span>" + esc(a.login) + "</span></button>";
    }).join("") + "</div>";
    // A reward that asks for a text gets each account's nick in the game.
    if (o && o.input) {
      html += '<div class="card nicks"><p class="muted small">' + esc(t("rw.nickNote")) + "</p>" + accts.filter(function (a) {
        return st.picked[a.id] !== false;
      }).map(function (a) {
        if (a.platform === "kick") return '<div class="muted small">' + I.plat("kick", true) + " " + esc(a.login) + ": " + esc(t("rw.kickText")) + "</div>";
        return '<label class="field"><span>' + esc(t("rw.nick", { name: a.login })) + '</span><input type="text" maxlength="40" data-rw-nick="' +
          esc(a.id) + '" value="' + esc(nicks[a.id] || "") + '"></label>';
      }).join("") + "</div>";
    }
    // Typing a nick must not be undone by the next refresh.
    var focus = document.activeElement;
    if (focus && focus.hasAttribute && focus.hasAttribute("data-rw-nick")) return;
    I.setHTML(I.$("rPicks"), html);
    var btn = I.$("rCheck");
    if (btn && !btn.classList.contains("busy")) btn.disabled = !st.key || !pickedIDs().length;
  }

  function plan() {
    var p = st.plan, r = st.result, html = "";
    if (p) {
      if (!p.cost) {
        html = '<div class="card plan">' + p.accounts.filter(function (a) { return a.needNick; }).map(function (a) {
          return '<div class="line">' + esc(t("rw.needNick", { name: a.login })) + "</div>";
        }).join("") + '<p class="muted">' + esc(t("rw.nothing")) + "</p></div>";
      } else {
        html = '<div class="card plan"><p class="big">' + esc(t("bonus.plan", { pts: I.num(p.cost), ch: p.channels })) + "</p>" +
          p.accounts.map(function (a) {
            if (a.needNick) return '<div class="line">' + esc(t("rw.needNick", { name: a.login })) + "</div>";
            var line = t("rw.planAcct", { name: a.login, n: a.count, pts: I.num(a.cost) });
            if (a.count < p.times) line += " · " + t("rw.short", { n: p.times - a.count });
            return '<div class="line">' + esc(line) + "</div>";
          }).join("") +
          '<div class="actions end"><button class="btn ghost" id="rBack">' + esc(t("bonus.back")) + "</button>" +
          '<button class="btn primary" id="rConfirm">' + esc(t("bonus.confirm")) + "</button></div></div>";
      }
    }
    if (r) {
      html += '<div class="card result">' + r.accounts.map(function (a) {
        var s = '<div class="line">' + I.plat(a.platform, true) + " " +
          esc(a.needNick ? t("rw.needNick", { name: a.login }) : t("rw.done", { name: a.login, n: a.count, pts: I.num(a.cost) })) + "</div>";
        (a.lines || []).forEach(function (l) {
          if (l.status && l.status !== "ok") s += '<div class="line muted small">' + esc(t("bonus.failed", { ch: l.channel, err: l.status })) + "</div>";
        });
        return s;
      }).join("") + "</div>";
    }
    I.setHTML(I.$("rPlan"), html);
  }

  function all(g) {
    var box = I.$("rAll");
    if (!st.shop) { I.setHTML(box, '<div class="card"><span class="spin"></span> ' + esc(t("rw.loading")) + "</div>"); return; }
    var by = offers(), marked = {};
    (g.rewards || []).forEach(function (k) { marked[k] = true; });
    var rows = Object.keys(by).map(function (k) { return by[k]; }).sort(function (a, b) {
      return (marked[b.key] ? 1 : 0) - (marked[a.key] ? 1 : 0) || nChans(b) - nChans(a) || a.title.localeCompare(b.title);
    }).slice(0, 80);
    var pts = (st.shop || []).map(function (a) {
      var n = 0;
      (a.channels || []).forEach(function (c) { n += c.points || 0; });
      return '<div class="shop-ch">' + I.plat(a.platform, true) + '<span class="grow ellip">' + esc(a.login) + "</span>" +
        (a.error === "login" ? '<span class="muted small">' + esc(t("acc.st.login")) + "</span>" : "<b>" + esc(t("bonus.pts", { n: I.num(n) })) + "</b>") + "</div>";
    }).join("");
    var html = (pts ? '<div class="card"><div class="muted small">' + esc(t("rw.points")) + "</div>" + pts + "</div>" : "") +
      (rows.length ? '<div class="card rw-all">' + rows.map(function (o) {
        var on = marked[o.key];
        return '<div class="shop-ch"><div class="grow"><div class="ellip">' + esc(o.title) + '</div><div class="muted small">' +
          esc(t("rw.offer", { cost: I.num(o.min), n: nChans(o) })) + (o.input ? " · " + esc(t("rw.text")) : "") + "</div></div>" +
          '<button class="btn small' + (on ? " on" : "") + '" data-rw-mark="' + esc(o.key) + '">' + (on ? I.icon("check") + esc(t("rw.marked")) : esc(t("rw.mark"))) +
          "</button></div>";
      }).join("") + "</div>" : '<div class="card muted">' + esc(t("rw.noShop")) + "</div>") +
      '<button class="btn" id="rLoad">' + I.icon("refresh") + esc(t("bonus.reload")) + "</button>";
    I.setHTML(box, html);
  }

  function load(fresh) {
    var game = st.game;
    st.busy = true;
    return I.api("GET", "/api/shop?game=" + encodeURIComponent(game) + (fresh ? "&fresh=1" : "")).then(function (s) {
      if (st.game === game) st.shop = s || [];
    }).catch(function (e) {
      if (st.game === game) st.shop = [];
      I.toast(t("err.generic", { e: e.message }));
    }).finally(function () { st.busy = false; if (I.S) render(I.S, I.$("bonus"), I.curGame(I.S)); });
  }

  function render(S, el, g) {
    if (st.game !== g.id) {
      st = { game: g.id, built: "", shop: null, busy: false, key: "", times: 1, picked: {}, plan: null, result: null };
    }
    if (!g.count) {
      st.built = "";
      I.setHTML(el, '<div class="card muted">' + esc(t("rw.noStreamers")) + "</div>");
      return;
    }
    if (st.built !== I.lang + "|" + st.game) build(el);
    if (!st.shop && !st.busy) load(false);
    list(g); picks(g); plan(); all(g);
  }

  function rerender() { var g = I.curGame(I.S); if (g) render(I.S, I.$("bonus"), g); }

  function setTimes(n) {
    st.times = Math.max(1, Math.min(20, n || 1));
    I.$("rTimes").value = st.times;
    st.plan = null; plan();
  }

  function click(b, a) {
    var g = I.curGame(I.S), k;
    if (!g) return false;
    if ((k = a("data-rw-key"))) { st.key = k; st.plan = null; st.result = null; rerender(); return true; }
    if (a("data-rw-times")) { setTimes(st.times + Number(a("data-rw-times"))); return true; }
    if ((k = a("data-rw-pick"))) { st.picked[k] = st.picked[k] === false; st.plan = null; rerender(); return true; }
    if ((k = a("data-rw-mark"))) {
      var on = !(g.rewards || []).some(function (x) { return x === k; });
      I.busy(b, I.api("POST", "/api/game/reward", { id: g.id, title: k, on: on })).then(function () {
        if (!on && st.key === k) { st.key = ""; st.plan = null; }
        return I.refresh();
      });
      return true;
    }
    if (b.id === "rCheck") {
      setTimes(parseInt(I.$("rTimes").value, 10));
      st.result = null;
      I.busy(b, I.api("POST", "/api/reward/check", { game: g.id, title: st.key, times: st.times, accounts: pickedIDs() })).then(function (p) {
        st.plan = p; plan();
      });
      return true;
    }
    if (b.id === "rBack") { st.plan = null; plan(); return true; }
    if (b.id === "rConfirm") {
      var back = I.$("rBack");
      if (back) back.disabled = true;
      I.busy(b, I.api("POST", "/api/reward/confirm", { game: g.id, title: st.key, times: st.plan.times, accounts: pickedIDs() })).then(function (r) {
        st.plan = null; st.result = r; st.shop = null; plan(); load(true);
      }, function () { if (back) back.disabled = false; });
      return true;
    }
    if (b.id === "rLoad") { st.shop = null; rerender(); load(true); return true; }
    return false;
  }

  function change(el) {
    var g = I.curGame(I.S);
    if (el.id === "rTimes") { setTimes(parseInt(el.value, 10)); return true; }
    if (g && el.hasAttribute("data-rw-nick")) {
      st.plan = null; plan();
      I.busy(null, I.api("POST", "/api/game/nick", { id: g.id, account: el.getAttribute("data-rw-nick"), nick: el.value }))
        .then(I.refresh, function () {});
      return true;
    }
    return false;
  }

  I.rewards = { render: render, click: click, change: change };
})();
