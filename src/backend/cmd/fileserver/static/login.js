(function () {
  "use strict";
  var t = PV.t;
  PV.wireChrome();
  document.title = t("product") + " · ProxVN";

  var form = document.getElementById("loginForm");
  var user = document.getElementById("username");
  var pass = document.getElementById("password");
  var btn = document.getElementById("loginBtn");
  var box = document.getElementById("error");
  var boxText = document.getElementById("errorText");
  var reveal = document.getElementById("reveal");

  // Focus the first empty field (username is pre-filled with the CLI default).
  (user.value ? pass : user).focus();

  reveal.addEventListener("click", function () {
    var show = pass.type === "password";
    pass.type = show ? "text" : "password";
    reveal.setAttribute("aria-pressed", show ? "true" : "false");
    reveal.setAttribute("aria-label", t(show ? "hide_pw" : "show_pw"));
    reveal.querySelector("use").setAttribute("href", "/assets/icons.svg#" + (show ? "eye-off" : "eye"));
    pass.focus();
  });

  function showError(msg) {
    boxText.textContent = msg;
    box.hidden = false;
    box.classList.remove("shake");
    void box.offsetWidth; // restart animation
    box.classList.add("shake");
  }

  form.addEventListener("submit", function (e) {
    e.preventDefault();
    if (btn.disabled) return;
    if (!user.value.trim()) { user.focus(); return; }
    if (!pass.value) { pass.focus(); return; }
    box.hidden = true;
    btn.classList.add("busy");
    btn.disabled = true;
    form.setAttribute("aria-busy", "true");
    btn.firstElementChild.textContent = t("signing");

    var body = "username=" + encodeURIComponent(user.value.trim()) + "&password=" + encodeURIComponent(pass.value);
    PV.request("/api/login", {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      credentials: "same-origin",
      body: body
    }).then(function (r) {
      if (r.ok) { location.replace("/browse"); return; }
      showError(t("bad_cred"));
      pass.value = "";
      pass.focus();
    }).catch(function () {
      showError(t("net_err"));
    }).then(function () {
      btn.classList.remove("busy");
      btn.disabled = false;
      form.removeAttribute("aria-busy");
      btn.firstElementChild.textContent = t("signin");
    });
  });
})();
