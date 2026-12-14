// Shared helpers of the window: texts, icons, requests to the background
// program (the window process adds the key) and the waiting state.
(function () {
  "use strict";

  var I = (window.ITL = { S: null, lang: "pt", views: {}, game: localStorage.getItem("itl.game") || "idletamer" });

  // curGame is the game whose pages are shown (Accounts, Streamers, Bonus).
  I.curGame = function (S) {
    var gs = (S && S.games) || [];
    return gs.filter(function (g) { return g.id === I.game; })[0] || gs[0] || null;
  };
  var GAME_COLORS = ["#8b5cf6", "#d9822b", "#2aa876", "#2f8fd8", "#d94f70", "#3fb3b0", "#b08a2e"];
  // gameMono is a game's square: the program's mark for the partner game,
  // the name's first letter in a color of its own for the others.
  I.gameMono = function (g, cls) {
    if (g.partner) return '<span class="mono gmono partner ' + (cls || "") + '"><span class="logo"></span></span>';
    var h = 0;
    for (var i = 0; i < g.id.length; i++) h = (h * 31 + g.id.charCodeAt(i)) >>> 0;
    return '<span class="mono gmono ' + (cls || "") + '" style="background:' + GAME_COLORS[h % GAME_COLORS.length] + '">' +
      I.esc((g.name || "?")[0].toUpperCase()) + "</span>";
  };

  I.t = function (key, vars) {
    var d = window.I18N[I.lang] || window.I18N.en;
    var s = d[key] || window.I18N.en[key] || key;
    if (vars) Object.keys(vars).forEach(function (k) { s = s.split("{" + k + "}").join(vars[k]); });
    return s;
  };
  I.esc = function (s) {
    return String(s == null ? "" : s).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  };
  I.num = function (n) {
    return Number(n || 0).toLocaleString(I.lang === "en" ? "en-US" : I.lang === "es" ? "es-ES" : "pt-BR");
  };
  I.mb = function (n) { return n >= 100 ? I.num(Math.round(n)) : I.num(Math.round(n * 10) / 10); };
  I.$ = function (id) { return document.getElementById(id); };

  // setHTML writes only when the markup changed, so polling does not
  // reset hover, focus or scroll.
  I.setHTML = function (el, html) {
    if (el && el.__html !== html) { el.innerHTML = html; el.__html = html; }
  };

  // ---------- icons (24x24, 2px stroke) ----------
  var P = {
    home: '<path d="M3 11l9-7 9 7"/><path d="M5 10v10h14V10"/><path d="M10 20v-6h4v6"/>',
    user: '<circle cx="12" cy="8" r="4"/><path d="M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6"/>',
    gift: '<rect x="3" y="8" width="18" height="5" rx="1"/><path d="M5 13v8h14v-8"/><path d="M12 8v13"/><path d="M12 8c-1.5-3-5-4-5-1.5S10 8 12 8zM12 8c1.5-3 5-4 5-1.5S14 8 12 8z"/>',
    game: '<rect x="2" y="7" width="20" height="11" rx="4"/><path d="M7 11v3M5.5 12.5h3"/><circle cx="16" cy="11.5" r="1"/><circle cx="18" cy="14" r="1"/>',
    gear: '<path d="M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1"/><circle cx="15" cy="6" r="2"/><circle cx="9" cy="12" r="2"/><circle cx="17" cy="18" r="2"/>',
    eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
    eyeOff: '<path d="M3 3l18 18"/><path d="M10.6 5.1A10 10 0 0 1 12 5c6.5 0 10 7 10 7a17 17 0 0 1-3 3.8M6.6 6.6C3.8 8.4 2 12 2 12s3.5 7 10 7a9.6 9.6 0 0 0 4.4-1.1"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/>',
    sound: '<path d="M4 9v6h4l5 4V5L8 9H4z"/><path d="M16 9a4 4 0 0 1 0 6M18.5 6.5a8 8 0 0 1 0 11"/>',
    mute: '<path d="M4 9v6h4l5 4V5L8 9H4z"/><path d="M17 9l5 6M22 9l-5 6"/>',
    lock: '<rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',
    info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5v.5"/>',
    up: '<path d="M6 15l6-6 6 6"/>',
    down: '<path d="M6 9l6 6 6-6"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    minus: '<path d="M5 12h14"/>',
    check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
    copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
    external: '<path d="M14 4h6v6M20 4l-9 9"/><path d="M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>',
    play: '<path d="M7 4.5v15l13-7.5z"/>',
    window: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18"/>',
    x: '<path d="M6 6l12 12M18 6L6 18"/>',
    edit: '<path d="M4 20h4L19 9l-4-4L4 16v4z"/><path d="M13.5 6.5l4 4"/>',
    refresh: '<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 4v7h-7"/>',
    download: '<path d="M12 4v11M7 10l5 5 5-5"/><path d="M5 20h14"/>',
    power: '<path d="M12 3v9"/><path d="M6.3 7.5a8 8 0 1 0 11.4 0"/>',
    bell: '<path d="M6 16V11a6 6 0 0 1 12 0v5l2 2H4l2-2z"/><path d="M10 21h4"/>',
    tv: '<rect x="3" y="6" width="18" height="13" rx="2"/><path d="M8 3l4 3 4-3"/>',
    chest: '<rect x="3" y="9" width="18" height="11" rx="1.5"/><path d="M3 13h18"/><path d="M5 9V7a3 3 0 0 1 3-3h8a3 3 0 0 1 3 3v2"/><path d="M11 12h2v3h-2z"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    star: '<path d="M12 3.5l2.6 5.3 5.9.8-4.3 4.1 1 5.8L12 16.8l-5.2 2.7 1-5.8-4.3-4.1 5.9-.8z"/>',
    pop: '<rect x="3" y="7" width="13" height="13" rx="2"/><path d="M14 3h7v7M21 3l-8 8"/>',
    dock: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M14 4v16"/><path d="M11 9l-3 3 3 3"/>'
  };
  I.icon = function (name) {
    return '<span class="ico"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">' +
      (P[name] || "") + "</svg></span>";
  };
  I.plat = function (p, small) {
    return '<span class="plat ' + p + (small ? " sm" : "") + '" title="' + (p === "twitch" ? "Twitch" : "Kick") + '">' +
      (p === "twitch" ? "T" : "K") + "</span>";
  };

  // avatar is a channel's picture with its site in the corner, or its
  // initial while there is no picture.
  I.avatar = function (p, login, url, big) {
    var inner = url
      ? '<img src="' + I.esc(url) + '" alt="" loading="lazy" referrerpolicy="no-referrer">'
      : '<span class="ini">' + I.esc((login || "?")[0].toUpperCase()) + "</span>";
    return '<span class="av ' + p + (big ? " big" : "") + '">' + inner + '<span class="badge"></span></span>';
  };

  // dur writes minutes as "3 h 05 min" or "45 min".
  I.dur = function (min) {
    min = Math.max(0, Math.round(min || 0));
    var h = Math.floor(min / 60), m = min % 60;
    return h ? h + " h " + (m < 10 ? "0" : "") + m + " min" : m + " min";
  };
  I.gb = function (mb) { return I.num(Math.round(mb / 102.4) / 10) + " GB"; };

  // ---------- notices (on top of everything) ----------
  var toastTimer = 0;
  I.toast = function (msg, good) {
    var el = I.$("toast");
    el.textContent = msg;
    el.className = "toast show" + (good ? " good" : "");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { el.className = "toast"; }, good ? 2500 : 6000);
  };

  // ---------- requests ----------
  I.api = function (method, path, body) {
    var opt = { method: method, headers: {} };
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (!r.ok) throw new Error(j.error || ("HTTP " + r.status));
        return j;
      });
    });
  };

  // busy shows the wait on the button at once and runs the request.
  I.busy = function (btn, promise) {
    if (btn) { btn.classList.add("busy"); btn.disabled = true; }
    return promise.catch(function (e) {
      var code = String(e.message || e), known = I.t("err." + code);
      I.toast(known !== "err." + code ? known : I.t("err.generic", { e: code }));
      throw e;
    }).finally(function () {
      if (btn && btn.isConnected) { btn.classList.remove("busy"); btn.disabled = false; }
    });
  };

  // ---------- windows on top of the page ----------
  // modal shows a small window over everything (the notices stay above it).
  I.modal = function (html) {
    var el = I.$("modal");
    el.innerHTML = '<div class="modal-box" role="dialog" aria-modal="true">' + html + "</div>";
    el.hidden = false;
    var f = el.querySelector("input, textarea, button.primary");
    if (f) f.focus();
  };
  I.closeModal = function () { var el = I.$("modal"); el.hidden = true; el.innerHTML = ""; };
  I.modalOpen = function () { return !I.$("modal").hidden; };
  document.addEventListener("keydown", function (ev) { if (ev.key === "Escape" && I.modalOpen()) I.closeModal(); });
  document.addEventListener("mousedown", function (ev) { if (ev.target.id === "modal") I.closeModal(); });

  // refresh reads the state again and redraws.
  I.refresh = function () {
    return I.api("GET", "/api/state").then(function (s) { I.S = s; I.render(); return s; });
  };
})();
