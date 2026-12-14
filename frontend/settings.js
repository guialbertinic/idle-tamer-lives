// Settings: start with Windows, language, updates and quitting.
(function () {
  "use strict";
  var I = window.ITL, t = I.t, esc = I.esc;
  var st = { built: "" };

  function sw(id, on) {
    return '<label class="switch"><input type="checkbox" id="' + id + '"' + (on ? " checked" : "") + '><span class="track"></span></label>';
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
    st.built = I.lang;
    I.$("settings").innerHTML =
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
  }

  function render(S, shown) {
    if (st.built !== I.lang) { if (!shown) return; build(); }
    updates();
    var auto = I.$("sAuto");
    if (auto && document.activeElement !== auto) auto.checked = S.autostart;
  }

  function save(body, btn) {
    return I.busy(btn, I.api("POST", "/api/settings", body)).then(I.refresh);
  }

  function click(b, a) {
    if (a("data-upd-check")) { I.busy(b, I.api("POST", "/api/update/check", {})).then(I.refresh, I.refresh); return true; }
    if (a("data-upd-install")) { I.installUpdate(b); return true; }
    if (b.id === "sQuit") { I.busy(b, I.api("POST", "/api/quit", {})); return true; }
    return false;
  }

  function change(el) {
    if (el.id === "sAuto") { save({ autostart: el.checked }, null).catch(function () { el.checked = !el.checked; }); return true; }
    if (el.id === "sLang") { I.setLang(el.value); save({ lang: el.value }, null); return true; }
    return false;
  }

  I.views.settings = {
    render: render, click: click, change: change,
    reset: function () { st.built = ""; }
  };
})();
