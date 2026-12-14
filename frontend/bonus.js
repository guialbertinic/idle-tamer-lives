// Bonus: pick a bonus, the hours and the accounts, check the cost, then
// confirm. Nothing is spent before "Confirm".
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var st = { kind: "xp", hours: 5, picked: {}, plan: null, result: null, shop: null, shopBusy: false, built: "" };
  var KINDS = ["xp", "birth", "variant"];

  function build() {
    var el = I.$("bonus");
    el.innerHTML = '<div class="two"><div class="col">' +
      '<div class="notice">' + I.icon("info") + "<div>" + esc(t("bonus.notice")) + "</div></div>" +
      "<h2>" + esc(t("bonus.q1")) + '</h2><div class="tiles" id="bTiles"></div>' +
      "<h2>" + esc(t("bonus.q2")) + '</h2><div class="stepper">' +
      '<button data-hours="-1" title="' + esc(t("bonus.less")) + '">' + I.icon("minus") + "</button>" +
      '<input type="number" id="bHours" min="1" max="100">' +
      '<button data-hours="1" title="' + esc(t("bonus.more")) + '">' + I.icon("plus") + "</button></div>" +
      "<h2>" + esc(t("bonus.q3")) + '</h2><div id="bPicks"></div>' +
      '<div class="actions"><button class="btn primary block" id="bCheck">' + esc(t("bonus.check")) + "</button></div></div>" +
      '<div class="col"><div id="bPlan"></div>' +
      "<h2>" + esc(t("bonus.shop")) + '</h2><div id="bShop"></div></div></div>';
    I.$("bHours").value = st.hours;
    st.built = I.lang;
    el.__picks = "";
    tiles(); plan(); shop();
  }

  function tiles() {
    I.$("bTiles").innerHTML = KINDS.map(function (k) {
      return '<button class="tile' + (st.kind === k ? " on" : "") + '" data-kind="' + k + '"><b>' + esc(t("bonus." + k)) +
        "</b><span>" + esc(t("bonus.each")) + "</span></button>";
    }).join("");
  }

  function okAccounts() { return (I.S.accounts || []).filter(function (a) { return a.status === "ok"; }); }

  function picks() {
    var list = okAccounts();
    var html = !list.length ? '<div class="card muted">' + esc(t("bonus.noAccounts")) + "</div>" :
      '<div class="picks">' + list.map(function (a) {
        if (st.picked[a.id] === undefined) st.picked[a.id] = true;
        var on = st.picked[a.id];
        return '<button class="pick' + (on ? " on" : "") + '" data-pick="' + esc(a.id) + '"><span class="box">' +
          (on ? I.icon("check") : "") + "</span>" + I.plat(a.platform, true) + "<span>" + esc(a.login) + "</span></button>";
      }).join("") + "</div>";
    I.setHTML(I.$("bPicks"), html);
    var btn = I.$("bCheck");
    if (btn && !btn.classList.contains("busy")) btn.disabled = !pickedIDs().length;
  }

  function pickedIDs() {
    return okAccounts().filter(function (a) { return st.picked[a.id]; }).map(function (a) { return a.id; });
  }

  function plan() {
    var p = st.plan, r = st.result, html = "";
    if (p) {
      if (!p.cost) html = '<div class="card muted">' + esc(t("bonus.nothing")) + "</div>";
      else {
        html = '<div class="card plan"><p class="big">' + esc(t("bonus.plan", { pts: I.num(p.cost), ch: p.channels })) + "</p>" +
          p.accounts.map(function (a) {
            var line = t("bonus.planAcct", { name: a.login, h: a.hours, pts: I.num(a.cost) });
            if (a.hours < p.hours) line += " · " + t("bonus.short", { h: p.hours - a.hours });
            return '<div class="line">' + esc(line) + "</div>";
          }).join("") +
          '<div class="actions end"><button class="btn ghost" id="bBack">' + esc(t("bonus.back")) + "</button>" +
          '<button class="btn primary" id="bConfirm">' + esc(t("bonus.confirm")) + "</button></div></div>";
      }
    }
    if (r) {
      html += '<div class="card result">' + r.accounts.map(function (a) {
        var s = '<div class="line">' + I.plat(a.platform, true) + " " + esc(t("bonus.done", { name: a.login, h: a.hours, pts: I.num(a.cost) })) + "</div>";
        (a.lines || []).forEach(function (l) {
          if (l.status && l.status !== "ok") s += '<div class="line muted small">' + esc(t("bonus.failed", { ch: l.channel, err: l.status })) + "</div>";
        });
        return s;
      }).join("") + "</div>";
    }
    I.$("bPlan").innerHTML = html;
  }

  function shop() {
    var box = I.$("bShop");
    if (st.shopBusy) { box.innerHTML = '<div class="card"><span class="spin"></span> ' + esc(t("bonus.loading")) + "</div>"; return; }
    if (!st.shop) { box.innerHTML = '<button class="btn" id="bLoadShop">' + I.icon("refresh") + esc(t("bonus.loadShop")) + "</button>"; return; }
    var html = "", any = false;
    st.shop.forEach(function (a) {
      var rows = (a.channels || []).map(function (c) {
        any = true;
        var items = (c.items || []).map(function (it) {
          return t("bonus.item", { kind: t("bonus." + it.kind), h: it.hours, cost: I.num(it.cost) });
        }).join(" · ");
        return '<div class="shop-ch"><div class="grow"><div class="ellip">' + esc(c.channel) + "</div>" +
          (items ? '<div class="muted small">' + esc(items) + "</div>" : "") + "</div><b>" +
          esc(t("bonus.pts", { n: I.num(c.points) })) + "</b></div>";
      }).join("");
      if (!rows && a.error !== "login") return;
      html += '<div class="card"><div class="row">' + I.plat(a.platform, true) + '<b class="grow">' + esc(a.login) + "</b></div>" +
        (a.error === "login" ? '<div class="muted small">' + esc(t("acc.st.login")) + "</div>" : rows) + "</div>";
    });
    if (!any) html += '<div class="card muted">' + esc(t("bonus.noShop")) + "</div>";
    box.innerHTML = html + '<button class="btn" id="bLoadShop">' + I.icon("refresh") + esc(t("bonus.reload")) + "</button>";
  }

  // The other games have their own Bonus page (rewards.js).
  function partner() { var g = I.curGame(I.S); return !g || g.partner; }

  function render(S) {
    if (!partner()) {
      st.built = "";
      // Read the streamers' rewards only with the page on screen.
      if (I.view === "bonus") I.rewards.render(S, I.$("bonus"), I.curGame(S));
      return;
    }
    if (st.built !== I.lang) build();
    picks();
  }

  function setHours(n) {
    st.hours = Math.max(1, Math.min(100, n || 1));
    I.$("bHours").value = st.hours;
    st.plan = null; plan();
  }

  function click(b, a) {
    if (!partner()) return I.rewards.click(b, a);
    if (a("data-kind")) { st.kind = a("data-kind"); st.plan = null; st.result = null; tiles(); plan(); return true; }
    if (a("data-hours")) { setHours(st.hours + Number(a("data-hours"))); return true; }
    if (a("data-pick")) { var id = a("data-pick"); st.picked[id] = !st.picked[id]; st.plan = null; picks(); plan(); return true; }
    if (b.id === "bCheck") {
      setHours(parseInt(I.$("bHours").value, 10));
      st.result = null;
      I.busy(b, I.api("POST", "/api/buy/check", { kind: st.kind, hours: st.hours, accounts: pickedIDs() })).then(function (p) {
        st.plan = p; plan();
      });
      return true;
    }
    if (b.id === "bBack") { st.plan = null; plan(); return true; }
    if (b.id === "bConfirm") {
      var back = I.$("bBack");
      if (back) back.disabled = true;
      I.busy(b, I.api("POST", "/api/buy/confirm", { kind: st.plan.kind, hours: st.plan.hours, accounts: pickedIDs() })).then(function (r) {
        st.plan = null; st.result = r; st.shop = null; plan(); shop();
      }, function () { if (back) back.disabled = false; });
      return true;
    }
    if (b.id === "bLoadShop") {
      var fresh = !!st.shop;
      st.shopBusy = true; shop();
      I.api("GET", "/api/shop" + (fresh ? "?fresh=1" : "")).then(function (s) { st.shop = s; })
        .catch(function (e) { I.toast(t("err.generic", { e: e.message })); })
        .finally(function () { st.shopBusy = false; shop(); });
      return true;
    }
    return false;
  }

  function change(el) {
    if (!partner()) return I.rewards.change(el);
    if (el.id === "bHours") { setHours(parseInt(el.value, 10)); return true; }
    return false;
  }

  I.views.bonus = { render: render, click: click, change: change, reset: function () { st.built = ""; } };
})();
