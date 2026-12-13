// Settings: channel lists and their order, lives per account, start with
// Windows, language, updates and quitting.
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var st = { draft: null, built: "" };

  function sw(id, on) {
    return '<label class="switch"><input type="checkbox" id="' + id + '"' + (on ? " checked" : "") + '><span class="track"></span></label>';
  }

  function srcInfo(src) {
    if (!src) return "";
    if (src.error) return t("set.srcError");
    return src.on ? t(src.count === 1 ? "set.count1" : "set.count", { n: src.count }) : "";
  }

  function sources() {
    var d = st.draft;
    I.$("sList").innerHTML = d.map(function (s, i) {
      var extra = "";
      if (s.kind === "mine") extra = '<div class="extra"><textarea data-src-text="' + i + '" placeholder="twitch.tv/…&#10;kick.com/…">' + esc(s.text) + "</textarea></div>";
      if (s.kind === "url") extra = '<div class="extra"><input type="text" data-src-url="' + i + '" placeholder="https://…" value="' + esc(s.url) + '"></div>';
      return '<div class="src"><div class="order">' +
        '<button data-src-up="' + i + '"' + (i === 0 ? " disabled" : "") + ' title="' + esc(t("set.up")) + '">' + I.icon("up") + "</button>" +
        '<button data-src-down="' + i + '"' + (i === d.length - 1 ? " disabled" : "") + ' title="' + esc(t("set.down")) + '">' + I.icon("down") + "</button></div>" +
        '<div class="grow"><div class="row"><div class="grow"><div class="title">' + esc(t("set.src." + s.kind)) + "</div>" +
        '<div class="desc">' + esc(t("set.src." + s.kind + "Note")) + "</div>" +
        '<div class="desc" data-src-info="' + s.kind + '"></div></div>' +
        '<label class="switch"><input type="checkbox" data-src-on="' + i + '"' + (s.on ? " checked" : "") + '><span class="track"></span></label></div>' +
        extra + "</div></div>";
    }).join("");
    infos();
  }

  function infos() {
    (I.S.sources || []).forEach(function (src) {
      var el = document.querySelector('[data-src-info="' + src.kind + '"]');
      if (el) el.textContent = srcInfo(src);
    });
  }

  function updates() {
    var u = I.S.update || {};
    var line, btn = "";
    if (!u.on) line = t("set.noUpdates");
    else if (u.busy) line = '<span class="spin"></span> ' + esc(t("set.checking"));
    else if (u.version) {
      line = esc(t("upd.ready", { v: u.version }));
      btn = '<button class="btn primary small" data-upd-install="1">' + I.icon("download") + esc(t("upd.install")) + "</button>";
    } else if (u.error === "check") line = esc(t("set.checkFailed"));
    else if (u.error === "install") line = esc(t("upd.failed"));
    else line = u.checked ? esc(t("set.upToDate")) : "";
    if (u.on && !u.version) btn = '<button class="btn small" data-upd-check="1"' + (u.busy ? " disabled" : "") + ">" + I.icon("refresh") + esc(t("set.check")) + "</button>";
    if (!u.on) line = esc(line);
    I.setHTML(I.$("sUpd"), '<div class="grow"><div class="title">' + esc(t("set.version", { v: I.S.version })) + '</div><div class="desc">' +
      line + "</div></div>" + btn);
  }

  function build() {
    var S = I.S;
    st.draft = (S.sources || []).map(function (s) { return { kind: s.kind, on: s.on, url: s.url || "", text: s.text || "" }; });
    st.built = I.lang;
    I.$("settings").innerHTML =
      '<div class="lead">' + esc(t("set.title")) + "</div>" +
      "<h2>" + esc(t("set.channels")) + '</h2><p class="sub">' + esc(t("set.channelsNote")) + "</p>" +
      '<div class="card" id="sList"></div>' +
      '<div class="actions end" style="margin-top:0"><button class="btn primary" id="sSave">' + esc(t("set.save")) + "</button></div>" +
      "<h2>" + esc(t("set.watch")) + '</h2><div class="card"><div class="set-row"><div class="grow"><div class="title">' + esc(t("set.lives")) +
      '</div><div class="desc">' + esc(t("set.livesNote")) + '</div></div><div class="seg" id="sLives">' +
      '<button data-lives="1">1</button><button data-lives="2">2</button></div></div></div>' +
      "<h2>" + esc(t("set.app")) + '</h2><div class="card">' +
      '<div class="set-row"><div class="grow"><div class="title">' + esc(t("set.autostart")) + '</div><div class="desc">' +
      esc(t("set.autostartNote")) + "</div></div>" + sw("sAuto", S.autostart) + "</div>" +
      '<div class="set-row"><div class="grow"><div class="title">' + esc(t("set.lang")) + '</div></div><select id="sLang">' +
      '<option value="pt">Português</option><option value="en">English</option><option value="es">Español</option></select></div></div>' +
      "<h2>" + esc(t("set.updates")) + '</h2><div class="card"><div class="set-row" id="sUpd"></div></div>' +
      '<div class="card" style="margin-top:22px"><div class="set-row"><div class="grow"><div class="title">' + esc(t("set.quit")) +
      '</div><div class="desc">' + esc(t("set.quitNote")) + '</div></div><button class="btn danger" id="sQuit">' + I.icon("power") +
      esc(t("set.quit")) + "</button></div></div>";
    I.$("sLang").value = I.lang;
    sources();
  }

  function lives() {
    document.querySelectorAll("#sLives button").forEach(function (b) {
      b.classList.toggle("on", Number(b.getAttribute("data-lives")) === I.S.livesPerAccount);
    });
  }

  function render(S, shown) {
    if (st.built !== I.lang || !st.draft) { if (!shown) return; build(); }
    infos();
    lives();
    updates();
    var auto = I.$("sAuto");
    if (auto && document.activeElement !== auto) auto.checked = S.autostart;
  }

  function save(body, btn) {
    return I.busy(btn, I.api("POST", "/api/settings", body)).then(I.refresh);
  }

  function click(b, a) {
    if (a("data-src-up") || a("data-src-down")) {
      var i = Number(a("data-src-up") || a("data-src-down"));
      var j = a("data-src-up") ? i - 1 : i + 1;
      var d = st.draft, tmp = d[i]; d[i] = d[j]; d[j] = tmp;
      sources();
      return true;
    }
    if (b.id === "sSave") {
      save({ sources: st.draft }, b).then(function () { I.toast(t("set.saved"), true); });
      return true;
    }
    if (a("data-lives")) { save({ livesPerAccount: Number(a("data-lives")) }, null); return true; }
    if (a("data-upd-check")) { I.busy(b, I.api("POST", "/api/update/check", {})).then(I.refresh, I.refresh); return true; }
    if (a("data-upd-install")) { I.installUpdate(b); return true; }
    if (b.id === "sQuit") { I.busy(b, I.api("POST", "/api/quit", {})); return true; }
    return false;
  }

  function change(el) {
    if (el.hasAttribute("data-src-on")) { st.draft[Number(el.getAttribute("data-src-on"))].on = el.checked; return true; }
    if (el.id === "sAuto") { save({ autostart: el.checked }, null).catch(function () { el.checked = !el.checked; }); return true; }
    if (el.id === "sLang") { I.setLang(el.value); save({ lang: el.value }, null); return true; }
    return false;
  }

  function input(el) {
    if (el.hasAttribute("data-src-text")) st.draft[Number(el.getAttribute("data-src-text"))].text = el.value;
    if (el.hasAttribute("data-src-url")) st.draft[Number(el.getAttribute("data-src-url"))].url = el.value;
  }

  I.views.settings = {
    render: render, click: click, change: change, input: input,
    reset: function () { st.built = ""; st.draft = null; }
  };
})();
