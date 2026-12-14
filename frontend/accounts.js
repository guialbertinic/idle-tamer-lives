// Accounts: sign in with Twitch (device code) or Kick (its own window),
// and the list of accounts.
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var st = { removing: "" };

  function twitchFlow(S) {
    if (S.twitchCode) {
      return '<div class="card flow twitch"><div class="title">' + esc(t("tw.title")) + "</div>" +
        '<div class="muted">1. ' + esc(t("tw.step1")) + "</div>" +
        '<div class="muted" style="margin-top:6px">2. ' + esc(t("tw.step2")) + "</div>" +
        '<div class="code-box"><span class="code">' + esc(S.twitchCode) + "</span>" +
        '<button class="btn small" data-copy="' + esc(S.twitchCode) + '">' + I.icon("copy") + esc(t("tw.copy")) + "</button></div>" +
        '<div class="actions"><button class="btn twitch" data-act="openActivate">' + I.icon("external") + esc(t("tw.open")) + "</button>" +
        '<button class="btn ghost" data-act="cancelTwitch">' + esc(t("acc.cancel")) + "</button></div>" +
        '<div class="step-line"><span class="spin"></span>' + esc(t("tw.wait")) + "</div></div>";
    }
    if (S.twitchError) return '<div class="notice">' + I.icon("info") + "<div>" + esc(t("tw.expired")) + "</div></div>";
    return "";
  }

  function kickFlow(S) {
    if (!S.kickWaiting) return "";
    return '<div class="card flow kick"><div class="title">' + esc(t("kick.title")) + "</div>" +
      '<div class="muted">' + esc(t("kick.text")) + "</div>" +
      '<div class="actions"><button class="btn kick" data-act="addKick">' + I.icon("window") + esc(t("kick.show")) + "</button></div>" +
      '<div class="step-line"><span class="spin"></span>' + esc(t("kick.wait")) + "</div></div>";
  }

  function chip(status) {
    var cls = status === "ok" ? "ok" : status === "login" ? "warn" : "";
    return '<span class="chip ' + cls + '">' + (status === "checking" ? '<span class="spin"></span>' : "") +
      esc(t("acc.st." + status)) + "</span>";
  }

  function list(S) {
    var accts = S.accounts || [];
    if (!accts.length) return '<div class="card muted">' + esc(t("acc.empty")) + "</div>";
    return '<div class="card">' + accts.map(function (a) {
      if (st.removing === a.id) {
        return '<div class="acct"><div class="grow">' + esc(t("acc.removeAsk", { name: a.login })) + "</div></div>" +
          '<div class="actions end"><button class="btn ghost" data-remove-no="1">' + esc(t("acc.cancel")) + "</button>" +
          '<button class="btn solid-danger" data-remove-yes="' + esc(a.id) + '">' + esc(t("acc.removeYes")) + "</button></div>";
      }
      return '<div class="acct">' + I.plat(a.platform) + '<div class="grow"><div class="login ellip">' + esc(a.login) + "</div></div>" +
        chip(a.status) +
        (a.status === "login" ? '<button class="btn primary small" data-relogin="' + a.platform + '">' + esc(t("acc.relogin")) + "</button>" : "") +
        '<button class="btn ghost small" data-remove="' + esc(a.id) + '">' + esc(t("acc.remove")) + "</button></div>";
    }).join("") + "</div>";
  }

  function render(S) {
    var html = '<div class="two"><div class="col">' + twitchFlow(S) + kickFlow(S) +
      '<div class="add">' +
      '<button class="btn twitch" data-act="addTwitch">' + esc(t("acc.addTwitch")) + "</button>" +
      '<button class="btn kick" data-act="addKick">' + esc(t("acc.addKick")) + "</button></div>" +
      '<div class="safe">' + I.icon("lock") + "<div>" + esc(t("acc.safe")) + "</div></div>" +
      '<div class="card opts"><div class="opt grow"><div class="grow"><div class="title">' + esc(t("set.lives")) + '</div><div class="desc">' +
      esc(t("acc.livesNote")) + '</div></div><div class="seg">' + [1, 2].map(function (n) {
        return '<button data-lives="' + n + '"' + (S.livesPerAccount === n ? ' class="on"' : "") + ">" + n + "</button>";
      }).join("") + "</div></div></div></div>" +
      '<div class="col"><h2>' + esc(t("acc.title")) + "</h2>" + list(S) + "</div></div>";
    I.setHTML(I.$("accounts"), html);
  }

  function click(b, a) {
    switch (a("data-act")) {
      case "addTwitch": I.busy(b, I.api("POST", "/api/twitch/login", {})).then(I.refresh); return true;
      case "openActivate": I.busy(b, I.api("POST", "/api/twitch/login", {})); return true;
      case "cancelTwitch": I.busy(b, I.api("POST", "/api/twitch/cancel", {})).then(I.refresh); return true;
      case "addKick": I.busy(b, I.api("POST", "/api/kick/login", {})).then(I.refresh); return true;
    }
    if (a("data-copy")) {
      var code = a("data-copy");
      (navigator.clipboard ? navigator.clipboard.writeText(code) : Promise.reject())
        .then(function () { I.toast(t("tw.copied"), true); }, function () {});
      return true;
    }
    if (a("data-relogin")) {
      I.busy(b, I.api("POST", a("data-relogin") === "twitch" ? "/api/twitch/login" : "/api/kick/login", {})).then(function () {
        I.go("accounts"); I.refresh();
      });
      return true;
    }
    if (a("data-lives")) { I.busy(b, I.api("POST", "/api/settings", { livesPerAccount: Number(a("data-lives")) })).then(I.refresh); return true; }
    if (a("data-remove")) { st.removing = a("data-remove"); render(I.S); return true; }
    if (a("data-remove-no")) { st.removing = ""; render(I.S); return true; }
    if (a("data-remove-yes")) {
      I.busy(b, I.api("POST", "/api/account/remove", { id: a("data-remove-yes") })).then(function () { st.removing = ""; I.refresh(); });
      return true;
    }
    return false;
  }

  I.views.accounts = { render: render, click: click };
})();
