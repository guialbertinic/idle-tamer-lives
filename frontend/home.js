// Home: how it is going (points today, lives, chests, games), the lives
// playing now and the latest activity.
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var st = { player: null, hls: null, muted: true };

  function counts(S) {
    var c = { accts: (S.accounts || []).length, lives: 0, twitch: 0, kick: 0, games: 0 };
    (S.accounts || []).forEach(function (a) { c.lives += a.lives.length; c[a.platform] += a.lives.length; });
    (S.deck || []).forEach(function (d) { if (d.open) c.games++; });
    c.on = (S.games || []).filter(function (g) { return g.running; }).length;
    return c;
  }

  function tile(icon, cls, label, value, sub) {
    return '<div class="tile-stat ' + cls + '"><div class="label">' + I.icon(icon) + esc(label) + "</div>" +
      '<div class="value">' + esc(value) + '</div><div class="sub">' + esc(sub) + "</div></div>";
  }

  function hero(S) {
    var c = counts(S), s = S.stats || {}, today = s.today || {};
    var title = S.status === "ok" ? t("home.allOk") : S.status === "login" ? t("home.needLogin") : t("home.nobody");
    var sub = t("home.summary", { a: c.accts, l: c.lives, g: c.games });
    return '<div class="hero ' + esc(S.status) + '"><div class="hero-text"><h2>' + esc(title) + "</h2><p>" + esc(sub) + "</p></div>" +
      '<div class="hero-tiles">' +
      tile("tv", "twitch", "Twitch", "+" + I.num(s.twitch || 0), t("home.livesPts", { n: c.twitch })) +
      tile("tv", "kick", "Kick", "+" + I.num(s.kick || 0), t("home.livesPts", { n: c.kick })) +
      tile("chest", "", t("home.chests"), I.num(today.chests || 0), t("home.today")) +
      tile("clock", "", t("home.watched"), I.dur(today.minutes), t("home.today")) +
      tile("game", "", t("nav.games"), c.on + " / " + (S.games || []).length, t("home.gamesOn")) +
      "</div></div>";
  }

  function onboarding() {
    return '<div class="card onb"><div class="lead">' + esc(t("onb.title")) + '</div><ol class="steps">' +
      "<li>" + esc(t("onb.1")) + "</li><li>" + esc(t("onb.2")) + "</li><li>" + esc(t("onb.3")) + "</li></ol>" +
      '<button class="btn primary" data-go="accounts">' + esc(t("onb.cta")) + "</button></div>";
  }

  function liveCard(a, l) {
    var on = st.player === l.stream;
    var media = on
      ? '<div class="media"><div class="player-slot" data-slot="' + esc(l.stream) + '"></div><div class="ctrl">' +
        '<button class="btn small" data-sound="1">' + I.icon(st.muted ? "mute" : "sound") + esc(st.muted ? t("live.sound") : t("live.mute")) + "</button>" +
        '<button class="btn small" data-watch="' + esc(l.stream) + '">' + I.icon("x") + esc(t("live.hide")) + "</button></div></div>"
      : '<button class="media ph" data-watch="' + esc(l.stream) + '"><span class="play">' + I.icon("play") + "</span>" +
        "<span>" + esc(t("live.watchLive")) + "</span></button>";
    var pts = l.points != null ? I.num(l.points) : "…";
    return '<div class="card live ' + a.platform + '">' + media +
      '<div class="body">' + I.avatar(a.platform, l.channel, l.avatar) +
      '<div class="grow"><div class="name ellip">' + esc(l.channel) + "</div>" +
      '<div class="meta ellip">' + esc(t("live.as", { name: a.login })) + "</div></div>" +
      '<div class="pts"><b>' + esc(pts) + "</b>" + (l.today ? '<span class="gain">+' + esc(I.num(l.today)) + "</span>" : "<span>" + esc(t("live.pts")) + "</span>") + "</div></div>" +
      '<div class="foot"><span class="dot ' + (l.ok ? "live" : "") + '"></span>' +
      '<span class="muted small grow ellip">' + esc(l.quality || "…") + " · " + esc(I.dur(l.minutes)) + " · " + esc(I.mb(l.mb)) + " MB</span>" +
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

  function recent(S) {
    var ev = ((S.stats || {}).activity || []).slice(0, 6);
    var html = '<div class="sec-head"><h2>' + esc(t("nav.activity")) + '</h2><button class="link-btn" data-go="activity">' +
      esc(t("home.seeAll")) + "</button></div>";
    if (!ev.length) return html + '<div class="card muted">' + esc(t("act.empty")) + "</div>";
    return html + '<div class="card feed compact">' + ev.map(I.eventRow).join("") + "</div>";
  }

  function render(S) {
    var el = I.$("home");
    var html;
    if (!S.accounts || !S.accounts.length) {
      html = hero(S) + '<div class="dash"><div class="dash-main">' + onboarding() + '</div><aside class="dash-side">' + recent(S) + "</aside></div>";
    } else {
      var cards = "";
      S.accounts.forEach(function (a) {
        if (a.lives.length) a.lives.forEach(function (l) { cards += liveCard(a, l); });
        else cards += acctNote(a);
      });
      html = hero(S) + '<div class="dash"><div class="dash-main"><div class="sec-head"><h2>' + esc(t("home.livesNow")) +
        '</h2><button class="link-btn" data-go="channels">' + esc(t("home.allChannels")) + "</button></div>" +
        '<div class="lives">' + cards + "</div></div>" +
        '<aside class="dash-side">' + recent(S) + "</aside></div>";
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
    return false;
  }

  I.views.home = { render: render, click: click };
})();
