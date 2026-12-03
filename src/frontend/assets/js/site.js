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
  var themeColor = $('meta[name="theme-color"]');
  function currentTheme() {
    return root.getAttribute("data-theme") || "light";
  }
  function syncThemeColor() {
    if (themeColor) themeColor.content = currentTheme() === "dark" ? "#0b0b0b" : "#f7f7f7";
  }
  syncThemeColor();
  $$(".table-wrap").forEach(function (region) {
    if (!$("table", region)) return;
    region.tabIndex = 0;
    region.setAttribute("role", "region");
    region.setAttribute("aria-label", t("Scrollable data table", "Bảng dữ liệu có thể cuộn ngang"));
  });
  $$("[data-theme-toggle]").forEach(function (b) {
    b.addEventListener("click", function () {
      var next = currentTheme() === "dark" ? "light" : "dark";
      root.setAttribute("data-theme", next);
      store.set("pv-theme", next);
      syncThemeColor();
    });
  });

  // ---- Mobile nav ----
  var menuBtn = $("[data-menu]"), mobile = $(".mobile-nav");
  if (menuBtn && mobile) {
    if (!mobile.id) mobile.id = "mobile-nav";
    menuBtn.setAttribute("aria-controls", mobile.id);
    function setMenu(open) {
      mobile.classList.toggle("open", open);
      menuBtn.setAttribute("aria-expanded", open ? "true" : "false");
    }
    menuBtn.addEventListener("click", function () {
      setMenu(!mobile.classList.contains("open"));
    });
    mobile.addEventListener("click", function (e) { if (e.target.closest("a")) setMenu(false); });
    document.addEventListener("click", function (e) { if (!mobile.contains(e.target) && !menuBtn.contains(e.target)) setMenu(false); });
    document.addEventListener("keydown", function (e) { if (e.key === "Escape" && mobile.classList.contains("open")) { setMenu(false); menuBtn.focus(); } });
    window.addEventListener("resize", function () { if (window.innerWidth >= 900) setMenu(false); });
  }

  // ---- Toast + copy ----
  var toastEl;
  function toast(msg) {
    if (!toastEl) { toastEl = document.createElement("div"); toastEl.className = "toast"; toastEl.setAttribute("role", "status"); document.body.appendChild(toastEl); }
    toastEl.textContent = msg; toastEl.classList.add("show");
    clearTimeout(toastEl._t); toastEl._t = setTimeout(function () { toastEl.classList.remove("show"); }, 1600);
  }
  function copyText(text) {
    function fallback() { return new Promise(function (res, reject) {
      var ta = document.createElement("textarea"); ta.value = text; ta.style.position = "fixed"; ta.style.opacity = "0";
      ta.setAttribute("readonly", ""); document.body.appendChild(ta); ta.select();
      var copied = false; try { copied = document.execCommand("copy"); } catch (e) {} ta.remove();
      if (copied) res(); else reject(new Error("copy"));
    }); }
    if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(text).catch(fallback);
    return fallback();
  }
  document.addEventListener("click", function (e) {
    var b = e.target.closest("[data-copy]");
    if (!b || b.disabled) return;
    var target = b.getAttribute("data-copy");
    var text = target ? (($(target) || {}).textContent || target) : (b.previousElementSibling || {}).textContent;
    b.disabled = true;
    copyText((text || "").trim()).then(function () {
      b.classList.add("done"); var old = b.innerHTML; b.innerHTML = t("Copied", "Đã chép");
      toast(t("Copied to clipboard", "Đã sao chép vào clipboard"));
      setTimeout(function () { b.classList.remove("done"); b.innerHTML = old; b.disabled = false; }, 1400);
    }).catch(function () { b.disabled = false; toast(t("Could not copy. Select and copy the text manually.", "Không thể sao chép. Hãy chọn và chép nội dung thủ công.")); });
  });
  // Copy buttons on every docs code block.
  $$(".prose pre").forEach(function (pre) {
    if (pre.querySelector(".copy")) return;
    var b = document.createElement("button");
    b.className = "copy"; b.type = "button"; b.textContent = t("Copy", "Sao chép");
    b.addEventListener("click", function () {
      var code = pre.querySelector("code") || pre;
      var txt = code.textContent.trim();
      copyText(txt).then(function () { b.textContent = t("Copied", "Đã chép"); setTimeout(function () { b.textContent = t("Copy", "Sao chép"); }, 1300); }).catch(function () { toast(t("Could not copy. Select and copy the text manually.", "Không thể sao chép. Hãy chọn và chép nội dung thủ công.")); });
    });
    pre.appendChild(b);
  });

  // ---- Generic tabs ([data-tabs] with buttons [data-tab] and panels [data-panel]) ----
  $$("[data-tabs]").forEach(function (group, groupIndex) {
    var tabs = $$("[data-tab]", group);
    tabs.forEach(function (tab, index) {
      var panel = $$("[data-panel]", group).filter(function (p) { return p.getAttribute("data-panel") === tab.getAttribute("data-tab"); })[0];
      tab.type = "button"; tab.setAttribute("role", "tab");
      tab.id = tab.id || "install-tab-" + groupIndex + "-" + index;
      if (panel) { panel.id = panel.id || "install-panel-" + groupIndex + "-" + index; panel.setAttribute("role", "tabpanel"); panel.setAttribute("aria-labelledby", tab.id); tab.setAttribute("aria-controls", panel.id); }
    });
    function select(id) {
      tabs.forEach(function (t) { var active = t.getAttribute("data-tab") === id; t.setAttribute("aria-selected", active ? "true" : "false"); t.tabIndex = active ? 0 : -1; });
      $$("[data-panel]", group).forEach(function (p) { p.hidden = p.getAttribute("data-panel") !== id; });
    }
    tabs.forEach(function (t, index) {
      t.addEventListener("click", function () { select(t.getAttribute("data-tab")); });
      t.addEventListener("keydown", function (e) {
        var next = e.key === "ArrowRight" ? (index + 1) % tabs.length : e.key === "ArrowLeft" ? (index + tabs.length - 1) % tabs.length : e.key === "Home" ? 0 : e.key === "End" ? tabs.length - 1 : -1;
        if (next < 0) return; e.preventDefault(); select(tabs[next].getAttribute("data-tab")); tabs[next].focus();
      });
    });
    // Pre-select by OS
    var ua = navigator.userAgent || "";
    var os = /Windows/i.test(ua) ? "win" : /Mac/i.test(ua) ? "mac" : /Android/i.test(ua) ? "android" : "linux";
    if (group.hasAttribute("data-os") && $('[data-tab="' + os + '"]', group)) select(os);
    else if (tabs[0]) select(tabs[0].getAttribute("data-tab"));
  });

  // ---- Terminal demo ----
  var term = $("[data-term]");
  if (term) {
    // Host names come from <html data-*> (filled in by the server per page), so
    // this file stays static and can be cached forever by browsers and the CDN.
    var H = root.getAttribute("data-http-domain") || location.hostname,
        T = root.getAttribute("data-tunnel-host") || ("tunnel." + location.hostname);
    var scenes = {
      http: [
        ["$ ", "c1"], ["proxvn http 3000", ""], ["\n"],
        ["✓ ", "ok"], [t("Connected to ", "Đã kết nối ") + T + "\n", "cm"],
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

  // ---- Public availability; operational metrics stay in the admin view ----
  var statusEls = $$("[data-status]");
  if (statusEls.length) {
    fetch("/api/public/stats", { credentials: "omit" }).then(function (r) { return r.ok ? r.json() : null; }).then(function (d) {
      if (!d || d.online !== true) throw new Error("offline");
      statusEls.forEach(function (el) { el.textContent = t("Service is responding", "Dịch vụ đang phản hồi"); });
    }).catch(function () {
      statusEls.forEach(function (el) { el.textContent = t("Service status unavailable", "Chưa kiểm tra được trạng thái dịch vụ"); var dot = el.previousElementSibling; if (dot) dot.classList.add("off"); });
    });
  }

  // ---- Site config: announcement, sponsor, ads, analytics ----
  function safeURL(value) {
    if (typeof value !== "string" || !value.trim()) return "";
    try { var u = new URL(value, location.href); return /^(https?:)$/.test(u.protocol) && !u.username && !u.password ? u.href : ""; } catch (e) { return ""; }
  }
  function trackingAllowed() {
    // Respect browser privacy signals. Operators can still use the server
    // readiness report and first party logs when visitors opt out.
    var robots = $('meta[name="robots"]');
    return !(navigator.globalPrivacyControl === true || navigator.doNotTrack === "1" || window.doNotTrack === "1" || (robots && /\bnoindex\b/i.test(robots.content || "")));
  }
  function inlineConfig() {
    var node = document.getElementById("pv-site-config");
    if (!node) return null;
    try { return JSON.parse(node.textContent || "{}"); } catch (e) { return null; }
  }
  var configRequest = inlineConfig();
  var configPromise = configRequest ? Promise.resolve(configRequest) : fetch("/api/public/site", { credentials: "omit", cache: "no-store" }).then(function (r) { return r.ok ? r.json() : null; });
  configPromise.then(function (cfg) {
    if (!cfg) return;
    $$("[data-policy]").forEach(function (el) {
      var key = el.getAttribute("data-policy"), value = cfg.limits && cfg.limits[key];
      if (!Number.isInteger(value) || value < 0) return;
      if (key === "reserved_name_idle_days") {
        el.textContent = value === 0 ? t("No automatic expiry for inactivity", "Không tự thu hồi theo thời gian không dùng") : value + t(" days", " ngày");
      } else {
        el.textContent = value === 0 ? t("No numeric limit set", "Không đặt giới hạn số lượng") : String(value);
      }
    });
    var an = cfg.announcement, bar = $(".announce");
    if (an && an.active && an.text && bar) {
      bar.textContent = "";
      var anURL = safeURL(an.url), link = document.createElement(anURL ? "a" : "span"); link.textContent = an.text;
      if (anURL) { link.href = anURL; link.rel = "noopener noreferrer"; }
      bar.appendChild(link); bar.classList.add("show"); if (["info", "warn", "success"].indexOf(an.level) >= 0) bar.classList.add(an.level);
    }
    var sp = cfg.sponsor;
    if (sp && sp.active && sp.text) {
      $$(".sponsor").forEach(function (el) {
        el.innerHTML = "";
        var tag = document.createElement("span"); tag.className = "tag"; tag.textContent = sp.label || t("Sponsor", "Tài trợ");
        var spURL = safeURL(sp.url), a = document.createElement(spURL ? "a" : "span"); a.textContent = sp.text;
        if (spURL) { a.href = spURL; a.rel = "sponsored noopener noreferrer"; a.target = "_blank"; }
        el.appendChild(tag); el.appendChild(a); el.classList.add("on");
      });
    }
    var donateURL = safeURL(cfg.donate_url);
    $$("[data-donate]").forEach(function (el) { if (donateURL) { el.href = donateURL; el.hidden = false; } });
    if (donateURL) $$("[data-donate-box]").forEach(function (el) { el.hidden = false; });
    $$("[data-abuse-email]").forEach(function (el) { if (cfg.abuse_email) { el.textContent = cfg.abuse_email; el.href = "mailto:" + cfg.abuse_email; } });
    $$("[data-contact-email]").forEach(function (el) { if (cfg.contact_email) { el.textContent = cfg.contact_email; el.href = "mailto:" + cfg.contact_email; } });

    if (cfg.ads && /^ca-pub-\d{16}$/.test(cfg.ads.client || "")) {
      setTimeout(function () { detectAdblock(cfg.ads); }, 1200);
      if (trackingAllowed()) loadAds(cfg.ads);
    }
    if (trackingAllowed() && cfg.analytics_id && /^G-[A-Z0-9]{4,32}$/.test(cfg.analytics_id)) loadGA(cfg.analytics_id);
    if (!trackingAllowed()) $$(".ad-slot.on").forEach(function (el) { el.classList.add("empty"); el.setAttribute("aria-hidden", "true"); });
  }).catch(function () {});

  function showAdblockNotice() {
    if (!document.body || document.getElementById("pv-ab-wall")) return;
    var wrap = document.createElement("div");
    wrap.id = "pv-ab-wall";
    wrap.className = "ab-backdrop";
    wrap.setAttribute("role", "dialog");
    wrap.setAttribute("aria-modal", "true");
    wrap.setAttribute("aria-labelledby", "pv-ab-title");
    var card = document.createElement("div");
    card.className = "ab-modal";
    var h2 = document.createElement("h2");
    h2.id = "pv-ab-title";
    h2.textContent = t("Please disable your ad blocker", "Vui lòng tắt trình chặn quảng cáo");
    var p = document.createElement("p");
    p.textContent = t(
      "ProxVN provides free tunneling and relies on ads to cover server, bandwidth, and domain renewal costs. Please pause your ad blocker on this site and reload to continue.",
      "ProxVN cung cấp dịch vụ tunnel miễn phí và cần doanh thu quảng cáo để duy trì máy chủ, băng thông và gia hạn tên miền. Vui lòng tắt AdBlock / uBlock trên trang này rồi tải lại để tiếp tục sử dụng."
    );
    var actions = document.createElement("div");
    actions.className = "ab-actions";
    var btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn btn-primary";
    btn.textContent = t("I turned it off — Reload", "Tôi đã tắt — Tải lại trang");
    btn.addEventListener("click", function () { location.reload(); });
    actions.appendChild(btn);
    card.appendChild(h2);
    card.appendChild(p);
    card.appendChild(actions);
    wrap.appendChild(card);
    document.body.style.overflow = "hidden";
    document.body.appendChild(wrap);
    stopAdblockWatch();
    btn.focus();
  }
  function isAdElementBlocked(el) {
    if (!el || !el.parentNode) return true;
    try {
      var cs = window.getComputedStyle(el);
      return el.offsetHeight === 0 || cs.display === "none" || cs.visibility === "hidden";
    } catch (e) { return false; }
  }
  function hasHiddenAdSlot() {
    var slots = $$(".ad-slot.on:not(.empty)");
    for (var i = 0; i < slots.length; i++) {
      var slot = slots[i];
      if (isAdElementBlocked(slot)) return true;
      var ins = slot.querySelector(".adsbygoogle");
      if (ins && !ins.hidden && ins.getAttribute("data-ad-status") !== "unfilled" && slot.getBoundingClientRect().width > 0 && isAdElementBlocked(ins)) {
        return true;
      }
    }
    return false;
  }
  function verifyAdSenseRuntime() {
    if (!window.adsbygoogle || window.adsbygoogle.loaded !== true || typeof window.google_ad_modifications !== "object") {
      showAdblockNotice();
    }
  }
  var abWatchTimer = 0, abWatchStarted = false, abChecking = false, abLastNetCheck = 0;
  function stopAdblockWatch() {
    if (abWatchTimer && typeof window.clearInterval === "function") {
      window.clearInterval(abWatchTimer);
      abWatchTimer = 0;
    }
  }
  function detectAdblock(ads) {
    if (!document.body || typeof window.getComputedStyle !== "function") return;
    if (document.getElementById("pv-ab-wall")) { stopAdblockWatch(); return; }
    var client = ads && ads.client;

    function checkNetwork() {
      if (typeof window.fetch !== "function" || !client) return;
      abLastNetCheck = Date.now();
      window.fetch("https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js?client=" + encodeURIComponent(client), {
        method: "GET", mode: "no-cors", cache: "no-store"
      }).then(function () {
        var existing = document.querySelector('script[src*="adsbygoogle.js"]');
        if (existing) {
          setTimeout(verifyAdSenseRuntime, 400);
          return;
        }
        var s = document.createElement("script");
        s.async = true;
        s.crossOrigin = "anonymous";
        s.src = "https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js?client=" + encodeURIComponent(client);
        s.onload = function () { setTimeout(verifyAdSenseRuntime, 200); };
        s.onerror = function () { showAdblockNotice(); stopAdblockWatch(); };
        document.head.appendChild(s);
      }).catch(function () { showAdblockNotice(); stopAdblockWatch(); });
    }

    function runCheck(allowNetwork) {
      if (!document.body || document.getElementById("pv-ab-wall") || abChecking) return;
      if (hasHiddenAdSlot()) { showAdblockNotice(); stopAdblockWatch(); return; }
      abChecking = true;
      var bait = document.createElement("div");
      bait.className = "adsbox ad-banner ad-placement doubleclick pub_300x250";
      bait.setAttribute("aria-hidden", "true");
      bait.style.cssText = "position:fixed;left:0;bottom:0;width:300px;height:250px;opacity:0;pointer-events:none;z-index:-1;";
      document.body.appendChild(bait);
      setTimeout(function () {
        abChecking = false;
        var blocked = isAdElementBlocked(bait);
        if (bait.parentNode) bait.parentNode.removeChild(bait);
        if (blocked) { showAdblockNotice(); stopAdblockWatch(); return; }
        if (allowNetwork) checkNetwork();
      }, 150);
    }

    runCheck(true);
    if (abWatchStarted) return;
    abWatchStarted = true;

    function recheck(minNetGapMs) {
      if (document.getElementById("pv-ab-wall")) { stopAdblockWatch(); return; }
      if (document.visibilityState === "hidden") return;
      runCheck(Date.now() - abLastNetCheck >= minNetGapMs);
    }
    window.addEventListener("focus", function () { recheck(4000); });
    document.addEventListener("visibilitychange", function () {
      if (document.visibilityState !== "hidden") recheck(4000);
    });
    if (typeof window.setInterval === "function") {
      abWatchTimer = window.setInterval(function () { recheck(15000); }, 8000);
    }
  }
  function loadAds(ads) {
    var scriptReady, observer;
    function hideSlot(el) {
      // Keep the reserved box in flow after an unfilled/blocked response;
      // removing it would move article text and create layout shift.
      el.classList.add("empty"); el.setAttribute("aria-hidden", "true");
      var label = el.querySelector(".ad-label"); if (label) label.hidden = true;
      var ins = el.querySelector(".adsbygoogle"); if (ins) ins.hidden = true;
    }
    function loadScript() {
      if (scriptReady) return scriptReady;
      scriptReady = new Promise(function (resolve, reject) {
        var s = document.createElement("script"), settled = false;
        function finish(error) {
          if (settled) return;
          settled = true; clearTimeout(timeout);
          s.onload = s.onerror = null;
          if (error) reject(error); else resolve();
        }
        var timeout = setTimeout(function () { finish(new Error("ad script timeout")); }, 20000);
        s.async = true; s.crossOrigin = "anonymous";
        s.src = "https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js?client=" + encodeURIComponent(ads.client);
        s.onload = function () {
          setTimeout(verifyAdSenseRuntime, 200);
          finish();
        };
        s.onerror = function () { showAdblockNotice(); finish(new Error("ad script unavailable")); };
        document.head.appendChild(s);
      });
      return scriptReady;
    }
    function requestSlot(el) {
      if (el.getAttribute("data-ad-requested") === "true" || el.getBoundingClientRect().width < 1) return;
      el.setAttribute("data-ad-requested", "true");
      var ins = document.createElement("ins");
      ins.className = "adsbygoogle"; ins.style.display = "block"; ins.style.height = "250px";
      ins.setAttribute("data-ad-client", ads.client);
      ins.setAttribute("data-ad-slot", el.getAttribute("data-ad-slot-id") || (ads.slots || {})[el.getAttribute("data-ad")]);
      ins.setAttribute("data-ad-format", "horizontal"); ins.setAttribute("data-full-width-responsive", "true");
      el.appendChild(ins);
      if ("MutationObserver" in window) {
        var status = new MutationObserver(function () {
          var value = ins.getAttribute("data-ad-status");
          if (value !== "filled" && value !== "unfilled") return;
          status.disconnect();
          if (value === "unfilled") hideSlot(el);
        });
        status.observe(ins, { attributes: true, attributeFilter: ["data-ad-status"] });
      }
      loadScript().then(function () {
        if (!el.isConnected || el.hidden) return;
        try { (window.adsbygoogle = window.adsbygoogle || []).push({}); }
        catch (e) { hideSlot(el); }
      }).catch(function () { hideSlot(el); });
    }
    if ("IntersectionObserver" in window) {
      observer = new IntersectionObserver(function (entries) {
        entries.forEach(function (entry) {
          if (!entry.isIntersecting) return;
          if (entry.target.getBoundingClientRect().width < 1) return;
          observer.unobserve(entry.target); requestSlot(entry.target);
        });
      }, { rootMargin: "240px 0px" });
    }
    $$(".ad-slot[data-ad]").forEach(function (el) {
      var id = el.getAttribute("data-ad-slot-id") || (ads.slots || {})[el.getAttribute("data-ad")];
      if (!/^\d{1,20}$/.test(String(id || "")) || el.querySelector(".adsbygoogle")) return;
      el.hidden = false; el.classList.add("on"); el.removeAttribute("aria-hidden");
      var label = document.createElement("div");
      label.className = "ad-label"; label.textContent = t("Advertisement", "Quảng cáo");
      el.appendChild(label);
      if (observer) observer.observe(el); else requestSlot(el);
    });
  }
  function loadGA(id) {
    if (!trackingAllowed()) return;
    window.dataLayer = window.dataLayer || [];
    window.gtag = window.gtag || function () { window.dataLayer.push(arguments); };
    window.gtag("js", new Date());
    var pageURL = new URL(location.href);
    window.gtag("config", id, {
      anonymize_ip: true,
      allow_google_signals: false,
      allow_ad_personalization_signals: false,
      cookie_domain: pageURL.hostname,
      cookie_expires: 31536000,
      cookie_flags: pageURL.protocol === "https:" ? "SameSite=Lax;Secure" : "SameSite=Lax",
      page_location: location.origin + location.pathname,
      page_referrer: analyticsReferrer()
    });
    function appendScript() {
      if (!trackingAllowed() || document.getElementById("pv-analytics")) return;
      var s = document.createElement("script"); s.id = "pv-analytics"; s.async = true;
      s.src = "https://www.googletagmanager.com/gtag/js?id=" + id; document.head.appendChild(s);
    }
    setTimeout(appendScript, 5800);
    ["pointerdown", "keydown", "scroll"].forEach(function (ev) {
      window.addEventListener(ev, appendScript, { once: true, passive: true });
    });
  }
  function analyticsReferrer() {
    try { var referrer = new URL(document.referrer); return /^https?:$/.test(referrer.protocol) ? referrer.origin + "/" : ""; } catch (e) { return ""; }
  }

  // Optional, explicit measurement hooks can be added to important links as
  // data-analytics-event="install_click". Values are constrained to avoid
  // sending account data, query strings, or arbitrary visitor text to Google.
  function trackEvent(name, value) {
    if (!trackingAllowed() || typeof window.gtag !== "function" || !/^[a-z][a-z0-9_]{1,39}$/i.test(name || "")) return;
    var params = { page_path: location.pathname.slice(0, 256) };
    if (value && /^[a-z0-9_-]{1,40}$/i.test(value)) params.item = value;
    window.gtag("event", name, params);
  }
  document.addEventListener("click", function (e) {
    var target = e.target.closest("[data-analytics-event]");
    if (target) { trackEvent(target.getAttribute("data-analytics-event"), target.getAttribute("data-analytics-value")); return; }
    var link = e.target.closest("a[href]");
    if (!link) return;
    if (link.closest(".sponsor")) { trackEvent("sponsor_click"); return; }
    if (link.hasAttribute("data-donate")) { trackEvent("support_click"); return; }
    var href = safeURL(link.href);
    if (!href) return;
    var url = new URL(href);
    if (url.origin !== location.origin) return;
    var path = url.pathname.replace(/^\/vi(?=\/)/, "");
    if (/^\/(?:bin|downloads)\//.test(path)) {
      var platform = /windows|\.exe$/i.test(path) ? "windows" : /darwin|macos/i.test(path) ? "macos" : /android/i.test(path) ? "android" : /linux/i.test(path) ? "linux" : "other";
      trackEvent("download_file", platform);
    } else if (path === "/download") trackEvent("install_click");
    else if (path.indexOf("/console/") === 0) trackEvent("console_open");
    else if (path.indexOf("/docs/") === 0) trackEvent("docs_open");
  });

  // Remember an explicit language switch.
  $$("[data-lang-switch]").forEach(function (a) {
    a.addEventListener("click", function () { store.set("pv-lang", VI ? "en" : "vi"); });
  });

  // Year in footer
  $$("[data-year]").forEach(function (el) { el.textContent = new Date().getFullYear(); });
})();
