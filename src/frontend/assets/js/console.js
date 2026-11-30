/* ProxVN Console — single-page app for CLI users and administrators.
   No dependencies, CSP-friendly (no inline handlers), EN/VI. */
(function () {
  "use strict";

  // ------------------------------------------------------------------ i18n
  var DICT = {
    en: {
      signin: "Sign in", signup: "Create account", username: "Username", email: "Email", password: "Password",
      signin_sub: "Manage your tunnels, reserved names and API key.", signup_sub: "Free. Reserve subdomains and get higher limits.",
      no_account: "No account yet?", have_account: "Already have an account?", reg_closed: "Registration is currently closed.",
      back_site: "Back to website", logout: "Sign out",
      g_me: "My workspace", g_admin: "Administration",
      nav_tunnels: "My tunnels", nav_subdomains: "Subdomains", nav_account: "Account & API key",
      nav_system: "System overview", nav_all: "All tunnels", nav_users: "Users", nav_security: "Security & ports", nav_site: "Ads, SEO & policy",
      my_tunnels_sub: "Tunnels started with your API key. Updates every few seconds.",
      none_tunnels: "No active tunnels", none_tunnels_hint: "Log in from your terminal, then start a tunnel:",
      public: "Public address", target: "Forwarding to", proto: "Protocol", traffic: "Traffic", conns: "Conns", since: "Online", client: "Client", owner: "Owner", ip: "IP", actions: "",
      stop: "Stop", kick: "Disconnect", block: "Block IP", copy: "Copy", copied: "Copied", save: "Save changes", saved: "Saved", cancel: "Cancel", confirm: "Confirm", del: "Delete", create: "Create", refresh: "Refresh", search: "Search…",
      limits: "Limits", limit_tunnels: "Concurrent tunnels", limit_subs: "Reserved subdomains",
      subs_sub: "Reserved names can only be used by your account.", reserve: "Reserve", sub_ph: "e.g. myshop", none_subs: "No reserved subdomains yet",
      usage: "Usage",
      apikey: "API key", apikey_sub: "Run this once on each machine to link tunnels to your account.", rotate: "Rotate key", rotate_q: "Rotate API key?", rotate_d: "The current key stops working immediately. Machines using it must run proxvn login again.",
      show: "Show", hide: "Hide", profile: "Profile", role: "Role", change_pw: "Change password", cur_pw: "Current password", new_pw: "New password (min 8 chars)", pw_ok: "Password updated",
      quick: "Quick commands",
      sys_sub: "Live health of this server.", live: "Live", offline: "Reconnecting…",
      k_tunnels: "Active tunnels", k_conns: "Open connections", k_cpu: "CPU", k_mem: "Memory", k_rss: "ProxVN RSS", k_up: "Uptime", k_traffic: "Traffic (total)", k_ports: "Free public ports",
      bw: "Bandwidth", bw_up: "Out (to visitors)", bw_down: "In (from visitors)", tunnels_hist: "Tunnels", server_info: "Server", runtime: "Runtime",
      all_sub: "Every tunnel connected to this server.", all_proto: "All",
      users_sub: "Accounts that can sign in to the Console and link CLI tunnels.", new_user: "New user", created: "Created", make_admin: "Make admin", make_user: "Make user", reset_key: "Reset API key", new_key: "New API key",
      del_user_q: "Delete user?", del_user_d: "The account and its reserved subdomains are removed. Running tunnels keep going until they disconnect.",
      sec_sub: "Block abusive IPs, manage reserved names and review port allocation.", blocked: "Blocked IPs", block_add: "Block an IP", minutes: "Minutes", reason: "Reason", until: "Until", unblock: "Unblock", none_blocked: "No blocked IPs",
      claims: "Reserved subdomains (all users)", release: "Release", ports: "Public port pool", range: "Range", excluded: "Excluded", in_use: "In use", host_busy: "Busy on host (auto-skipped)", available: "Available",
      kick_q: "Disconnect tunnel?", kick_d: "The client is disconnected immediately. Optionally block its IP to stop it reconnecting.", block_for: "Also block IP for",
      no_block: "Don't block", m60: "1 hour", m1440: "24 hours", m10080: "7 days", m43200: "30 days",
      site_sub: "Monetisation, SEO and service policy. Changes apply instantly — no redeploy.",
      ads: "Google AdSense", ads_on: "Show ads on the public website", ads_client: "Publisher ID", ads_client_h: "ca-pub-XXXXXXXXXXXXXXXX — ads.txt is generated automatically.",
      slot_home: "Slot ID · Home (mid-page)", slot_docs: "Slot ID · Docs & blog (bottom)", ads_txt: "Extra ads.txt lines",
      seo: "SEO & analytics", ga: "Google Analytics 4 ID", gsv: "Google Search Console verification", bing: "Bing Webmaster verification",
      sponsor: "Sponsor slot", sp_on: "Show sponsor card (website + CLI)", sp_label: "Label", sp_text: "Text", sp_url: "Link",
      ann: "Announcement bar", ann_on: "Show announcement at the top of the website", ann_text: "Message", ann_url: "Link (optional)", ann_level: "Style",
      policy: "Service policy", reg_on: "Allow public sign-ups", max_t: "Max concurrent tunnels per account", max_s: "Max reserved subdomains per account", idle_days: "Release reserved names unused for (days, 0 = never)",
      contact: "Contact", c_email: "Contact email", a_email: "Abuse email", donate: "Donate URL",
      err_generic: "Something went wrong", err_net: "Network error — check your connection", session_exp: "Session expired, please sign in again",
      lang: "Tiếng Việt", theme: "Theme", ago: "ago", na: "—", guest_note: "Tip: anonymous tunnels (without proxvn login) are not listed here."
    },
    vi: {
      signin: "Đăng nhập", signup: "Tạo tài khoản", username: "Tên đăng nhập", email: "Email", password: "Mật khẩu",
      signin_sub: "Quản lý tunnel, tên miền cố định và API key.", signup_sub: "Miễn phí. Giữ tên miền con cố định và giới hạn cao hơn.",
      no_account: "Chưa có tài khoản?", have_account: "Đã có tài khoản?", reg_closed: "Hiện đang tạm đóng đăng ký.",
      back_site: "Về trang chủ", logout: "Đăng xuất",
      g_me: "Không gian của tôi", g_admin: "Quản trị hệ thống",
      nav_tunnels: "Tunnel của tôi", nav_subdomains: "Tên miền", nav_account: "Tài khoản & API key",
      nav_system: "Tổng quan hệ thống", nav_all: "Tất cả tunnel", nav_users: "Người dùng", nav_security: "Bảo mật & port", nav_site: "Quảng cáo, SEO & chính sách",
      my_tunnels_sub: "Các tunnel chạy bằng API key của bạn. Tự cập nhật vài giây một lần.",
      none_tunnels: "Chưa có tunnel nào đang chạy", none_tunnels_hint: "Đăng nhập trên terminal rồi mở tunnel:",
      public: "Địa chỉ công khai", target: "Chuyển tới", proto: "Giao thức", traffic: "Lưu lượng", conns: "Kết nối", since: "Online", client: "Client", owner: "Chủ sở hữu", ip: "IP", actions: "",
      stop: "Dừng", kick: "Ngắt kết nối", block: "Chặn IP", copy: "Sao chép", copied: "Đã chép", save: "Lưu thay đổi", saved: "Đã lưu", cancel: "Hủy", confirm: "Xác nhận", del: "Xóa", create: "Tạo", refresh: "Làm mới", search: "Tìm kiếm…",
      limits: "Giới hạn", limit_tunnels: "Tunnel đồng thời", limit_subs: "Tên miền cố định",
      subs_sub: "Tên đã đăng ký chỉ tài khoản của bạn mới dùng được.", reserve: "Đăng ký", sub_ph: "vd: myshop", none_subs: "Chưa đăng ký tên miền nào",
      usage: "Cách dùng",
      apikey: "API key", apikey_sub: "Chạy lệnh này một lần trên mỗi máy để gắn tunnel với tài khoản.", rotate: "Tạo key mới", rotate_q: "Tạo API key mới?", rotate_d: "Key hiện tại mất hiệu lực ngay. Các máy đang dùng phải chạy lại proxvn login.",
      show: "Hiện", hide: "Ẩn", profile: "Hồ sơ", role: "Vai trò", change_pw: "Đổi mật khẩu", cur_pw: "Mật khẩu hiện tại", new_pw: "Mật khẩu mới (tối thiểu 8 ký tự)", pw_ok: "Đã đổi mật khẩu",
      quick: "Lệnh nhanh",
      sys_sub: "Tình trạng server theo thời gian thực.", live: "Trực tiếp", offline: "Đang kết nối lại…",
      k_tunnels: "Tunnel đang chạy", k_conns: "Kết nối đang mở", k_cpu: "CPU", k_mem: "Bộ nhớ", k_rss: "RAM ProxVN", k_up: "Thời gian chạy", k_traffic: "Lưu lượng (tổng)", k_ports: "Port công khai trống",
      bw: "Băng thông", bw_up: "Ra (tới người xem)", bw_down: "Vào (từ người xem)", tunnels_hist: "Số tunnel", server_info: "Server", runtime: "Runtime",
      all_sub: "Mọi tunnel đang kết nối tới server.", all_proto: "Tất cả",
      users_sub: "Tài khoản đăng nhập Console và gắn tunnel CLI.", new_user: "Người dùng mới", created: "Ngày tạo", make_admin: "Cấp quyền admin", make_user: "Hạ xuống user", reset_key: "Tạo lại API key", new_key: "API key mới",
      del_user_q: "Xóa người dùng?", del_user_d: "Tài khoản và tên miền đã đăng ký sẽ bị xóa. Tunnel đang chạy vẫn hoạt động tới khi ngắt.",
      sec_sub: "Chặn IP lạm dụng, quản lý tên miền đã đăng ký và kiểm tra cấp phát port.", blocked: "IP bị chặn", block_add: "Chặn một IP", minutes: "Số phút", reason: "Lý do", until: "Đến", unblock: "Bỏ chặn", none_blocked: "Không có IP bị chặn",
      claims: "Tên miền đã đăng ký (mọi người dùng)", release: "Thu hồi", ports: "Dải port công khai", range: "Dải", excluded: "Loại trừ", in_use: "Đang dùng", host_busy: "Bận trên máy (tự bỏ qua)", available: "Còn trống",
      kick_q: "Ngắt tunnel?", kick_d: "Client bị ngắt ngay lập tức. Có thể chặn IP để không cho kết nối lại.", block_for: "Chặn IP trong",
      no_block: "Không chặn", m60: "1 giờ", m1440: "24 giờ", m10080: "7 ngày", m43200: "30 ngày",
      site_sub: "Kiếm tiền, SEO và chính sách dịch vụ. Áp dụng ngay, không cần deploy lại.",
      ads: "Google AdSense", ads_on: "Hiển thị quảng cáo trên website", ads_client: "Publisher ID", ads_client_h: "ca-pub-XXXXXXXXXXXXXXXX — ads.txt được tạo tự động.",
      slot_home: "Slot ID · Trang chủ (giữa trang)", slot_docs: "Slot ID · Tài liệu & blog (cuối trang)", ads_txt: "Dòng ads.txt bổ sung",
      seo: "SEO & thống kê", ga: "Google Analytics 4 ID", gsv: "Mã xác minh Google Search Console", bing: "Mã xác minh Bing Webmaster",
      sponsor: "Ô tài trợ", sp_on: "Hiện thẻ tài trợ (website + CLI)", sp_label: "Nhãn", sp_text: "Nội dung", sp_url: "Liên kết",
      ann: "Thanh thông báo", ann_on: "Hiện thông báo đầu trang website", ann_text: "Nội dung", ann_url: "Liên kết (tùy chọn)", ann_level: "Kiểu",
      policy: "Chính sách dịch vụ", reg_on: "Cho phép đăng ký công khai", max_t: "Số tunnel đồng thời tối đa / tài khoản", max_s: "Số tên miền cố định tối đa / tài khoản", idle_days: "Thu hồi tên miền cố định không dùng sau (ngày, 0 = không bao giờ)",
      contact: "Liên hệ", c_email: "Email liên hệ", a_email: "Email báo lạm dụng", donate: "Link ủng hộ",
      err_generic: "Đã có lỗi xảy ra", err_net: "Lỗi mạng — kiểm tra kết nối", session_exp: "Phiên đăng nhập hết hạn, vui lòng đăng nhập lại",
      lang: "English", theme: "Giao diện", ago: "trước", na: "—", guest_note: "Lưu ý: tunnel ẩn danh (chưa proxvn login) không hiển thị ở đây."
    }
  };
  var store = {
    get: function (k) { try { return localStorage.getItem(k); } catch (e) { return null; } },
    set: function (k, v) { try { if (v === null) localStorage.removeItem(k); else localStorage.setItem(k, v); } catch (e) {} }
  };
  var lang = store.get("pv-lang") || ((navigator.language || "").toLowerCase().indexOf("vi") === 0 ? "vi" : "en");
  function t(k) { return (DICT[lang] && DICT[lang][k]) || DICT.en[k] || k; }
  document.documentElement.lang = lang;
  var theme = store.get("pv-theme");
  if (theme) document.documentElement.setAttribute("data-theme", theme);

  // ------------------------------------------------------------------ utils
  var app = document.getElementById("app");
  function esc(s) { return String(s == null ? "" : s).replace(/[&<>"']/g, function (c) { return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]; }); }
  function ic(n) { return '<svg aria-hidden="true"><use href="/assets/img/icons.svg?v=8#' + n + '"/></svg>'; }
  function bytes(n) {
    n = Number(n) || 0;
    var u = ["B", "KB", "MB", "GB", "TB"], i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return (i === 0 ? Math.round(n) : n.toFixed(n < 10 ? 2 : 1)) + " " + u[i];
  }
  function rate(n) { return bytes(n) + "/s"; }
  function dur(s) {
    s = Math.max(0, Math.floor(s || 0));
    var d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600), m = Math.floor(s % 3600 / 60);
    if (d) return d + "d " + h + "h";
    if (h) return h + "h " + m + "m";
    if (m) return m + "m " + (s % 60) + "s";
    return s + "s";
  }
  function since(unix) { return dur(Date.now() / 1000 - unix); }
  function date(v) { if (!v) return t("na"); var d = new Date(v); return isNaN(d) ? esc(v) : d.toLocaleString(lang === "vi" ? "vi-VN" : "en-GB"); }
  function pct(a, b) { return b > 0 ? Math.min(100, Math.round(a / b * 100)) : 0; }
  function toast(msg, bad) {
    var el = document.createElement("div"); el.className = "toast"; el.textContent = msg;
    if (bad) el.style.background = "var(--err)";
    document.body.appendChild(el); requestAnimationFrame(function () { el.classList.add("show"); });
    setTimeout(function () { el.classList.remove("show"); setTimeout(function () { el.remove(); }, 300); }, 2200);
  }
  function copy(text) {
    var done = function () { toast(t("copied")); };
    if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(text).then(done);
    var ta = document.createElement("textarea"); ta.value = text; document.body.appendChild(ta); ta.select();
    try { document.execCommand("copy"); } catch (e) {} ta.remove(); done();
  }

  // ------------------------------------------------------------------ API
  var token = store.get("pv-token");
  var me = null;
  var pub = { allow_registration: false };
  function api(method, path, body) {
    var opt = { method: method, headers: { "Accept": "application/json" }, credentials: "same-origin" };
    if (token) opt.headers.Authorization = "Bearer " + token;
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (r.status === 401 && token && path.indexOf("/api/auth/") !== 0) { logout(true); throw new Error(t("session_exp")); }
        if (!r.ok || j.success === false) throw new Error(j.error || (t("err_generic") + " (" + r.status + ")"));
        return j.data !== undefined ? j.data : j;
      });
    }, function () { throw new Error(t("err_net")); });
  }
  function logout(expired) {
    token = null; me = null; store.set("pv-token", null); stopLive();
    if (expired) toast(t("session_exp"), true);
    location.hash = "#/login"; render();
  }

  // ------------------------------------------------------------------ modal
  function modal(html, onMount) {
    var bg = document.createElement("div"); bg.className = "modal-bg";
    bg.innerHTML = '<div class="modal" role="dialog" aria-modal="true">' + html + "</div>";
    document.body.appendChild(bg);
    var close = function () { bg.remove(); document.removeEventListener("keydown", onKey); };
    var onKey = function (e) { if (e.key === "Escape") close(); };
    document.addEventListener("keydown", onKey);
    bg.addEventListener("click", function (e) { if (e.target === bg || e.target.closest("[data-close]")) close(); });
    if (onMount) onMount(bg, close);
    var f = bg.querySelector("input,select,button.btn-primary"); if (f) f.focus();
    return close;
  }
  function confirmBox(title, desc, label, danger) {
    return new Promise(function (res) {
      modal('<h3>' + esc(title) + '</h3><p>' + esc(desc) + '</p><div class="row"><button class="btn btn-ghost" data-close>' + t("cancel") + '</button><button class="btn ' + (danger ? "btn-danger" : "btn-primary") + '" data-ok>' + esc(label || t("confirm")) + '</button></div>',
        function (root, close) { root.querySelector("[data-ok]").addEventListener("click", function () { close(); res(true); }); });
    });
  }

  // ------------------------------------------------------------------ live data (admin)
  var ws = null, wsTimer = null, snapshot = null, liveListeners = [], pollTimer = null, currentPaint = null;
  window.addEventListener("resize", function () { if (currentPaint) currentPaint(); });
  function startLive() {
    if (ws || !token || !me || me.role !== "admin") return;
    var proto = location.protocol === "https:" ? "wss:" : "ws:";
    try { ws = new WebSocket(proto + "//" + location.host + "/api/admin/ws?token=" + encodeURIComponent(token)); } catch (e) { return; }
    ws.onmessage = function (ev) {
      try { snapshot = JSON.parse(ev.data); } catch (e) { return; }
      liveListeners.forEach(function (fn) { fn(snapshot); });
      var l = document.querySelector("[data-live]"); if (l) l.innerHTML = '<span class="dot"></span>' + t("live");
    };
    ws.onclose = function () {
      ws = null;
      var l = document.querySelector("[data-live]"); if (l) l.innerHTML = '<span class="dot off"></span>' + t("offline");
      if (token && me && me.role === "admin") wsTimer = setTimeout(startLive, 3000);
    };
  }
  function stopLive() { clearTimeout(wsTimer); if (ws) { ws.onclose = null; ws.close(); ws = null; } liveListeners = []; clearInterval(pollTimer); }
  function onLive(fn) { liveListeners.push(fn); if (snapshot) fn(snapshot); }

  // ------------------------------------------------------------------ charts
  function drawChart(canvas, series, opts) {
    var dpr = window.devicePixelRatio || 1, w = canvas.clientWidth, h = canvas.clientHeight;
    if (!w || !h) return;
    canvas.width = w * dpr; canvas.height = h * dpr;
    var c = canvas.getContext("2d"); c.scale(dpr, dpr); c.clearRect(0, 0, w, h);
    var css = getComputedStyle(document.documentElement);
    var grid = css.getPropertyValue("--border").trim(), mut = css.getPropertyValue("--muted").trim();
    var max = 0, n = 0;
    series.forEach(function (s) { s.data.forEach(function (v) { if (v > max) max = v; }); n = Math.max(n, s.data.length); });
    if (max <= 0) max = 1;
    var padL = 64, padB = 18, padT = 8, iw = w - padL - 8, ih = h - padB - padT;
    c.font = "11px " + css.getPropertyValue("--mono"); c.fillStyle = mut; c.strokeStyle = grid; c.lineWidth = 1;
    for (var g = 0; g <= 3; g++) {
      var y = padT + ih - ih * g / 3;
      c.beginPath(); c.moveTo(padL, y + .5); c.lineTo(w - 8, y + .5); c.stroke();
      c.fillText(opts.fmt(max * g / 3), 4, y + 4);
    }
    series.forEach(function (s) {
      if (s.data.length < 2) return;
      c.beginPath(); c.lineWidth = 2; c.strokeStyle = s.color; c.lineJoin = "round";
      s.data.forEach(function (v, i) {
        var x = padL + iw * (i + (n - s.data.length)) / Math.max(1, n - 1), y = padT + ih - ih * v / max;
        if (i === 0) c.moveTo(x, y); else c.lineTo(x, y);
      });
      c.stroke();
      c.lineTo(padL + iw, padT + ih); c.lineTo(padL + iw * (n - s.data.length) / Math.max(1, n - 1), padT + ih); c.closePath();
      c.globalAlpha = .08; c.fillStyle = s.color; c.fill(); c.globalAlpha = 1;
    });
  }

  // ------------------------------------------------------------------ routing & shell
  var USER_NAV = [["tunnels", "activity", "nav_tunnels"], ["subdomains", "globe", "nav_subdomains"], ["account", "lock", "nav_account"]];
  var ADMIN_NAV = [["system", "gauge", "nav_system"], ["all", "link", "nav_all"], ["users", "users", "nav_users"], ["security", "shield", "nav_security"], ["site", "megaphone", "nav_site"]];
  function route() { return (location.hash.replace(/^#\/?/, "") || "").split("?")[0]; }
  window.addEventListener("hashchange", render);

  function shell(view, title, inner) {
    var nav = '<a class="brand" href="/"><img class="brand-mark" src="/assets/img/logo.svg?v=8" width="28" height="28" alt=""> ProxVN <span class="role">Console</span></a>';
    nav += "<h5>" + t("g_me") + "</h5>" + USER_NAV.map(function (n) { return '<a href="#/' + n[0] + '" class="' + (view === n[0] ? "active" : "") + '">' + ic(n[1]) + t(n[2]) + "</a>"; }).join("");
    if (me.role === "admin") nav += "<h5>" + t("g_admin") + "</h5>" + ADMIN_NAV.map(function (n) { return '<a href="#/' + n[0] + '" class="' + (view === n[0] ? "active" : "") + '">' + ic(n[1]) + t(n[2]) + "</a>"; }).join("");
    nav += '<div class="grow"></div><a href="/">' + ic("arrow") + t("back_site") + '</a><a href="#" data-act="logout">' + ic("logout") + t("logout") + "</a>";
    app.innerHTML =
      '<div class="shell"><aside class="side" id="side">' + nav + '</aside><div class="scrim" id="scrim"></div><div>' +
      '<header class="topbar"><button class="icon-btn menu-btn" data-act="menu" aria-label="Menu">' + ic("menu") + '</button><h2>' + esc(title) + '</h2><div class="spacer"></div>' +
      '<button class="icon-btn lang-btn" data-act="lang" title="' + t("lang") + '">' + (lang === "vi" ? "EN" : "VI") + '</button>' +
      '<button class="icon-btn" data-act="theme" aria-label="' + t("theme") + '">' + ic("moon") + '</button>' +
      '<span class="user-chip"><span class="avatar">' + esc(me.username.slice(0, 2)) + '</span><span class="uname">' + esc(me.username) + '</span><span class="role ' + esc(me.role) + '">' + esc(me.role) + "</span></span></header>" +
      '<main class="content" id="view">' + inner + "</main></div></div>";
  }

  document.addEventListener("click", function (e) {
    var a = e.target.closest("[data-act]");
    if (!a) return;
    var act = a.getAttribute("data-act");
    if (act === "logout") { e.preventDefault(); logout(false); }
    else if (act === "menu") { document.getElementById("side").classList.toggle("open"); document.getElementById("scrim").classList.toggle("open"); }
    else if (act === "lang") { lang = lang === "vi" ? "en" : "vi"; store.set("pv-lang", lang); document.documentElement.lang = lang; render(); }
    else if (act === "theme") {
      var cur = document.documentElement.getAttribute("data-theme") || (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
      var next = cur === "dark" ? "light" : "dark"; document.documentElement.setAttribute("data-theme", next); store.set("pv-theme", next);
    } else if (act === "copy") { copy(a.getAttribute("data-text") || ""); }
  });
  document.addEventListener("click", function (e) { if (e.target.id === "scrim") { e.target.classList.remove("open"); document.getElementById("side").classList.remove("open"); } });

  // ------------------------------------------------------------------ auth views
  function renderAuth(mode) {
    var reg = mode === "register";
    app.innerHTML = '<div class="auth"><form class="auth-card" novalidate>' +
      '<a class="brand" href="/"><img class="brand-mark" src="/assets/img/logo.svg?v=8" width="32" height="32" alt=""> ProxVN</a>' +
      "<h1>" + (reg ? t("signup") : t("signin")) + '</h1><p class="sub">' + (reg ? t("signup_sub") : t("signin_sub")) + "</p>" +
      '<div class="field"><label for="u">' + t("username") + '</label><input id="u" name="username" autocomplete="username" required minlength="3" maxlength="32"></div>' +
      (reg ? '<div class="field"><label for="e">' + t("email") + '</label><input id="e" name="email" type="email" autocomplete="email" required></div>' : "") +
      '<div class="field"><label for="p">' + t("password") + '</label><input id="p" name="password" type="password" autocomplete="' + (reg ? "new-password" : "current-password") + '" required minlength="' + (reg ? 8 : 1) + '"></div>' +
      '<div class="err" id="err"></div><button class="btn btn-primary btn-block" type="submit">' + (reg ? t("signup") : t("signin")) + "</button>" +
      '<p class="auth-switch">' + (reg ? t("have_account") + ' <a href="#/login">' + t("signin") + "</a>" : (pub.allow_registration ? t("no_account") + ' <a href="#/register">' + t("signup") + "</a>" : t("reg_closed"))) + "</p>" +
      '<div class="auth-tools"><a href="/">' + t("back_site") + '</a><span><button type="button" class="icon-btn lang-btn" data-act="lang">' + (lang === "vi" ? "EN" : "VI") + '</button> <button type="button" class="icon-btn" data-act="theme">' + ic("moon") + "</button></span></div>" +
      "</form></div>";
    var form = app.querySelector("form");
    form.querySelector("#u").focus();
    form.addEventListener("submit", function (e) {
      e.preventDefault();
      var d = Object.fromEntries(new FormData(form).entries()), err = form.querySelector("#err"), btn = form.querySelector("button[type=submit]");
      err.textContent = ""; btn.disabled = true;
      var p = reg ? api("POST", "/api/auth/register", d).then(function () { return api("POST", "/api/auth/login", { username: d.username, password: d.password }); })
                  : api("POST", "/api/auth/login", d);
      p.then(function (r) {
        token = r.token; store.set("pv-token", token);
        me = { username: r.username, role: r.role };
        location.hash = me.role === "admin" ? "#/system" : "#/tunnels";
        render();
      }).catch(function (x) { err.textContent = x.message; btn.disabled = false; });
    });
  }

  // ------------------------------------------------------------------ shared pieces
  function protoTag(p) { return '<span class="tag ' + esc(p) + '">' + esc(p) + "</span>"; }
  function pubLink(tn) {
    return tn.protocol === "http"
      ? '<a class="pub" href="' + esc(tn.public) + '" target="_blank" rel="noopener">' + esc(tn.public) + "</a>"
      : '<span class="mono">' + esc(tn.public) + "</span>";
  }
  function tunnelRows(list, admin) {
    if (!list.length) return "";
    return list.map(function (tn) {
      return "<tr><td>" + protoTag(tn.protocol) + "</td><td>" + pubLink(tn) + ' <button class="copy" data-act="copy" data-text="' + esc(tn.public) + '">' + ic("copy") + "</button></td>" +
        '<td class="mono">' + esc(tn.target) + "</td>" +
        (admin ? '<td><div>' + esc(tn.id) + '</div><div class="muted mono" style="font-size:.76rem">' + esc(tn.owner || "guest") + " · v" + esc(tn.client_version || "?") + "</div></td><td class=\"mono\">" + esc(tn.remote_ip) + "</td>" : "") +
        '<td class="num">↑ ' + bytes(tn.bytes_up) + "<br>↓ " + bytes(tn.bytes_down) + '</td><td class="num">' + (tn.active_conns || 0) + " / " + (tn.total_conns || 0) + '</td><td class="num">' + since(tn.connected_at) + "</td>" +
        '<td class="actions">' + (admin ? '<button class="btn btn-danger btn-sm" data-kick="' + esc(tn.id) + '">' + t("kick") + "</button>"
          : '<button class="btn btn-ghost btn-sm" data-stop="' + esc(tn.id) + '">' + t("stop") + "</button>") + "</td></tr>";
    }).join("");
  }
  function tunnelTable(list, admin) {
    var head = "<tr><th>" + t("proto") + "</th><th>" + t("public") + "</th><th>" + t("target") + "</th>" + (admin ? "<th>" + t("client") + "</th><th>" + t("ip") + "</th>" : "") +
      '<th class="num">' + t("traffic") + '</th><th class="num">' + t("conns") + '</th><th class="num">' + t("since") + "</th><th></th></tr>";
    return '<div class="scroll-x"><table class="tbl"><thead>' + head + "</thead><tbody>" + tunnelRows(list, admin) + "</tbody></table></div>";
  }
  function kickDialog(id) {
    modal("<h3>" + t("kick_q") + "</h3><p>" + t("kick_d") + '</p><div class="field"><label>' + t("block_for") + '</label><select id="bm"><option value="0">' + t("no_block") + '</option><option value="60">' + t("m60") + '</option><option value="1440">' + t("m1440") + '</option><option value="10080">' + t("m10080") + '</option><option value="43200">' + t("m43200") + '</option></select></div><div class="field"><label>' + t("reason") + '</label><input id="br" maxlength="120"></div><div class="row"><button class="btn btn-ghost" data-close>' + t("cancel") + '</button><button class="btn btn-danger" data-ok>' + t("kick") + "</button></div>",
      function (root, close) {
        root.querySelector("[data-ok]").addEventListener("click", function () {
          api("POST", "/api/admin/tunnels/" + encodeURIComponent(id) + "/kick", { block_minutes: Number(root.querySelector("#bm").value), reason: root.querySelector("#br").value })
            .then(function () { close(); toast(t("saved")); }).catch(function (x) { toast(x.message, true); });
        });
      });
  }

  // ------------------------------------------------------------------ user views
  function viewTunnels() {
    shell("tunnels", t("nav_tunnels"), '<div class="page-head"><div><h1>' + t("nav_tunnels") + "</h1><p>" + t("my_tunnels_sub") + '</p></div></div><div id="limits" class="kpis"></div><div class="panel"><div class="panel-body flush" id="list"><div class="empty">…</div></div></div><p class="muted" style="font-size:.85rem">' + t("guest_note") + "</p>");
    function load() {
      api("GET", "/api/me/summary").then(function (d) {
        var lim = d.limits || {};
        var el = document.getElementById("limits"); if (!el) return;
        el.innerHTML = kpi(t("k_tunnels"), (d.tunnels || []).length + (lim.tunnels ? " / " + lim.tunnels : ""), "", lim.tunnels ? pct(d.tunnels.length, lim.tunnels) : null) +
          kpi(t("limit_subs"), (d.subdomains || []).length + (lim.subdomains ? " / " + lim.subdomains : ""), (d.subdomains || []).map(function (s) { return s.subdomain; }).join(", ") || t("na")) +
          kpi("Server", esc(d.server.tunnel_addr), esc(d.server.http_domain ? "*." + d.server.http_domain : "")) +
          kpi(t("traffic"), bytes((d.tunnels || []).reduce(function (a, x) { return a + x.bytes_up + x.bytes_down; }, 0)), "");
        var list = document.getElementById("list");
        list.innerHTML = (d.tunnels || []).length ? tunnelTable(d.tunnels, false)
          : '<div class="empty"><b>' + t("none_tunnels") + "</b>" + t("none_tunnels_hint") + '<div style="max-width:520px;margin:14px auto 0;text-align:left">' + codeRow("proxvn http 3000") + "</div></div>";
      }).catch(function (x) { toast(x.message, true); });
    }
    load(); pollTimer = setInterval(load, 4000);
    document.getElementById("view").addEventListener("click", function (e) {
      var b = e.target.closest("[data-stop]"); if (!b) return;
      api("POST", "/api/me/tunnels/" + encodeURIComponent(b.getAttribute("data-stop")) + "/stop").then(load).catch(function (x) { toast(x.message, true); });
    });
  }
  function kpi(l, v, s, meter) {
    var m = meter == null ? "" : '<div class="meter"><i class="' + (meter > 90 ? "err" : meter > 70 ? "warn" : "") + '" style="width:' + meter + '%"></i></div>';
    return '<div class="kpi"><div class="l">' + l + '</div><div class="v">' + v + '</div><div class="s">' + (s || "&nbsp;") + "</div>" + m + "</div>";
  }
  function codeRow(cmd) { return '<div class="code-row"><code>' + esc(cmd) + '</code><button class="copy" data-act="copy" data-text="' + esc(cmd) + '">' + ic("copy") + t("copy") + "</button></div>"; }

  function viewSubdomains() {
    shell("subdomains", t("nav_subdomains"), '<div class="page-head"><div><h1>' + t("nav_subdomains") + "</h1><p>" + t("subs_sub") + '</p></div></div><div class="panel"><div class="panel-body"><form id="claim" class="toolbar"><input name="subdomain" placeholder="' + t("sub_ph") + '" pattern="[a-z0-9-]{3,32}" required style="min-width:220px"><span class="muted mono" id="sfx"></span><button class="btn btn-primary btn-sm">' + t("reserve") + '</button></form></div></div><div class="panel"><div class="panel-body flush" id="subs"></div></div>');
    var domain = "";
    function load() {
      api("GET", "/api/me/summary").then(function (d) {
        domain = d.server.http_domain; document.getElementById("sfx").textContent = "." + domain;
        var subs = d.subdomains || [];
        document.getElementById("subs").innerHTML = subs.length ? '<div class="scroll-x"><table class="tbl"><thead><tr><th>' + t("nav_subdomains") + "</th><th>" + t("usage") + "</th><th>" + t("created") + "</th><th></th></tr></thead><tbody>" +
          subs.map(function (s) { var u = "https://" + s.subdomain + "." + domain; return '<tr><td><a class="pub" href="' + esc(u) + '" target="_blank" rel="noopener">' + esc(u) + '</a></td><td class="mono">proxvn http 3000 --subdomain ' + esc(s.subdomain) + "</td><td>" + date(s.created_at) + '</td><td class="actions"><button class="btn btn-ghost btn-sm" data-release="' + esc(s.subdomain) + '">' + t("release") + "</button></td></tr>"; }).join("") + "</tbody></table></div>"
          : '<div class="empty"><b>' + t("none_subs") + "</b></div>";
      }).catch(function (x) { toast(x.message, true); });
    }
    load();
    var view = document.getElementById("view");
    view.querySelector("#claim").addEventListener("submit", function (e) {
      e.preventDefault();
      var v = e.target.subdomain.value.trim().toLowerCase();
      api("POST", "/api/me/subdomains", { subdomain: v }).then(function () { e.target.reset(); toast(t("saved")); load(); }).catch(function (x) { toast(x.message, true); });
    });
    view.addEventListener("click", function (e) {
      var b = e.target.closest("[data-release]"); if (!b) return;
      api("DELETE", "/api/me/subdomains/" + encodeURIComponent(b.getAttribute("data-release"))).then(load).catch(function (x) { toast(x.message, true); });
    });
  }

  function viewAccount() {
    shell("account", t("nav_account"), '<div class="page-head"><div><h1>' + t("nav_account") + '</h1></div></div><div class="cols wide"><div class="stack"><div class="panel"><div class="panel-head"><h3>' + t("apikey") + '</h3><button class="btn btn-ghost btn-sm" id="rot">' + ic("refresh") + t("rotate") + '</button></div><div class="panel-body"><p class="muted">' + t("apikey_sub") + '</p><div id="key"></div></div></div><div class="panel"><div class="panel-head"><h3>' + t("quick") + '</h3></div><div class="panel-body stack" id="quick"></div></div></div><div class="stack"><div class="panel"><div class="panel-head"><h3>' + t("profile") + '</h3></div><div class="panel-body"><dl class="kv" id="prof"></dl></div></div><div class="panel"><div class="panel-head"><h3>' + t("change_pw") + '</h3></div><div class="panel-body"><form id="pw"><div class="field"><label>' + t("cur_pw") + '</label><input name="current_password" type="password" autocomplete="current-password" required></div><div class="field"><label>' + t("new_pw") + '</label><input name="new_password" type="password" autocomplete="new-password" minlength="8" required></div><button class="btn btn-primary">' + t("save") + "</button></form></div></div></div></div>");
    var shown = false, key = "";
    function paintKey() {
      var disp = shown ? key : key.slice(0, 6) + "•".repeat(Math.max(0, key.length - 10)) + key.slice(-4);
      document.getElementById("key").innerHTML = '<div class="code-row"><code>proxvn login ' + esc(disp) + '</code><button class="copy" id="sh">' + (shown ? t("hide") : t("show")) + '</button><button class="copy" data-act="copy" data-text="proxvn login ' + esc(key) + '">' + ic("copy") + t("copy") + "</button></div>";
      document.getElementById("sh").addEventListener("click", function () { shown = !shown; paintKey(); });
    }
    api("GET", "/api/profile").then(function (p) {
      key = p.api_key || ""; paintKey();
      document.getElementById("prof").innerHTML = "<dt>" + t("username") + "</dt><dd>" + esc(p.username) + "</dd><dt>" + t("email") + "</dt><dd>" + esc(p.email) + "</dd><dt>" + t("role") + '</dt><dd><span class="role ' + esc(p.role) + '">' + esc(p.role) + "</span></dd>";
      return api("GET", "/api/me/summary");
    }).then(function (d) {
      var srv = d.server.tunnel_addr, def = srv.indexOf("tunnel.proxvn.io.vn") === 0;
      var extra = def ? "" : " --server " + srv;
      document.getElementById("quick").innerHTML = codeRow("proxvn http 3000" + extra) + codeRow("proxvn http 3000 --subdomain myapp" + extra) + codeRow("proxvn tcp 22" + extra) + codeRow("proxvn share ./folder" + extra);
    }).catch(function (x) { toast(x.message, true); });
    document.getElementById("rot").addEventListener("click", function () {
      confirmBox(t("rotate_q"), t("rotate_d"), t("rotate"), true).then(function (ok) {
        if (!ok) return;
        api("POST", "/api/me/api-key").then(function (r) { key = r.api_key; shown = true; paintKey(); toast(t("saved")); }).catch(function (x) { toast(x.message, true); });
      });
    });
    document.getElementById("pw").addEventListener("submit", function (e) {
      e.preventDefault();
      api("PUT", "/api/profile/password", Object.fromEntries(new FormData(e.target).entries())).then(function () { e.target.reset(); toast(t("pw_ok")); }).catch(function (x) { toast(x.message, true); });
    });
  }

  // ------------------------------------------------------------------ admin views
  function viewSystem() {
    shell("system", t("nav_system"), '<div class="page-head"><div><h1>' + t("nav_system") + "</h1><p>" + t("sys_sub") + '</p></div><span class="live" data-live><span class="dot off"></span>…</span></div><div class="kpis" id="k1"></div><div class="kpis" id="k2"></div><div class="cols wide"><div class="panel"><div class="panel-head"><h3>' + t("bw") + '</h3><div class="legend"><span><i style="background:#6366f1"></i>' + t("bw_up") + '</span><span><i style="background:#14b8a6"></i>' + t("bw_down") + '</span></div></div><div class="panel-body"><div class="chart"><canvas id="c1"></canvas></div></div></div><div class="panel"><div class="panel-head"><h3>' + t("tunnels_hist") + '</h3></div><div class="panel-body"><div class="chart"><canvas id="c2"></canvas></div></div></div></div><div class="cols two" style="margin-top:18px"><div class="panel"><div class="panel-head"><h3>' + t("server_info") + '</h3></div><div class="panel-body"><dl class="kv" id="srv"></dl></div></div><div class="panel"><div class="panel-head"><h3>' + t("runtime") + '</h3></div><div class="panel-body"><dl class="kv" id="rt"></dl></div></div></div>');
    startLive();
    var hist = [];
    function loadHist() { api("GET", "/api/admin/history").then(function (h) { hist = h || []; paintCharts(); }).catch(function () {}); }
    function paintCharts() {
      var up = [], down = [], tun = [];
      for (var i = 1; i < hist.length; i++) {
        var dt = Math.max(1, hist[i].t - hist[i - 1].t);
        up.push(Math.max(0, (hist[i].up - hist[i - 1].up) / dt)); down.push(Math.max(0, (hist[i].down - hist[i - 1].down) / dt));
      }
      hist.forEach(function (p) { tun.push(p.tunnels); });
      var c1 = document.getElementById("c1"), c2 = document.getElementById("c2");
      if (c1) drawChart(c1, [{ data: up.slice(-360), color: "#6366f1" }, { data: down.slice(-360), color: "#14b8a6" }], { fmt: rate });
      if (c2) drawChart(c2, [{ data: tun.slice(-360), color: "#8b5cf6" }], { fmt: function (v) { return Math.round(v); } });
    }
    loadHist(); pollTimer = setInterval(loadHist, 10000);
    currentPaint = paintCharts;
    onLive(function (snap) {
      var o = snap.overview, sys = o.system, tr = o.traffic, pt = o.ports, k1 = document.getElementById("k1");
      if (!k1) return;
      var memUsed = sys.mem_total - sys.mem_available;
      k1.innerHTML = kpi(t("k_tunnels"), o.tunnels.total, "HTTP " + o.tunnels.by_protocol.http + " · TCP " + o.tunnels.by_protocol.tcp + " · UDP " + o.tunnels.by_protocol.udp) +
        kpi(t("k_conns"), tr.active_connections, "UDP " + tr.udp_sessions + " · total " + tr.total_connections) +
        kpi(t("k_cpu"), sys.cpu_percent.toFixed(0) + "%", "ProxVN " + sys.proc_cpu_percent.toFixed(1) + "% · load " + sys.load1.toFixed(2), Math.round(sys.cpu_percent)) +
        kpi(t("k_mem"), bytes(memUsed), "/ " + bytes(sys.mem_total), pct(memUsed, sys.mem_total));
      document.getElementById("k2").innerHTML = kpi(t("k_rss"), bytes(sys.proc_rss), "heap " + bytes(sys.heap_alloc) + " · " + sys.goroutines + " goroutines") +
        kpi(t("k_traffic"), bytes(tr.total_bytes_up + tr.total_bytes_down), "↑ " + bytes(tr.total_bytes_up) + " · ↓ " + bytes(tr.total_bytes_down)) +
        kpi(t("k_ports"), pt.available, pt.in_use + " " + t("in_use").toLowerCase() + " · " + pt.host_busy + " busy", pct(pt.in_use, pt.total - pt.excluded)) +
        kpi(t("k_up"), dur(o.server.uptime_seconds), "host " + dur(sys.host_uptime));
      var s = o.server;
      document.getElementById("srv").innerHTML = "<dt>Version</dt><dd>" + esc(s.version) + "</dd><dt>Tunnel</dt><dd>" + esc(s.tunnel_addr) + "</dd><dt>HTTP</dt><dd>" + (s.http_enabled ? "*." + esc(s.http_domain) : "off") + "</dd><dt>Site</dt><dd>" + esc(s.site_domain) + "</dd><dt>Public host</dt><dd>" + esc(s.public_host) + "</dd><dt>Cert pin</dt><dd class=\"mono\" style=\"font-size:.78rem\">" + esc(s.cert_pin || t("na")) + "</dd><dt>Max / IP</dt><dd>" + esc(s.max_tunnels_per_ip) + "</dd><dt>" + t("blocked") + "</dt><dd>" + o.blocked + "</dd>";
      document.getElementById("rt").innerHTML = "<dt>Go</dt><dd>" + esc(sys.go_version) + "</dd><dt>CPU</dt><dd>" + sys.num_cpu + " cores</dd><dt>Load</dt><dd>" + sys.load1.toFixed(2) + " · " + sys.load5.toFixed(2) + " · " + sys.load15.toFixed(2) + "</dd><dt>File descriptors</dt><dd>" + sys.open_fds + "</dd><dt>GC cycles</dt><dd>" + sys.num_gc + "</dd><dt>Disk</dt><dd>" + bytes(sys.disk_free) + " free / " + bytes(sys.disk_total) + "</dd>";
    });
  }

  function viewAll() {
    shell("all", t("nav_all"), '<div class="page-head"><div><h1>' + t("nav_all") + "</h1><p>" + t("all_sub") + '</p></div><span class="live" data-live><span class="dot off"></span>…</span></div><div class="panel"><div class="panel-head"><div class="toolbar"><input type="search" id="q" placeholder="' + t("search") + '"><div class="seg" id="seg"><button class="on" data-p="">' + t("all_proto") + '</button><button data-p="http">HTTP</button><button data-p="tcp">TCP</button><button data-p="udp">UDP</button></div></div><span class="muted" id="cnt"></span></div><div class="panel-body flush" id="list"></div></div>');
    startLive();
    var filterP = "", q = "", last = [];
    function paint() {
      var list = last.filter(function (tn) {
        if (filterP && tn.protocol !== filterP) return false;
        if (!q) return true;
        return [tn.id, tn.public, tn.target, tn.remote_ip, tn.owner].join(" ").toLowerCase().indexOf(q) >= 0;
      });
      var el = document.getElementById("list"); if (!el) return;
      document.getElementById("cnt").textContent = list.length + " / " + last.length;
      el.innerHTML = list.length ? tunnelTable(list, true) : '<div class="empty"><b>' + t("none_tunnels") + "</b></div>";
    }
    onLive(function (snap) { last = snap.tunnels || []; paint(); });
    var view = document.getElementById("view");
    view.querySelector("#q").addEventListener("input", function (e) { q = e.target.value.trim().toLowerCase(); paint(); });
    view.querySelector("#seg").addEventListener("click", function (e) {
      var b = e.target.closest("button"); if (!b) return;
      filterP = b.getAttribute("data-p"); view.querySelectorAll("#seg button").forEach(function (x) { x.classList.toggle("on", x === b); }); paint();
    });
    view.addEventListener("click", function (e) { var b = e.target.closest("[data-kick]"); if (b) kickDialog(b.getAttribute("data-kick")); });
  }

  function viewUsers() {
    shell("users", t("nav_users"), '<div class="page-head"><div><h1>' + t("nav_users") + "</h1><p>" + t("users_sub") + '</p></div><button class="btn btn-primary btn-sm" id="add">' + t("new_user") + '</button></div><div class="panel"><div class="panel-head"><input type="search" id="q" placeholder="' + t("search") + '" style="max-width:260px;min-height:36px"><span class="muted" id="cnt"></span></div><div class="panel-body flush" id="list"></div></div>');
    var users = [], q = "", live = {};
    function paint() {
      var list = users.filter(function (u) { return !q || (u.username + " " + u.email).toLowerCase().indexOf(q) >= 0; });
      document.getElementById("cnt").textContent = list.length;
      document.getElementById("list").innerHTML = '<div class="scroll-x"><table class="tbl"><thead><tr><th>' + t("username") + "</th><th>" + t("email") + "</th><th>" + t("role") + '</th><th class="num">' + t("k_tunnels") + "</th><th>" + t("created") + "</th><th></th></tr></thead><tbody>" +
        list.map(function (u) {
          var self = u.username === me.username;
          return "<tr><td><b>" + esc(u.username) + "</b></td><td>" + esc(u.email) + '</td><td><span class="role ' + esc(u.role) + '">' + esc(u.role) + '</span></td><td class="num">' + (live[u.username] || 0) + "</td><td>" + date(u.created_at) + '</td><td class="actions">' +
            (self ? "" : '<button class="btn btn-ghost btn-sm" data-role="' + esc(u.id) + '" data-to="' + (u.role === "admin" ? "user" : "admin") + '">' + (u.role === "admin" ? t("make_user") : t("make_admin")) + '</button> <button class="btn btn-ghost btn-sm" data-key="' + esc(u.id) + '">' + t("reset_key") + '</button> <button class="btn btn-danger btn-sm" data-del="' + esc(u.id) + '" data-name="' + esc(u.username) + '">' + t("del") + "</button>") + "</td></tr>";
        }).join("") + "</tbody></table></div>";
    }
    function load() {
      Promise.all([api("GET", "/api/admin/users"), api("GET", "/api/admin/tunnels")]).then(function (r) {
        users = r[0] || []; live = {};
        (r[1] || []).forEach(function (tn) { if (tn.owner) live[tn.owner] = (live[tn.owner] || 0) + 1; });
        paint();
      }).catch(function (x) { toast(x.message, true); });
    }
    load();
    var view = document.getElementById("view");
    view.querySelector("#q").addEventListener("input", function (e) { q = e.target.value.trim().toLowerCase(); paint(); });
    view.querySelector("#add").addEventListener("click", function () {
      modal("<h3>" + t("new_user") + '</h3><form id="nu"><div class="field"><label>' + t("username") + '</label><input name="username" required minlength="3"></div><div class="field"><label>' + t("email") + '</label><input name="email" type="email" required></div><div class="field"><label>' + t("password") + '</label><input name="password" type="password" minlength="8" required autocomplete="new-password"></div><div class="field"><label>' + t("role") + '</label><select name="role"><option value="user">user</option><option value="admin">admin</option></select></div><div class="row"><button type="button" class="btn btn-ghost" data-close>' + t("cancel") + '</button><button class="btn btn-primary">' + t("create") + "</button></div></form>",
        function (root, close) {
          root.querySelector("form").addEventListener("submit", function (e) {
            e.preventDefault();
            api("POST", "/api/admin/users", Object.fromEntries(new FormData(e.target).entries())).then(function () { close(); toast(t("saved")); load(); }).catch(function (x) { toast(x.message, true); });
          });
        });
    });
    view.addEventListener("click", function (e) {
      var b;
      if ((b = e.target.closest("[data-role]"))) {
        api("POST", "/api/admin/users/" + b.getAttribute("data-role") + "/role", { role: b.getAttribute("data-to") }).then(load).catch(function (x) { toast(x.message, true); });
      } else if ((b = e.target.closest("[data-key]"))) {
        api("POST", "/api/admin/users/" + b.getAttribute("data-key") + "/api-key").then(function (r) {
          modal("<h3>" + t("new_key") + "</h3>" + codeRow(r.api_key) + '<div class="row"><button class="btn btn-primary" data-close>OK</button></div>');
        }).catch(function (x) { toast(x.message, true); });
      } else if ((b = e.target.closest("[data-del]"))) {
        var id = b.getAttribute("data-del");
        confirmBox(t("del_user_q") + " " + b.getAttribute("data-name"), t("del_user_d"), t("del"), true).then(function (ok) {
          if (ok) api("DELETE", "/api/admin/users/" + id).then(load).catch(function (x) { toast(x.message, true); });
        });
      }
    });
  }

  function viewSecurity() {
    shell("security", t("nav_security"), '<div class="page-head"><div><h1>' + t("nav_security") + "</h1><p>" + t("sec_sub") + '</p></div></div><div class="cols two"><div class="panel"><div class="panel-head"><h3>' + t("blocked") + '</h3></div><div class="panel-body"><form id="bf" class="toolbar" style="margin-bottom:12px"><input name="ip" placeholder="203.0.113.10" required style="flex:1;min-width:150px"><select name="minutes"><option value="60">' + t("m60") + '</option><option value="1440" selected>' + t("m1440") + '</option><option value="10080">' + t("m10080") + '</option><option value="43200">' + t("m43200") + '</option></select><input name="reason" placeholder="' + t("reason") + '" style="flex:1;min-width:120px"><button class="btn btn-danger btn-sm">' + t("block") + '</button></form><div id="bl"></div></div></div><div class="panel"><div class="panel-head"><h3>' + t("ports") + '</h3></div><div class="panel-body" id="pp"></div></div></div><div class="panel" style="margin-top:18px"><div class="panel-head"><h3>' + t("claims") + '</h3></div><div class="panel-body flush" id="cl"></div></div>');
    function load() {
      api("GET", "/api/admin/blocks").then(function (b) {
        var ips = Object.keys(b || {});
        document.getElementById("bl").innerHTML = ips.length ? '<table class="tbl"><thead><tr><th>IP</th><th>' + t("until") + "</th><th>" + t("reason") + "</th><th></th></tr></thead><tbody>" +
          ips.map(function (ip) { return '<tr><td class="mono">' + esc(ip) + "</td><td>" + date(b[ip].until) + "</td><td>" + esc(b[ip].reason || "") + '</td><td class="actions"><button class="btn btn-ghost btn-sm" data-unblock="' + esc(ip) + '">' + t("unblock") + "</button></td></tr>"; }).join("") + "</tbody></table>"
          : '<div class="empty">' + t("none_blocked") + "</div>";
      }).catch(function (x) { toast(x.message, true); });
      api("GET", "/api/admin/ports").then(function (p) {
        document.getElementById("pp").innerHTML = '<dl class="kv"><dt>' + t("range") + "</dt><dd>" + p.start + " – " + p.end + " (" + p.total + ")</dd><dt>" + t("available") + "</dt><dd>" + p.available + "</dd><dt>" + t("in_use") + "</dt><dd>" + p.in_use + "</dd><dt>" + t("excluded") + '</dt><dd class="mono">' + esc(p.excluded_list || t("na")) + "</dd><dt>" + t("host_busy") + '</dt><dd><div class="chips">' + ((p.host_busy_ports || []).map(function (x) { return '<span class="chip">' + x + "</span>"; }).join("") || t("na")) + "</div></dd></dl>" +
          '<div class="meter" style="margin-top:14px"><i style="width:' + pct(p.in_use, p.total - p.excluded) + '%"></i></div>';
      }).catch(function () {});
      api("GET", "/api/admin/subdomains").then(function (c) {
        document.getElementById("cl").innerHTML = (c || []).length ? '<div class="scroll-x"><table class="tbl"><thead><tr><th>' + t("nav_subdomains") + "</th><th>" + t("owner") + "</th><th>" + t("created") + "</th><th></th></tr></thead><tbody>" +
          c.map(function (s) { return '<tr><td class="mono">' + esc(s.subdomain) + "</td><td>" + esc(s.username) + "</td><td>" + date(s.created_at) + '</td><td class="actions"><button class="btn btn-ghost btn-sm" data-rel="' + esc(s.subdomain) + '">' + t("release") + "</button></td></tr>"; }).join("") + "</tbody></table></div>"
          : '<div class="empty">' + t("none_subs") + "</div>";
      }).catch(function () {});
    }
    load();
    var view = document.getElementById("view");
    view.querySelector("#bf").addEventListener("submit", function (e) {
      e.preventDefault();
      var d = Object.fromEntries(new FormData(e.target).entries()); d.minutes = Number(d.minutes);
      api("POST", "/api/admin/blocks", d).then(function () { e.target.reset(); toast(t("saved")); load(); }).catch(function (x) { toast(x.message, true); });
    });
    view.addEventListener("click", function (e) {
      var b;
      if ((b = e.target.closest("[data-unblock]"))) api("DELETE", "/api/admin/blocks/" + encodeURIComponent(b.getAttribute("data-unblock"))).then(load).catch(function (x) { toast(x.message, true); });
      else if ((b = e.target.closest("[data-rel]"))) api("DELETE", "/api/admin/subdomains/" + encodeURIComponent(b.getAttribute("data-rel"))).then(load).catch(function (x) { toast(x.message, true); });
    });
  }

  function viewSite() {
    shell("site", t("nav_site"), '<div class="page-head"><div><h1>' + t("nav_site") + "</h1><p>" + t("site_sub") + '</p></div></div><form id="sf"><div class="empty">…</div></form>');
    api("GET", "/api/admin/site-settings").then(function (s) {
      s.ad_slots = s.ad_slots || {}; s.sponsor = s.sponsor || {}; s.announcement = s.announcement || {};
      function inp(name, label, val, hint, type) { return '<div class="field"><label>' + label + '</label><input name="' + name + '" type="' + (type || "text") + '" value="' + esc(val == null ? "" : val) + '">' + (hint ? '<span class="hint">' + hint + "</span>" : "") + "</div>"; }
      function chk(name, label, val) { return '<div class="field"><label class="check"><input type="checkbox" name="' + name + '"' + (val ? " checked" : "") + "> " + label + "</label></div>"; }
      function panel(title, body) { return '<div class="panel"><div class="panel-head"><h3>' + title + '</h3></div><div class="panel-body">' + body + "</div></div>"; }
      var html = '<div class="cols two"><div class="stack">' +
        panel(t("ads"), chk("ads_enabled", t("ads_on"), s.ads_enabled) + inp("adsense_client", t("ads_client"), s.adsense_client, t("ads_client_h")) + '<div class="form-grid two">' + inp("slot_home_mid", t("slot_home"), s.ad_slots.home_mid) + inp("slot_docs_bottom", t("slot_docs"), s.ad_slots.docs_bottom) + "</div>" + '<div class="field"><label>' + t("ads_txt") + '</label><textarea name="ads_txt">' + esc(s.ads_txt || "") + "</textarea></div>") +
        panel(t("seo"), inp("analytics_id", t("ga"), s.analytics_id, "G-XXXXXXXXXX") + inp("google_verification", t("gsv"), s.google_verification) + inp("bing_verification", t("bing"), s.bing_verification)) +
        panel(t("policy"), chk("allow_registration", t("reg_on"), s.allow_registration) + '<div class="form-grid two">' + inp("max_tunnels_per_user", t("max_t"), s.max_tunnels_per_user, "", "number") + inp("max_subdomains_per_user", t("max_s"), s.max_subdomains_per_user, "", "number") + "</div>" + inp("subdomain_idle_days", t("idle_days"), s.subdomain_idle_days, "", "number")) +
        '</div><div class="stack">' +
        panel(t("sponsor"), chk("sp_active", t("sp_on"), s.sponsor.active) + inp("sp_label", t("sp_label"), s.sponsor.label) + inp("sp_text", t("sp_text"), s.sponsor.text) + inp("sp_url", t("sp_url"), s.sponsor.url, "", "url")) +
        panel(t("ann"), chk("an_active", t("ann_on"), s.announcement.active) + inp("an_text", t("ann_text"), s.announcement.text) + inp("an_url", t("ann_url"), s.announcement.url, "", "url") + '<div class="field"><label>' + t("ann_level") + '</label><select name="an_level">' + ["info", "warn", "success"].map(function (l) { return '<option value="' + l + '"' + (s.announcement.level === l ? " selected" : "") + ">" + l + "</option>"; }).join("") + "</select></div>") +
        panel(t("contact"), inp("contact_email", t("c_email"), s.contact_email, "", "email") + inp("abuse_email", t("a_email"), s.abuse_email, "", "email") + inp("donate_url", t("donate"), s.donate_url, "", "url")) +
        '</div></div><div style="position:sticky;bottom:0;padding:14px 0;background:linear-gradient(transparent,var(--bg) 40%)"><button class="btn btn-primary">' + t("save") + "</button></div>";
      var form = document.getElementById("sf"); form.innerHTML = html;
      form.addEventListener("submit", function (e) {
        e.preventDefault();
        var f = form.elements, v = function (n) { return (f[n].value || "").trim(); }, c = function (n) { return !!f[n].checked; };
        var out = {
          ads_enabled: c("ads_enabled"), adsense_client: v("adsense_client"), ads_txt: f.ads_txt.value,
          ad_slots: { home_mid: v("slot_home_mid"), docs_bottom: v("slot_docs_bottom") },
          analytics_id: v("analytics_id"), google_verification: v("google_verification"), bing_verification: v("bing_verification"),
          allow_registration: c("allow_registration"), max_tunnels_per_user: Number(v("max_tunnels_per_user")) || 0, max_subdomains_per_user: Number(v("max_subdomains_per_user")) || 0, subdomain_idle_days: Number(v("subdomain_idle_days")) || 0,
          sponsor: { active: c("sp_active"), label: v("sp_label"), text: v("sp_text"), url: v("sp_url") },
          announcement: { active: c("an_active"), text: v("an_text"), url: v("an_url"), level: v("an_level") },
          contact_email: v("contact_email"), abuse_email: v("abuse_email"), donate_url: v("donate_url")
        };
        api("PUT", "/api/admin/site-settings", out).then(function () { toast(t("saved")); }).catch(function (x) { toast(x.message, true); });
      });
    }).catch(function (x) { toast(x.message, true); });
  }

  // ------------------------------------------------------------------ render
  function render() {
    clearInterval(pollTimer); liveListeners = []; currentPaint = null;
    var r = route();
    if (!token) {
      stopLive();
      return renderAuth(r === "register" && pub.allow_registration ? "register" : "login");
    }
    if (!me) {
      api("GET", "/api/profile").then(function (p) { me = { username: p.username, role: p.role }; render(); }).catch(function () { logout(false); });
      return;
    }
    var admin = me.role === "admin";
    var adminViews = { system: viewSystem, all: viewAll, users: viewUsers, security: viewSecurity, site: viewSite };
    var userViews = { tunnels: viewTunnels, subdomains: viewSubdomains, account: viewAccount };
    if (admin && adminViews[r]) return adminViews[r]();
    if (userViews[r]) { if (!admin) stopLive(); return userViews[r](); }
    location.replace("#/" + (admin ? "system" : "tunnels"));
  }

  fetch("/api/public/site").then(function (r) { return r.json(); }).then(function (d) { pub = d || pub; }).catch(function () {}).then(render);
})();
