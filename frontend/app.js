// Idle Tamer Lives window. It only shows the background program's state
// and sends it commands through /api (the window process adds the key).
(function () {
  "use strict";

  var S = null;            // last state
  var lang = "pt";
  var view = { player: null, hls: null, kind: "xp", hours: 5, picked: {}, plan: null,
               result: null, shop: null, shopBusy: false, renaming: 0, removing: "",
               settingsDirty: false, settingsShown: false, srcDraft: null };

  // ---------- helpers ----------
  function t(key, vars) {
    var d = window.I18N[lang] || window.I18N.en;
    var s = d[key] || window.I18N.en[key] || key;
    if (vars) Object.keys(vars).forEach(function (k) { s = s.split("{" + k + "}").join(vars[k]); });
    return s;
  }
  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }
  function num(n) { return Number(n || 0).toLocaleString(lang === "en" ? "en-US" : lang === "es" ? "es-ES" : "pt-BR"); }
  function mb(n) { return n >= 100 ? Math.round(n) : Math.round(n * 10) / 10; }
  function $(id) { return document.getElementById(id); }

  var toastTimer = 0;
  function toast(msg, good) {
    var el = $("toast");
    el.textContent = msg;
    el.className = "toast show" + (good ? " good" : "");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { el.className = "toast"; }, good ? 2500 : 6000);
  }

  function api(method, path, body) {
    var opt = { method: method, headers: {} };
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (!r.ok) throw new Error(j.error || ("HTTP " + r.status));
        return j;
      });
    });
  }

  // busy shows the wait on the button at once and runs the request.
  function busy(btn, promise) {
    if (btn) { btn.classList.add("busy"); btn.disabled = true; }
    return promise.catch(function (e) {
      toast(t("err.generic", { e: e.message || e }));
      throw e;
    }).finally(function () {
      if (btn && btn.isConnected) { btn.classList.remove("busy"); btn.disabled = false; }
    });
  }

  // ---------- state ----------
  function poll() {
    api("GET", "/api/state").then(function (s) {
      S = s;
      var l = s.lang || guessLang();
      if (l !== lang) { lang = l; applyStatic(); view.settingsShown = false; }
      render();
    }).catch(function () {
      $("statusText").textContent = t("err.offline");
    });
  }
  function guessLang() {
    var n = (navigator.language || "en").toLowerCase();
    return n.indexOf("pt") === 0 ? "pt" : n.indexOf("es") === 0 ? "es" : "en";
  }

  function applyStatic() {
    document.documentElement.lang = lang;
    document.querySelectorAll("[data-t]").forEach(function (el) { el.textContent = t(el.getAttribute("data-t")); });
  }

  function render() {
    if (!S) return;
    var dot = document.querySelector("#status .dot");
    dot.className = "dot " + S.status;
    $("statusText").textContent = t("status." + S.status);
    renderLives();
    renderAccounts();
    renderBonusAccounts();
    renderDeck();
    renderSettings();
  }

  // ---------- Lives ----------
  function platTag(p) { return '<span class="tag ' + p + '">' + (p === "twitch" ? "Twitch" : "Kick") + "</span>"; }

  function renderLives() {
    var el = $("lives");
    var keepPlayer = view.player && $("player");
    var html = "";
    if (!S.accounts || !S.accounts.length) {
      html += '<div class="empty"><p>' + esc(t("lives.none")) + '</p><button class="btn primary" data-go="accounts">' +
        esc(t("lives.go")) + "</button></div>";
    } else {
      html += '<div id="playerSlot"></div><div class="card">';
      var any = false;
      S.accounts.forEach(function (a) {
        a.lives.forEach(function (l) {
          any = true;
          var watching = view.player === l.stream;
          html += '<div class="row">' + platTag(a.platform) +
            '<div class="grow"><div>' + esc(l.channel) + '</div><div class="muted small">' + esc(a.login) +
            (l.points != null ? " · " + esc(t("lives.points", { n: num(l.points) })) : "") +
            " · " + esc(t("lives.mb", { n: mb(l.mb) })) + (l.quality ? " · " + esc(l.quality) : "") + "</div></div>" +
            '<span class="dot ' + (l.ok ? "live" : "idle") + '"></span>' +
            '<button class="btn" data-watch="' + esc(l.stream) + '">' + esc(watching ? t("lives.close") : t("lives.watch")) + "</button></div>";
        });
        if (!a.lives.length && a.status === "ok") {
          any = true;
          html += '<div class="row">' + platTag(a.platform) + '<div class="grow muted">' + esc(a.login) + " · " +
            esc(t("lives.waiting")) + "</div></div>";
        }
      });
      if (!any) html += '<div class="row muted">' + esc(t("lives.waiting")) + "</div>";
      html += "</div>";
      html += '<p class="note">' + esc(t("lives.data", { today: num(Math.round(S.mbToday)), hour: num(Math.round(S.mbPerHour)) })) + "</p>";
    }
    html += "<h2>" + esc(t("lives.channels")) + '</h2><div class="card">';
    if (!S.channels || !S.channels.length) html += '<div class="row muted">' + esc(t("lives.noChannels")) + "</div>";
    (S.channels || []).slice(0, 60).forEach(function (c) {
      var st = c.live === true ? "live" : "idle";
      var label = c.live === true ? "" : c.live === false ? t("lives.offline") : t("lives.unknown");
      html += '<div class="row">' + platTag(c.platform) + '<div class="grow">' + esc(c.login) + "</div>" +
        '<span class="muted small">' + esc(label) + '</span><span class="dot ' + st + '"></span></div>';
    });
    html += "</div>";

    var player = keepPlayer ? $("player") : null;
    if (player) player.parentNode.removeChild(player);
    el.innerHTML = html;
    var slot = $("playerSlot");
    if (player && slot) slot.appendChild(player);
    else if (view.player && !player) stopPlayer();
    if (view.player && !streamExists(view.player)) stopPlayer();
  }

  function streamExists(id) {
    return (S.accounts || []).some(function (a) { return a.lives.some(function (l) { return l.stream === id; }); });
  }

  function startPlayer(id) {
    stopPlayer();
    view.player = id;
    var box = document.createElement("div");
    box.id = "player";
    box.className = "player";
    box.innerHTML = '<video muted playsinline></video><div class="bar"><span class="muted small grow" id="playerMsg">' +
      esc(t("lives.loading")) + '</span><button class="btn" id="soundBtn">' + esc(t("lives.sound")) + "</button></div>";
    var slot = $("playerSlot");
    if (slot) slot.appendChild(box);
    var video = box.querySelector("video");
    video.muted = true;
    var src = "/hls/" + encodeURIComponent(id) + "/index.m3u8";
    if (window.Hls && window.Hls.isSupported()) {
      var h = new window.Hls({ liveSyncDurationCount: 2, maxBufferLength: 10, backBufferLength: 0,
        manifestLoadingMaxRetry: 30, manifestLoadingRetryDelay: 1000, levelLoadingMaxRetry: 30 });
      view.hls = h;
      h.loadSource(src);
      h.attachMedia(video);
      h.on(window.Hls.Events.MANIFEST_PARSED, function () { video.play().catch(function () {}); });
    } else {
      video.src = src;
    }
    video.addEventListener("playing", function () { var m = $("playerMsg"); if (m) m.textContent = ""; });
    $("soundBtn").addEventListener("click", function () {
      video.muted = !video.muted;
      this.textContent = video.muted ? t("lives.sound") : t("lives.mute");
    });
  }

  function stopPlayer() {
    if (view.hls) { try { view.hls.destroy(); } catch (e) {} view.hls = null; }
    var p = $("player");
    if (p) { var v = p.querySelector("video"); if (v) { v.pause(); v.removeAttribute("src"); v.load(); } p.remove(); }
    view.player = null;
  }

  // ---------- Accounts ----------
  function renderAccounts() {
    var el = $("accounts");
    var html = "";
    if (S.twitchCode) {
      html += '<div class="card"><div>' + esc(t("acc.twitchCode")) + '</div><div class="code">' + esc(S.twitchCode) +
        '</div><div class="actions"><button class="btn primary" data-act="openActivate">' + esc(t("acc.openActivate")) +
        '</button><button class="btn" data-act="cancelTwitch">' + esc(t("acc.cancel")) + "</button></div></div>";
    } else if (S.twitchError) {
      html += '<p class="note warn">' + esc(t("acc.twitchError")) + "</p>";
    }
    if (S.kickWaiting) html += '<div class="card"><span class="spin"></span>' + esc(t("acc.kickWaiting")) + "</div>";
    html += '<div class="card">';
    if (!S.accounts || !S.accounts.length) html += '<div class="row muted">' + esc(t("acc.none")) + "</div>";
    (S.accounts || []).forEach(function (a) {
      if (view.removing === a.id) {
        html += '<div class="row"><div class="grow">' + esc(t("acc.removeConfirm", { name: a.login })) + "</div>" +
          '<button class="btn danger" data-remove-yes="' + esc(a.id) + '">' + esc(t("acc.remove")) + "</button>" +
          '<button class="btn" data-remove-no="1">' + esc(t("acc.cancel")) + "</button></div>";
        return;
      }
      var st = a.status === "checking" ? '<span class="spin"></span>' : "";
      html += '<div class="row">' + platTag(a.platform) + '<div class="grow">' + esc(a.login) + "</div>" +
        '<span class="muted small">' + st + esc(t("acc.st." + a.status)) + "</span>" +
        (a.status === "login" ? '<button class="btn primary" data-relogin="' + a.platform + '">' + esc(t("acc.relogin")) + "</button>" : "") +
        '<button class="btn" data-remove="' + esc(a.id) + '">' + esc(t("acc.remove")) + "</button></div>";
    });
    html += '</div><div class="actions"><button class="btn primary" data-act="addTwitch">' + esc(t("acc.addTwitch")) +
      '</button><button class="btn primary" data-act="addKick">' + esc(t("acc.addKick")) + "</button></div>" +
      '<p class="note">' + esc(t("acc.safe")) + "</p>";
    el.innerHTML = html;
  }

  // ---------- Bonus ----------
  var bonusBuilt = false;
  function buildBonus() {
    var el = $("bonus");
    el.innerHTML =
      '<p class="note warn" data-t="bonus.linked"></p>' +
      '<div class="card"><div class="row"><div class="grow" data-t="bonus.kind"></div><div class="seg" id="kindSeg">' +
      '<button data-kind="xp" data-t="bonus.xp"></button><button data-kind="birth" data-t="bonus.birth"></button>' +
      '<button data-kind="variant" data-t="bonus.variant"></button></div></div>' +
      '<div class="row"><div class="grow" data-t="bonus.hours"></div><input type="number" id="hours" min="1" max="100" value="5"></div>' +
      '<div class="row"><div class="grow" data-t="bonus.accounts"></div></div><div id="bonusAccounts"></div>' +
      '<div class="actions"><button class="btn primary" id="checkBtn" data-t="bonus.check"></button></div>' +
      '<div id="planBox"></div></div>' +
      '<h2 data-t="bonus.shop"></h2><div id="shopBox"></div>';
    bonusBuilt = true;
    applyStatic();
    markKind();
  }
  function markKind() {
    document.querySelectorAll("#kindSeg button").forEach(function (b) {
      b.classList.toggle("on", b.getAttribute("data-kind") === view.kind);
    });
  }
  var lastAcctKey = "";
  function renderBonusAccounts() {
    if (!bonusBuilt) buildBonus();
    var list = (S.accounts || []).filter(function (a) { return a.status === "ok"; });
    var key = lang + "|" + list.map(function (a) { return a.id; }).join(",");
    if (key === lastAcctKey) return;
    lastAcctKey = key;
    var box = $("bonusAccounts");
    if (!list.length) { box.innerHTML = '<p class="note">' + esc(t("bonus.noAccounts")) + "</p>"; return; }
    box.innerHTML = list.map(function (a) {
      if (view.picked[a.id] === undefined) view.picked[a.id] = true;
      return '<label class="check"><input type="checkbox" data-pick="' + esc(a.id) + '"' + (view.picked[a.id] ? " checked" : "") +
        ">" + platTag(a.platform) + "<span>" + esc(a.login) + "</span></label>";
    }).join("");
    renderShop();
  }
  function pickedIDs() {
    return Object.keys(view.picked).filter(function (id) {
      return view.picked[id] && (S.accounts || []).some(function (a) { return a.id === id && a.status === "ok"; });
    });
  }
  function kindName(k) { return t("bonus." + k); }

  function renderPlan() {
    var box = $("planBox");
    var p = view.plan, r = view.result, html = "";
    if (p) {
      if (!p.cost) html += '<p class="note">' + esc(t("bonus.nothing")) + "</p>";
      else {
        html += '<p class="big">' + esc(t("bonus.plan", { pts: num(p.cost), ch: p.channels })) + "</p>";
        p.accounts.forEach(function (a) {
          var line = t("bonus.planAcct", { name: a.login, h: a.hours, pts: num(a.cost) });
          if (a.hours < p.hours) line += " · " + t("bonus.short", { h: p.hours - a.hours });
          html += '<div class="muted small">' + esc(line) + "</div>";
        });
        html += '<div class="actions"><button class="btn primary" id="confirmBtn">' + esc(t("bonus.confirm")) +
          '</button><button class="btn" id="cancelPlan">' + esc(t("bonus.cancel")) + "</button></div>";
      }
    }
    if (r) {
      r.accounts.forEach(function (a) {
        html += '<div class="row"><div class="grow">' + platTag(a.platform) + " " + esc(a.login) + ": " +
          esc(t("bonus.done", { h: a.hours, pts: num(a.cost) })) + "</div></div>";
        (a.lines || []).forEach(function (l) {
          if (l.status && l.status !== "ok") html += '<div class="muted small">' + esc(t("bonus.failed", { ch: l.channel, err: l.status })) + "</div>";
        });
      });
    }
    box.innerHTML = html;
  }

  function renderShop() {
    var box = $("shopBox");
    if (!box) return;
    if (view.shopBusy) { box.innerHTML = '<div class="card"><span class="spin"></span>' + esc(t("bonus.loading")) + "</div>"; return; }
    if (!view.shop) {
      box.innerHTML = '<button class="btn" id="loadShop">' + esc(t("bonus.loadShop")) + "</button>";
      return;
    }
    var html = "", any = false;
    view.shop.forEach(function (a) {
      html += '<div class="card"><div class="row">' + platTag(a.platform) + '<div class="grow big">' + esc(a.login) + "</div></div>";
      if (a.error === "login") html += '<div class="row muted">' + esc(t("acc.st.login")) + "</div>";
      (a.channels || []).forEach(function (c) {
        any = true;
        var items = (c.items || []).map(function (it) {
          return t("bonus.item", { kind: kindName(it.kind), h: it.hours, cost: num(it.cost) });
        }).join(" · ");
        html += '<div class="row"><div class="grow"><div>' + esc(c.channel) + '</div><div class="muted small">' + esc(items) +
          "</div></div><span>" + esc(t("lives.points", { n: num(c.points) })) + "</span></div>";
      });
      html += "</div>";
    });
    if (!any) html += '<p class="note">' + esc(t("bonus.noShop")) + "</p>";
    html += '<button class="btn" id="loadShop">' + esc(t("bonus.reload")) + "</button>";
    box.innerHTML = html;
  }

  // ---------- Deck ----------
  function siteHost(u) {
    try { return new URL(u).host.replace(/^www\./, ""); } catch (e) { return u || ""; }
  }

  // cardSite checks the address typed for a card: https only; empty means
  // the Idle Tamer game.
  function cardSite(raw) {
    raw = (raw || "").trim();
    if (!raw) return "";
    if (raw.indexOf("://") < 0) raw = "https://" + raw;
    try { var u = new URL(raw); return u.protocol === "https:" && u.host ? u.href : null; } catch (e) { return null; }
  }

  function renderDeck() {
    var el = $("deck");
    if (view.renaming && el.querySelector("input")) return;
    var html = '<p class="note">' + esc(t("deck.note")) + '</p><div class="deck">';
    (S.deck || []).forEach(function (c) {
      var name = c.name || t("deck.card", { n: c.id });
      html += '<div class="card"><div class="row"><span class="dot ' + (c.open ? "ok" : "idle") + '"></span>';
      if (view.renaming === c.id) {
        html += '<div class="grow name">' + esc(name) + "</div></div>" +
          '<label class="field"><span>' + esc(t("deck.name")) + '</span><input type="text" maxlength="24" id="renameInput" value="' + esc(c.name || "") + '"></label>' +
          '<label class="field"><span>' + esc(t("deck.site")) + '</span><input type="text" maxlength="300" id="siteInput" placeholder="https://play.idletamer.com" value="' + esc(c.url || "") + '"></label>' +
          '<div class="actions"><button class="btn primary" data-rename-save="' + c.id + '">' + esc(t("deck.save")) + "</button>" +
          '<button class="btn" data-rename-cancel="1">' + esc(t("acc.cancel")) + "</button></div></div>";
        return;
      }
      html += '<div class="grow name">' + esc(name) + "</div></div>" +
        '<div class="muted small">' + esc(siteHost(c.url)) + " · " + esc(c.open ? t("deck.isOpen") : t("deck.closed")) + "</div>" +
        '<div class="actions">' + (c.open
          ? '<button class="btn" data-card-close="' + c.id + '">' + esc(t("deck.close")) + "</button>"
          : '<button class="btn primary" data-card-open="' + c.id + '">' + esc(t("deck.open")) + "</button>") +
        '<button class="btn" data-rename="' + c.id + '">' + esc(t("deck.edit")) + "</button></div></div>";
    });
    el.innerHTML = html + "</div>";
  }

  // ---------- Settings ----------
  function renderSettings() {
    var el = $("settings");
    if (view.settingsShown) {
      // refresh only the counts and errors of the sources
      (S.sources || []).forEach(function (src, i) {
        var info = $("srcInfo" + i);
        if (info) info.textContent = srcInfo(src);
      });
      return;
    }
    view.settingsShown = true;
    view.srcDraft = (S.sources || []).map(function (s) { return { kind: s.kind, on: s.on, url: s.url || "", text: s.text || "" }; });
    el.innerHTML =
      "<h2>" + esc(t("set.sources")) + '</h2><p class="note">' + esc(t("set.sourcesNote")) + '</p><div class="card" id="srcList"></div>' +
      '<div class="actions"><button class="btn primary" id="saveSources">' + esc(t("set.save")) + "</button></div>" +
      "<h2>" + esc(t("set.lives")) + '</h2><div class="card"><div class="row"><div class="seg" id="livesSeg">' +
      '<button data-lives="1">1</button><button data-lives="2">2</button></div></div>' +
      '<p class="note">' + esc(t("set.livesNote")) + "</p></div>" +
      '<div class="card"><label class="check"><input type="checkbox" id="autostart"' + (S.autostart ? " checked" : "") + ">" +
      esc(t("set.autostart")) + "</label>" +
      '<div class="row"><div class="grow">' + esc(t("set.lang")) + '</div><select id="langSel" style="width:auto">' +
      '<option value="pt">Português</option><option value="en">English</option><option value="es">Español</option></select></div></div>' +
      '<div class="actions"><button class="btn danger" id="quitBtn">' + esc(t("set.quit")) + "</button></div>" +
      '<p class="note">' + esc(t("set.version", { v: S.version })) + "</p>";
    $("langSel").value = lang;
    markLives();
    renderSources();
  }
  function markLives() {
    document.querySelectorAll("#livesSeg button").forEach(function (b) {
      b.classList.toggle("on", Number(b.getAttribute("data-lives")) === S.livesPerAccount);
    });
  }
  function srcInfo(src) {
    if (src.error) return t("set.srcError");
    return src.on ? t("set.count", { n: src.count }) : "";
  }
  function renderSources() {
    var list = $("srcList");
    var d = view.srcDraft;
    list.innerHTML = d.map(function (s, i) {
      var live = (S.sources || [])[i] || {};
      var body = "";
      if (s.kind === "mine") body = '<div class="src-body"><textarea data-src-text="' + i + '" placeholder="' + esc(t("set.mineHint")) + '">' + esc(s.text) + "</textarea></div>";
      if (s.kind === "url") body = '<div class="src-body"><input type="text" data-src-url="' + i + '" placeholder="' + esc(t("set.urlHint")) + '" value="' + esc(s.url) + '"></div>';
      return '<div class="row"><div class="order"><button data-src-up="' + i + '"' + (i === 0 ? " disabled" : "") + ' title="' + esc(t("set.up")) + '">&#9650;</button>' +
        '<button data-src-down="' + i + '"' + (i === d.length - 1 ? " disabled" : "") + ' title="' + esc(t("set.down")) + '">&#9660;</button></div>' +
        '<label class="check grow"><input type="checkbox" data-src-on="' + i + '"' + (s.on ? " checked" : "") + ">" + esc(t("set.src." + s.kind)) + "</label>" +
        '<span class="muted small" id="srcInfo' + i + '">' + esc(srcInfo(live.kind === s.kind ? live : {})) + "</span></div>" + body;
    }).join("");
  }

  function saveSettings(body, btn) {
    return busy(btn, api("POST", "/api/settings", body)).then(function () { return api("GET", "/api/state"); }).then(function (s) {
      S = s; render();
    });
  }

  // ---------- events ----------
  document.addEventListener("click", function (ev) {
    var b = ev.target.closest("button, [data-go]");
    if (!b) return;
    var a = function (name) { return b.getAttribute(name); };

    if (a("data-tab")) {
      document.querySelectorAll("nav button").forEach(function (x) { x.classList.toggle("on", x === b); });
      document.querySelectorAll(".tab").forEach(function (x) { x.classList.toggle("on", x.id === a("data-tab")); });
      return;
    }
    if (a("data-go")) { document.querySelector('nav button[data-tab="' + a("data-go") + '"]').click(); return; }
    if (a("data-watch")) {
      if (view.player === a("data-watch")) stopPlayer(); else startPlayer(a("data-watch"));
      renderLives();
      return;
    }
    switch (a("data-act")) {
      case "addTwitch": busy(b, api("POST", "/api/twitch/login", {})).then(poll); return;
      case "openActivate": busy(b, api("POST", "/api/twitch/login", {})); return;
      case "cancelTwitch": busy(b, api("POST", "/api/twitch/cancel", {})).then(poll); return;
      case "addKick": busy(b, api("POST", "/api/kick/login", {})).then(poll); return;
    }
    if (a("data-relogin")) {
      busy(b, api("POST", a("data-relogin") === "twitch" ? "/api/twitch/login" : "/api/kick/login", {})).then(poll);
      return;
    }
    if (a("data-remove")) { view.removing = a("data-remove"); renderAccounts(); return; }
    if (a("data-remove-no")) { view.removing = ""; renderAccounts(); return; }
    if (a("data-remove-yes")) {
      busy(b, api("POST", "/api/account/remove", { id: a("data-remove-yes") })).then(function () { view.removing = ""; poll(); });
      return;
    }
    if (a("data-kind")) { view.kind = a("data-kind"); view.plan = null; view.result = null; markKind(); renderPlan(); return; }
    if (b.id === "checkBtn") {
      var hours = Math.max(1, Math.min(100, parseInt($("hours").value, 10) || 1));
      $("hours").value = hours;
      view.hours = hours; view.result = null;
      busy(b, api("POST", "/api/buy/check", { kind: view.kind, hours: hours, accounts: pickedIDs() })).then(function (p) {
        view.plan = p; renderPlan();
      });
      return;
    }
    if (b.id === "cancelPlan") { view.plan = null; renderPlan(); return; }
    if (b.id === "confirmBtn") {
      var cancel = $("cancelPlan");
      if (cancel) cancel.disabled = true;
      busy(b, api("POST", "/api/buy/confirm", { kind: view.plan.kind, hours: view.plan.hours, accounts: pickedIDs() })).then(function (r) {
        view.plan = null; view.result = r; view.shop = null; renderPlan(); renderShop();
      });
      return;
    }
    if (b.id === "loadShop") {
      var fresh = !!view.shop;
      view.shopBusy = true; renderShop();
      api("GET", "/api/shop" + (fresh ? "?fresh=1" : "")).then(function (s) { view.shop = s; })
        .catch(function (e) { toast(t("err.generic", { e: e.message })); })
        .finally(function () { view.shopBusy = false; renderShop(); });
      return;
    }
    if (a("data-card-open")) { busy(b, api("POST", "/api/deck/open", { id: Number(a("data-card-open")) })).then(poll); return; }
    if (a("data-card-close")) { busy(b, api("POST", "/api/deck/close", { id: Number(a("data-card-close")) })).then(function () { setTimeout(poll, 800); }); return; }
    if (a("data-rename")) { view.renaming = Number(a("data-rename")); renderDeck(); var i = $("renameInput"); if (i) i.focus(); return; }
    if (a("data-rename-cancel")) { view.renaming = 0; renderDeck(); return; }
    if (a("data-rename-save")) {
      var id = Number(a("data-rename-save"));
      var site = cardSite($("siteInput").value);
      if (site === null) { toast(t("deck.badSite")); return; }
      saveSettings({ card: { id: id, name: $("renameInput").value, url: site } }, b).then(function () { view.renaming = 0; renderDeck(); });
      return;
    }
    if (a("data-src-up") || a("data-src-down")) {
      var i2 = Number(a("data-src-up") || a("data-src-down"));
      var j = a("data-src-up") ? i2 - 1 : i2 + 1;
      var d = view.srcDraft, tmp = d[i2]; d[i2] = d[j]; d[j] = tmp;
      renderSources();
      return;
    }
    if (b.id === "saveSources") {
      saveSettings({ sources: view.srcDraft }, b).then(function () { toast(t("set.saved"), true); view.settingsShown = false; renderSettings(); });
      return;
    }
    if (a("data-lives")) { saveSettings({ livesPerAccount: Number(a("data-lives")) }, null).then(markLives); return; }
    if (b.id === "quitBtn") { busy(b, api("POST", "/api/quit", {})); return; }
  });

  document.addEventListener("change", function (ev) {
    var el = ev.target;
    if (el.hasAttribute("data-pick")) { view.picked[el.getAttribute("data-pick")] = el.checked; view.plan = null; renderPlan(); return; }
    if (el.hasAttribute("data-src-on")) { view.srcDraft[Number(el.getAttribute("data-src-on"))].on = el.checked; return; }
    if (el.id === "autostart") {
      saveSettings({ autostart: el.checked }, null).catch(function () { el.checked = !el.checked; });
      return;
    }
    if (el.id === "langSel") {
      lang = el.value; applyStatic(); view.settingsShown = false; lastAcctKey = ""; bonusBuilt = false;
      saveSettings({ lang: el.value }, null);
      return;
    }
    if (el.id === "hours") { view.plan = null; renderPlan(); }
  });

  document.addEventListener("input", function (ev) {
    var el = ev.target;
    if (el.hasAttribute("data-src-text")) view.srcDraft[Number(el.getAttribute("data-src-text"))].text = el.value;
    if (el.hasAttribute("data-src-url")) view.srcDraft[Number(el.getAttribute("data-src-url"))].url = el.value;
  });

  lang = guessLang();
  applyStatic();
  poll();
  setInterval(poll, 2000);
})();
