// Home: what is being watched right now, the points and the channel queue.
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var st = { player: null, hls: null, muted: true, allChannels: false };

  function stats(S) {
    var lives = 0;
    (S.accounts || []).forEach(function (a) { lives += a.lives.length; });
    return '<div class="stats">' +
      stat(t("home.lives"), I.num(lives)) +
      stat(t("home.today"), t("home.mb", { n: I.num(Math.round(S.mbToday)) })) +
      stat(t("home.rate"), t("home.mbh", { n: I.num(Math.round(S.mbPerHour)) })) +
      "</div>";
  }
  function stat(label, value) {
    return '<div class="stat"><div class="label">' + esc(label) + '</div><div class="value">' + esc(value) + "</div></div>";
  }

  function onboarding() {
    return '<div class="card"><div class="lead">' + esc(t("onb.title")) + '</div><ol class="steps">' +
      "<li>" + esc(t("onb.1")) + "</li><li>" + esc(t("onb.2")) + "</li><li>" + esc(t("onb.3")) + "</li></ol>" +
      '<button class="btn primary block" data-go="accounts">' + esc(t("onb.cta")) + "</button></div>";
  }

  function liveCard(a, l) {
    var on = st.player === l.stream;
    var pts = l.points != null ? I.num(l.points) : "…";
    var media = on
      ? '<div class="media"><div class="player-slot" data-slot="' + esc(l.stream) + '"></div><div class="ctrl">' +
        '<button class="btn small" data-sound="1">' + I.icon(st.muted ? "mute" : "sound") + esc(st.muted ? t("live.sound") : t("live.mute")) + "</button>" +
        '<button class="btn small" data-watch="' + esc(l.stream) + '">' + I.icon("x") + esc(t("live.hide")) + "</button></div></div>"
      : '<button class="media ph" data-watch="' + esc(l.stream) + '"><span class="play">' + I.icon("play") + "</span>" +
        "<span>" + esc(t("live.watchLive")) + "</span></button>";
    return '<div class="card live ' + a.platform + '">' + media +
      '<div class="body">' + I.plat(a.platform) +
      '<div class="grow"><div class="name ellip">' + esc(l.channel) + "</div>" +
      '<div class="meta ellip">' + esc(t("live.as", { name: a.login })) + "</div></div>" +
      '<div class="pts"><b>' + esc(pts) + "</b><span>" + esc(t("live.pts")) + "</span></div></div>" +
      '<div class="foot"><span class="dot ' + (l.ok ? "live" : "") + '"></span>' +
      '<span class="muted small grow ellip">' + esc(l.quality || "…") + " · " + esc(t("live.min", { n: l.minutes })) +
      " · " + esc(I.mb(l.mb)) + " MB</span>" +
      (on ? "" : '<button class="btn small narrow-only" data-watch="' + esc(l.stream) + '">' + I.icon("eye") + esc(t("live.watch")) + "</button>") +
      "</div></div>";
  }

  function acctNote(a) {
    if (a.status === "login") {
      return '<div class="card note-card">' + I.plat(a.platform) + '<div class="grow"><b class="ellip">' + esc(a.login) +
        "</b><br>" + esc(t("live.relogin")) + '</div><button class="btn primary small" data-relogin="' + a.platform + '">' +
        esc(t("acc.relogin")) + "</button></div>";
    }
    var msg = a.status === "checking" ? '<span class="spin"></span> ' + esc(t("live.checking")) : esc(t("live.waiting"));
    return '<div class="card note-card">' + I.plat(a.platform) + '<div class="grow"><b class="ellip">' + esc(a.login) +
      "</b><br>" + msg + "</div></div>";
  }

  function channels(S) {
    var list = (S.channels || []).slice().sort(function (x, y) { return (y.live === true) - (x.live === true); });
    var live = list.filter(function (c) { return c.live === true; }).length;
    var html = "<h2>" + esc(t("ch.title")) + '<span class="count">' + esc(t("ch.count", { live: live, n: list.length })) + "</span></h2>";
    if (!list.length) return html + '<div class="card muted">' + esc(t("ch.empty")) + "</div>";
    var shown = st.allChannels ? list.slice(0, 200) : list.slice(0, 6);
    html += '<div class="card">' + shown.map(function (c) {
      var label = c.live === true ? t("ch.live") : c.live === false ? t("ch.offline") : t("ch.unknown");
      return '<div class="chan">' + I.plat(c.platform, true) + '<span class="grow ellip">' + esc(c.login) + "</span>" +
        '<span class="st' + (c.live === true ? " on" : "") + '">' + esc(label) + "</span></div>";
    }).join("");
    if (list.length > 6) html += '<button class="link-btn" data-all-ch="1">' + esc(st.allChannels ? t("ch.less") : t("ch.all", { n: list.length })) + "</button>";
    return html + "</div>";
  }

  function render(S) {
    var el = I.$("home");
    var html = "";
    if (!S.accounts || !S.accounts.length) {
      html = '<div class="dash"><div class="dash-main">' + onboarding() + '</div><aside class="dash-side">' + channels(S) + "</aside></div>";
    } else {
      var cards = "";
      S.accounts.forEach(function (a) {
        if (a.lives.length) a.lives.forEach(function (l) { cards += liveCard(a, l); });
        else cards += acctNote(a);
      });
      html = '<div class="dash"><div class="dash-main">' + stats(S) + '<div class="lives">' + cards + "</div></div>" +
        '<aside class="dash-side">' + channels(S) + "</aside></div>";
    }
    if (el.__html === html) return;
    var player = I.$("player");
    if (player) player.remove();
    I.setHTML(el, html);
    var slot = st.player && el.querySelector('[data-slot="' + cssEsc(st.player) + '"]');
    if (slot && player) slot.appendChild(player);
    else if (st.player && !streamExists(S, st.player)) stopPlayer();
    else if (slot && !player) startPlayer(st.player, slot);
  }
  function cssEsc(s) { return String(s).replace(/["\\]/g, "\\$&"); }

  function streamExists(S, id) {
    return (S.accounts || []).some(function (a) { return a.lives.some(function (l) { return l.stream === id; }); });
  }

  function startPlayer(id, slot) {
    var box = document.createElement("div");
    box.id = "player";
    box.className = "player";
    box.innerHTML = '<video playsinline></video><div class="msg" id="playerMsg">' + esc(t("live.loading")) + "</div>";
    slot.appendChild(box);
    var video = box.querySelector("video");
    video.muted = st.muted;
    var src = "/hls/" + encodeURIComponent(id) + "/index.m3u8";
    if (window.Hls && window.Hls.isSupported()) {
      var h = new window.Hls({ liveSyncDurationCount: 2, maxBufferLength: 10, backBufferLength: 0,
        manifestLoadingMaxRetry: 30, manifestLoadingRetryDelay: 1000, levelLoadingMaxRetry: 30 });
      st.hls = h;
      h.loadSource(src);
      h.attachMedia(video);
      h.on(window.Hls.Events.MANIFEST_PARSED, function () { video.play().catch(function () {}); });
    } else {
      video.src = src;
    }
    video.addEventListener("playing", function () { var m = I.$("playerMsg"); if (m) m.remove(); });
  }

  function stopPlayer() {
    if (st.hls) { try { st.hls.destroy(); } catch (e) {} st.hls = null; }
    var p = I.$("player");
    if (p) { var v = p.querySelector("video"); if (v) { v.pause(); v.removeAttribute("src"); v.load(); } p.remove(); }
    st.player = null;
  }

  function click(b, a) {
    if (a("data-watch")) {
      var id = a("data-watch");
      var was = st.player;
      stopPlayer();
      if (was !== id) st.player = id;
      I.$("home").__html = "";
      render(I.S);
      return true;
    }
    if (a("data-sound")) {
      st.muted = !st.muted;
      var v = document.querySelector("#player video");
      if (v) v.muted = st.muted;
      I.$("home").__html = "";
      render(I.S);
      return true;
    }
    if (a("data-all-ch")) { st.allChannels = !st.allChannels; render(I.S); return true; }
    return false;
  }

  I.views.home = { render: render, click: click };
})();
