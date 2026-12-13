// Idle Tamer Lives window. It only shows the background program's state
// and sends it commands through /api (the window process adds the key).
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var current = "home";
  var ORDER = ["home", "accounts", "bonus", "games", "settings"];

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
    document.querySelectorAll("#tabs button").forEach(function (b) { b.classList.toggle("on", b.getAttribute("data-view") === v); });
    I.$("gear").classList.toggle("on", v === "settings");
    ORDER.forEach(function (id) { I.$(id).classList.toggle("on", id === v); });
    I.$("main").scrollTop = 0;
    if (I.S) I.views[v].render(I.S, true);
  };

  function header(S) {
    var dot = document.querySelector("#status .dot");
    dot.className = "dot " + S.status;
    I.$("statusText").textContent = t("status." + S.status);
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
      I.$("statusText").textContent = t("status.offline");
      document.querySelector("#status .dot").className = "dot";
    });
  }

  document.addEventListener("click", function (ev) {
    var b = ev.target.closest("button");
    if (!b || b.disabled) return;
    var a = function (name) { return b.getAttribute(name); };
    if (a("data-view")) { I.go(a("data-view")); return; }
    if (a("data-go")) { I.go(a("data-go")); return; }
    if (a("data-upd-install")) { I.installUpdate(b); return; }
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
  applyStatic();
  poll();
  setInterval(poll, 2000);
})();
