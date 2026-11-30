/* ProxVN public site: theme, nav, copy, install tabs, terminal demo,
   live stats, ads/sponsor/announcement loaded from /api/public/site. */
(function () {
  "use strict";
  var VI = (document.documentElement.lang || "").indexOf("vi") === 0;
  var t = function (en, vi) { return VI ? vi : en; };
  var $ = function (s, r) { return (r || document).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || document).querySelectorAll(s)); };
  var store = {
    get: function (k) { try { return localStorage.getItem(k); } catch (e) { return null; } },
    set: function (k, v) { try { localStorage.setItem(k, v); } catch (e) {} }
  };

  // ---- Theme ----
  var root = document.documentElement;
  var saved = store.get("pv-theme");
  if (saved === "light" || saved === "dark") root.setAttribute("data-theme", saved);
  function currentTheme() {
    var t = root.getAttribute("data-theme");
    if (t) return t;
    return window.matchMedia && matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  }
  $$("[data-theme-toggle]").forEach(function (b) {
    b.addEventListener("click", function () {
      var next = currentTheme() === "dark" ? "light" : "dark";
      root.setAttribute("data-theme", next);
      store.set("pv-theme", next);
    });
  });

  // ---- Mobile nav ----
  var menuBtn = $("[data-menu]"), mobile = $(".mobile-nav");
  if (menuBtn && mobile) {
    menuBtn.addEventListener("click", function () {
      var open = mobile.classList.toggle("open");
      menuBtn.setAttribute("aria-expanded", open ? "true" : "false");
    });
  }

  // ---- Toast + copy ----
  var toastEl;
  function toast(msg) {
    if (!toastEl) { toastEl = document.createElement("div"); toastEl.className = "toast"; toastEl.setAttribute("role", "status"); document.body.appendChild(toastEl); }
    toastEl.textContent = msg; toastEl.classList.add("show");
    clearTimeout(toastEl._t); toastEl._t = setTimeout(function () { toastEl.classList.remove("show"); }, 1600);
  }
  function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(text);
    return new Promise(function (res) {
      var ta = document.createElement("textarea"); ta.value = text; ta.style.position = "fixed"; ta.style.opacity = "0";
      document.body.appendChild(ta); ta.select(); try { document.execCommand("copy"); } catch (e) {} ta.remove(); res();
    });
  }
  document.addEventListener("click", function (e) {
    var b = e.target.closest("[data-copy]");
    if (!b) return;
    var target = b.getAttribute("data-copy");
    var text = target ? (($(target) || {}).textContent || target) : (b.previousElementSibling || {}).textContent;
    copyText((text || "").trim()).then(function () {
      b.classList.add("done"); var old = b.innerHTML; b.innerHTML = t("Copied", "Đã chép");
      toast(t("Copied to clipboard", "Đã sao chép vào clipboard"));
      setTimeout(function () { b.classList.remove("done"); b.innerHTML = old; }, 1400);
    });
  });
  // Copy buttons on every docs code block.
  $$(".prose pre").forEach(function (pre) {
    if (pre.querySelector(".copy")) return;
    var b = document.createElement("button");
    b.className = "copy"; b.type = "button"; b.textContent = "Copy";
    b.style.cssText = "position:absolute;top:8px;right:8px;background:rgba(255,255,255,.06);color:#cfd6e6;border-color:rgba(255,255,255,.12)";
    b.addEventListener("click", function () {
      var code = pre.querySelector("code") || pre;
      var txt = code.textContent.split("\n").filter(function (l) { return l.trim().indexOf("#") !== 0; }).join("\n").trim();
      copyText(txt).then(function () { b.textContent = t("Copied", "Đã chép"); setTimeout(function () { b.textContent = "Copy"; }, 1300); });
    });
    pre.appendChild(b);
  });

  // ---- Generic tabs ([data-tabs] with buttons [data-tab] and panels [data-panel]) ----
  $$("[data-tabs]").forEach(function (group) {
    var tabs = $$("[data-tab]", group);
    function select(id) {
      tabs.forEach(function (t) { t.setAttribute("aria-selected", t.getAttribute("data-tab") === id ? "true" : "false"); });
      $$("[data-panel]", group).forEach(function (p) { p.hidden = p.getAttribute("data-panel") !== id; });
    }
    tabs.forEach(function (t) { t.addEventListener("click", function () { select(t.getAttribute("data-tab")); }); });
    // Pre-select by OS
    var ua = navigator.userAgent || "";
    var os = /Windows/i.test(ua) ? "win" : /Mac/i.test(ua) ? "mac" : /Android/i.test(ua) ? "android" : "linux";
    if (group.hasAttribute("data-os") && $('[data-tab="' + os + '"]', group)) select(os);
    else if (tabs[0]) select(tabs[0].getAttribute("data-tab"));
  });

  // ---- Terminal demo ----
  var term = $("[data-term]");
  if (term) {
    var H = "__HTTP_DOMAIN__", T = "__TUNNEL_HOST__";
    var scenes = {
      http: [
        ["$ ", "c1"], ["proxvn http 3000", ""], ["\n"],
        ["✓ ", "ok"], [t("Connected to ", "Đã kết nối ") + "tunnel.__SITE_DOMAIN__ (18 ms)\n", "cm"],
        ["  Public URL : ", "cm"], ["https://myapp." + H + "\n", "c2"],
        ["  Forwarding : ", "cm"], ["localhost:3000\n", ""],
        [t("  Protocol   : ", "  Giao thức  : "), "cm"], ["HTTP/1.1 · WebSocket · SSE\n\n", ""],
        ["GET  /            200  12ms\n", "cm"], ["POST /api/webhook  200  31ms\n", "cm"]
      ],
      ssh: [
        ["$ ", "c1"], ["proxvn tcp 22", ""], ["\n"],
        ["✓ ", "ok"], [t("Connected (21 ms)\n", "Đã kết nối (21 ms)\n"), "cm"],
        ["  Public     : ", "cm"], [T + ":14532\n", "c2"],
        ["  Forwarding : ", "cm"], ["localhost:22\n\n", ""],
        [t("# From any other machine:\n", "# Từ máy khác:\n"), "cm"], ["$ ", "c1"], ["ssh user@" + T + " -p 14532\n", ""]
      ],
      game: [
        ["$ ", "c1"], ["proxvn udp 19132", ""], ["\n"],
        ["✓ ", "ok"], [t("UDP channel ready (AES-GCM encrypted)\n", "UDP control sẵn sàng (mã hóa AES-GCM)\n"), "cm"],
        ["  Public     : ", "cm"], [T + ":17021", "c2"], [" (UDP)\n", "cm"],
        ["  Forwarding : ", "cm"], ["localhost:19132\n\n", ""],
        [t("Friends join via Minecraft → Add Server → ", "Bạn bè vào Minecraft → Add Server → "), "cm"], [T + ":17021\n", "c3"]
      ],
      share: [
        ["$ ", "c1"], [t("proxvn share ./docs", "proxvn share ./tai-lieu"), ""], ["\n"],
        [t("Generated password: ", "Mật khẩu được tạo tự động: "), "cm"], ["k7mq2xh9ta\n", "c3"],
        ["  Web UI : ", "cm"], ["https://f3k9zt." + H + "\n", "c2"],
        ["  WebDAV : ", "cm"], ["https://f3k9zt." + H + "/webdav\n\n", ""],
        [t("Send the link + password and you're done.\n", "Gửi link + mật khẩu cho người nhận là xong.\n"), "cm"]
      ]
    };
    var pre = $("pre", term), timer = null;
    var reduce = window.matchMedia && matchMedia("(prefers-reduced-motion: reduce)").matches;
    function play(name) {
      clearTimeout(timer);
      $$("[data-scene]", term).forEach(function (b) { b.setAttribute("aria-selected", b.getAttribute("data-scene") === name ? "true" : "false"); });
      var parts = scenes[name] || scenes.http, i = 0, j = 0;
      pre.innerHTML = "";
      var cur = document.createElement("span"); cur.className = "cursor";
      function span(cls) { var s = document.createElement("span"); if (cls) s.className = cls; pre.insertBefore(s, cur); return s; }
      pre.appendChild(cur);
      if (reduce) { parts.forEach(function (p) { span(p[1]).textContent = p[0]; }); return; }
      var el = span(parts[0][1]);
      (function tick() {
        if (i >= parts.length) return;
        var txt = parts[i][0];
        var typing = i === 1; // type the command, print the rest
        if (typing) {
          el.textContent += txt.charAt(j++);
          if (j >= txt.length) { i++; j = 0; if (i < parts.length) el = span(parts[i][1]); timer = setTimeout(tick, 380); return; }
          timer = setTimeout(tick, 42);
        } else {
          el.textContent = txt; i++;
          if (i < parts.length) el = span(parts[i][1]);
          timer = setTimeout(tick, i < 3 ? 120 : 160);
        }
      })();
    }
    $$("[data-scene]", term).forEach(function (b) { b.addEventListener("click", function () { play(b.getAttribute("data-scene")); }); });
    if ("IntersectionObserver" in window) {
      var started = false;
      new IntersectionObserver(function (es) { if (!started && es[0].isIntersecting) { started = true; play("http"); } }).observe(term);
    } else play("http");
  }

  // ---- Live stats ----
  var statEls = $$("[data-stat]");
  var statusEls = $$("[data-status]");
  if (statEls.length || statusEls.length) {
    fetch("/api/public/stats", { credentials: "omit" }).then(function (r) { return r.ok ? r.json() : null; }).then(function (d) {
      if (!d) throw new Error("offline");
      statEls.forEach(function (el) {
        var k = el.getAttribute("data-stat"), v = k.split(".").reduce(function (o, p) { return o && o[p]; }, d);
        if (k === "uptime_seconds") v = fmtUptime(v);
        if (v !== undefined && v !== null) el.textContent = v;
      });
      statusEls.forEach(function (el) { el.textContent = t("All systems operational · ", "Server đang hoạt động · ") + d.tunnels + t(" tunnels online", " tunnel online"); });
    }).catch(function () {
      statusEls.forEach(function (el) { el.textContent = t("Server status unavailable", "Không lấy được trạng thái server"); var dot = el.previousElementSibling; if (dot) dot.classList.add("off"); });
    });
  }
  function fmtUptime(s) {
    s = Math.floor(s || 0);
    var d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600);
    return d > 0 ? d + t("d ", " ngày ") + h + t("h", " giờ") : h + t("h ", " giờ ") + Math.floor(s % 3600 / 60) + t("m", " phút");
  }

  // ---- Site config: announcement, sponsor, ads, analytics ----
  fetch("/api/public/site", { credentials: "omit" }).then(function (r) { return r.ok ? r.json() : null; }).then(function (cfg) {
    if (!cfg) return;
    var an = cfg.announcement, bar = $(".announce");
    if (an && an.active && an.text && bar) {
      bar.textContent = "";
      var t = document.createElement(an.url ? "a" : "span"); t.textContent = an.text;
      if (an.url) { t.href = an.url; t.rel = "noopener"; }
      bar.appendChild(t); bar.classList.add("show"); if (an.level) bar.classList.add(an.level);
    }
    var sp = cfg.sponsor;
    if (sp && sp.active && sp.text) {
      $$(".sponsor").forEach(function (el) {
        el.innerHTML = "";
        var tag = document.createElement("span"); tag.className = "tag"; tag.textContent = sp.label || t("Sponsor", "Tài trợ");
        var a = document.createElement(sp.url ? "a" : "span"); a.textContent = sp.text;
        if (sp.url) { a.href = sp.url; a.rel = "sponsored noopener"; a.target = "_blank"; }
        el.appendChild(tag); el.appendChild(a); el.classList.add("on");
      });
    }
    $$("[data-donate]").forEach(function (el) { if (cfg.donate_url) { el.href = cfg.donate_url; el.hidden = false; } });
    $$("[data-abuse-email]").forEach(function (el) { if (cfg.abuse_email) { el.textContent = cfg.abuse_email; el.href = "mailto:" + cfg.abuse_email; } });
    $$("[data-contact-email]").forEach(function (el) { if (cfg.contact_email) { el.textContent = cfg.contact_email; el.href = "mailto:" + cfg.contact_email; } });

    if (cfg.ads && cfg.ads.client && /^ca-pub-\d+$/.test(cfg.ads.client)) loadAds(cfg.ads);
    if (cfg.analytics_id && /^G-[A-Z0-9]+$/.test(cfg.analytics_id)) loadGA(cfg.analytics_id);
  }).catch(function () {});

  function loadAds(ads) {
    var slots = $$(".ad-slot[data-ad]");
    var used = 0;
    slots.forEach(function (el) {
      var id = (ads.slots || {})[el.getAttribute("data-ad")];
      if (!id) return;
      used++;
      el.classList.add("on");
      el.innerHTML = '<div class="ad-label">' + t("Advertisement", "Quảng cáo") + '</div>';
      var ins = document.createElement("ins");
      ins.className = "adsbygoogle"; ins.style.display = "block";
      ins.setAttribute("data-ad-client", ads.client); ins.setAttribute("data-ad-slot", id);
      ins.setAttribute("data-ad-format", "auto"); ins.setAttribute("data-full-width-responsive", "true");
      el.appendChild(ins);
    });
    var s = document.createElement("script");
    s.async = true; s.crossOrigin = "anonymous";
    s.src = "https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js?client=" + encodeURIComponent(ads.client);
    s.onload = function () { for (var i = 0; i < used; i++) { try { (window.adsbygoogle = window.adsbygoogle || []).push({}); } catch (e) {} } };
    document.head.appendChild(s);
  }
  function loadGA(id) {
    var s = document.createElement("script"); s.async = true;
    s.src = "https://www.googletagmanager.com/gtag/js?id=" + id; document.head.appendChild(s);
    window.dataLayer = window.dataLayer || [];
    window.gtag = function () { window.dataLayer.push(arguments); };
    window.gtag("js", new Date()); window.gtag("config", id, { anonymize_ip: true });
  }

  // Remember an explicit language switch.
  $$("[data-lang-switch]").forEach(function (a) {
    a.addEventListener("click", function () { store.set("pv-lang", VI ? "en" : "vi"); });
  });

  // Year in footer
  $$("[data-year]").forEach(function (el) { el.textContent = new Date().getFullYear(); });
})();
