/* ProxVN File Share — shared helpers: theme, language, icons, toast.
   CSP-friendly: no inline handlers, no eval. */
(function () {
  "use strict";
  var store = {
    get: function (k) { try { return localStorage.getItem(k); } catch (e) { return null; } },
    set: function (k, v) { try { localStorage.setItem(k, v); } catch (e) {} }
  };

  var DICT = {
    en: {
      product: "File Share", signin: "Sign in", signin_sub: "Enter the username and password shared with you to open this folder.",
      username: "Username", password: "Password", show_pw: "Show password", hide_pw: "Hide password",
      signing: "Signing in…", bad_cred: "Wrong username or password. Please try again.", net_err: "Connection error — check your network and try again.",
      powered: "Powered by", theme: "Toggle dark mode", lang_other: "Tiếng Việt", lang_short: "VI",
      home: "Home", upload: "Upload", upload_files: "Upload files", upload_folder: "Upload folder", new_folder: "New folder", new_file: "New file",
      refresh: "Refresh", logout: "Sign out", search: "Filter this folder…", view_list: "List view", view_grid: "Grid view",
      name: "Name", size: "Size", modified: "Modified", items: "{n} items", folders: "{n} folders", files: "{n} files", no_match: "No items match “{q}”",
      empty: "This folder is empty", empty_hint: "Drop files here or use Upload.", empty_ro: "Nothing has been shared here yet.",
      open: "Open", preview: "Preview", download: "Download", edit: "Edit", rename: "Rename", del: "Delete", copy_link: "Copy WebDAV link", more: "More actions",
      cancel: "Cancel", create: "Create", save: "Save", saving: "Saving…", close: "Close",
      folder_name: "Folder name", file_name: "File name (e.g. note.txt)", new_name: "New name",
      del_q: "Delete “{n}”?", del_folder_d: "The folder and everything inside it will be permanently removed.", del_file_d: "This file will be permanently removed.",
      deleted: "Deleted", created: "Created", renamed: "Renamed", saved: "Saved", copied: "Link copied",
      err_load: "Could not load this folder", err_generic: "Something went wrong", err_forbidden: "This share is read-only",
      err_exists: "An item with that name already exists", err_name: "Names cannot contain / or \\",
      err_auth: "Session expired, please sign in again", err_big: "File is too large to edit in the browser (limit 2 MB)",
      err_conflict: "This file changed since you opened it. Reopen it before saving to avoid overwriting someone else's changes.", copy_failed: "Could not copy. Select and copy the link manually.",
      drop_title: "Drop to upload", drop_sub: "Files go into the current folder",
      uploading: "Uploading {d}/{t}", uploaded: "Uploaded {d}/{t}", up_fail: "{f} failed", retry: "Retry",
      read_only: "Read only", read_write: "Read & write", unsaved: "Discard unsaved changes?", lines: "{n} lines", dirty: "unsaved", folder: "Folder",
      no_preview: "No preview available for this file type."
    },
    vi: {
      product: "Chia sẻ file", signin: "Đăng nhập", signin_sub: "Nhập tên đăng nhập và mật khẩu được chia sẻ để mở thư mục này.",
      username: "Tên đăng nhập", password: "Mật khẩu", show_pw: "Hiện mật khẩu", hide_pw: "Ẩn mật khẩu",
      signing: "Đang đăng nhập…", bad_cred: "Sai tên đăng nhập hoặc mật khẩu. Vui lòng thử lại.", net_err: "Lỗi kết nối — kiểm tra mạng và thử lại.",
      powered: "Vận hành bởi", theme: "Đổi giao diện sáng/tối", lang_other: "English", lang_short: "EN",
      home: "Trang chủ", upload: "Tải lên", upload_files: "Tải file lên", upload_folder: "Tải thư mục lên", new_folder: "Thư mục mới", new_file: "File mới",
      refresh: "Làm mới", logout: "Đăng xuất", search: "Lọc trong thư mục…", view_list: "Dạng danh sách", view_grid: "Dạng lưới",
      name: "Tên", size: "Dung lượng", modified: "Sửa đổi", items: "{n} mục", folders: "{n} thư mục", files: "{n} file", no_match: "Không có mục nào khớp “{q}”",
      empty: "Thư mục trống", empty_hint: "Kéo thả file vào đây hoặc bấm Tải lên.", empty_ro: "Chưa có gì được chia sẻ ở đây.",
      open: "Mở", preview: "Xem trước", download: "Tải xuống", edit: "Chỉnh sửa", rename: "Đổi tên", del: "Xóa", copy_link: "Sao chép link WebDAV", more: "Thao tác khác",
      cancel: "Hủy", create: "Tạo", save: "Lưu", saving: "Đang lưu…", close: "Đóng",
      folder_name: "Tên thư mục", file_name: "Tên file (vd: note.txt)", new_name: "Tên mới",
      del_q: "Xóa “{n}”?", del_folder_d: "Thư mục và toàn bộ nội dung bên trong sẽ bị xóa vĩnh viễn.", del_file_d: "File này sẽ bị xóa vĩnh viễn.",
      deleted: "Đã xóa", created: "Đã tạo", renamed: "Đã đổi tên", saved: "Đã lưu", copied: "Đã sao chép link",
      err_load: "Không tải được thư mục", err_generic: "Đã có lỗi xảy ra", err_forbidden: "Thư mục này chỉ cho phép xem",
      err_exists: "Đã có mục trùng tên", err_name: "Tên không được chứa / hoặc \\",
      err_auth: "Phiên đăng nhập hết hạn, vui lòng đăng nhập lại", err_big: "File quá lớn để sửa trên trình duyệt (tối đa 2 MB)",
      err_conflict: "File đã thay đổi sau khi mở. Hãy mở lại trước khi lưu để tránh ghi đè thay đổi của người khác.", copy_failed: "Không thể sao chép. Hãy chọn và chép liên kết thủ công.",
      drop_title: "Thả để tải lên", drop_sub: "File sẽ vào thư mục hiện tại",
      uploading: "Đang tải {d}/{t}", uploaded: "Đã tải {d}/{t}", up_fail: "{f} lỗi", retry: "Thử lại",
      read_only: "Chỉ xem", read_write: "Đọc & ghi", unsaved: "Bỏ các thay đổi chưa lưu?", lines: "{n} dòng", dirty: "chưa lưu", folder: "Thư mục",
      no_preview: "Không xem trước được loại file này."
    }
  };

  var lang = store.get("pv-lang");
  if (lang !== "en" && lang !== "vi") lang = (navigator.language || "").toLowerCase().indexOf("vi") === 0 ? "vi" : "en";
  document.documentElement.lang = lang;

  function t(k, vars) {
    var s = (DICT[lang] && DICT[lang][k]) || DICT.en[k] || k;
    if (vars) for (var v in vars) s = s.split("{" + v + "}").join(vars[v]);
    return s;
  }

  // ---- Theme (same key as the main site) ----
  var root = document.documentElement;
  var saved = store.get("pv-theme");
  if (saved === "light" || saved === "dark") root.setAttribute("data-theme", saved);
  function currentTheme() {
    var a = root.getAttribute("data-theme");
    if (a) return a;
    return window.matchMedia && matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  }
  function syncThemeChrome() {
    var dark = currentTheme() === "dark";
    Array.prototype.forEach.call(document.querySelectorAll("[data-theme-toggle]"), function (b) {
      b.setAttribute("aria-pressed", dark ? "true" : "false");
    });
    Array.prototype.forEach.call(document.querySelectorAll('meta[name="theme-color"]'), function (m) {
      m.setAttribute("content", dark ? "#0b0b0b" : "#fafafa");
    });
  }

  var SPRITE = "/assets/icons.svg";
  function icon(id, cls) {
    var ns = "http://www.w3.org/2000/svg";
    var s = document.createElementNS(ns, "svg");
    s.setAttribute("class", "i" + (cls ? " " + cls : ""));
    s.setAttribute("aria-hidden", "true");
    var u = document.createElementNS(ns, "use");
    u.setAttribute("href", SPRITE + "#" + id);
    s.appendChild(u);
    return s;
  }

  // el("button.btn.btn-ghost", {type: "button", onclick: fn}, [children])
  function el(spec, attrs, kids) {
    var parts = spec.split(".");
    var n = document.createElement(parts[0] || "div");
    if (parts.length > 1) n.className = parts.slice(1).join(" ");
    if (attrs) for (var k in attrs) {
      var v = attrs[k];
      if (v === null || v === undefined || v === false) continue;
      if (k.indexOf("on") === 0 && typeof v === "function") n.addEventListener(k.slice(2), v);
      else if (k === "text") n.textContent = v;
      else n.setAttribute(k, v === true ? "" : v);
    }
    if (kids !== undefined) (Array.isArray(kids) ? kids : [kids]).forEach(function (c) {
      if (c === null || c === undefined || c === false) return;
      n.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
    });
    return n;
  }

  var toastEl, toastTimer;
  function toast(msg, isErr) {
    if (!toastEl) { toastEl = el("div.toast", { role: "status", "aria-live": "polite" }); document.body.appendChild(toastEl); }
    toastEl.textContent = msg;
    toastEl.classList.toggle("err", !!isErr);
    toastEl.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { toastEl.classList.remove("show"); }, isErr ? 4200 : 2400);
  }

  // Apply data-i18n / data-i18n-* attributes and wire the shared header controls.
  function applyI18n(scope) {
    var r = scope || document;
    Array.prototype.forEach.call(r.querySelectorAll("[data-i18n]"), function (n) { n.textContent = t(n.getAttribute("data-i18n")); });
    ["placeholder", "title", "aria-label"].forEach(function (a) {
      Array.prototype.forEach.call(r.querySelectorAll("[data-i18n-" + a + "]"), function (n) { n.setAttribute(a, t(n.getAttribute("data-i18n-" + a))); });
    });
  }

  function wireChrome() {
    Array.prototype.forEach.call(document.querySelectorAll("[data-theme-toggle]"), function (b) {
      b.addEventListener("click", function () {
        var next = currentTheme() === "dark" ? "light" : "dark";
        root.setAttribute("data-theme", next);
        store.set("pv-theme", next);
        syncThemeChrome();
      });
    });
    Array.prototype.forEach.call(document.querySelectorAll("[data-lang-toggle]"), function (b) {
      b.textContent = t("lang_short");
      b.setAttribute("title", t("lang_other"));
      b.setAttribute("aria-label", t("lang_other"));
      b.addEventListener("click", function () {
        store.set("pv-lang", lang === "vi" ? "en" : "vi");
        location.reload();
      });
    });
    applyI18n();
    syncThemeChrome();
  }
  if (window.matchMedia) {
    var themeMedia = window.matchMedia("(prefers-color-scheme: dark)");
    if (themeMedia.addEventListener) themeMedia.addEventListener("change", syncThemeChrome);
    else if (themeMedia.addListener) themeMedia.addListener(syncThemeChrome);
  }
  window.addEventListener("storage", function (event) {
    if (event.key !== "pv-theme") return;
    if (event.newValue === "light" || event.newValue === "dark") root.setAttribute("data-theme", event.newValue);
    else root.removeAttribute("data-theme");
    syncThemeChrome();
  });

  function request(url, options) {
    options = options || {};
    var controller = typeof AbortController !== "undefined" ? new AbortController() : null;
    var timer = controller ? setTimeout(function () { controller.abort(); }, 30000) : null;
    if (controller) options.signal = controller.signal;
    return fetch(url, options).then(function (response) { clearTimeout(timer); return response; }, function (err) { clearTimeout(timer); throw err; });
  }

  // Cap streamed reads as well as metadata: a file may grow after the listing loads.
  function readTextLimited(response, limit) {
    if (Number(response.headers.get("Content-Length")) > limit) {
      if (response.body && response.body.cancel) response.body.cancel().catch(function () {});
      return Promise.reject(new Error(t("err_big")));
    }
    if (!response.body || !response.body.getReader || typeof TextDecoder === "undefined") {
      return response.text().then(function (text) { if (new Blob([text]).size > limit) throw new Error(t("err_big")); return text; });
    }
    var reader = response.body.getReader(), decoder = new TextDecoder(), length = 0, chunks = [];
    function nextPart() {
      return new Promise(function (resolve, reject) {
        var timer = setTimeout(function () { reject(new Error(t("net_err"))); reader.cancel().catch(function () {}); }, 30000);
        reader.read().then(function (part) { clearTimeout(timer); resolve(part); }, function (err) { clearTimeout(timer); reject(err); });
      });
    }
    function read() {
      return nextPart().then(function (part) {
        if (part.done) { chunks.push(decoder.decode()); return chunks.join(""); }
        length += part.value.byteLength;
        if (length > limit) { reader.cancel().catch(function () {}); throw new Error(t("err_big")); }
        chunks.push(decoder.decode(part.value, { stream: true })); return read();
      });
    }
    return read();
  }

  window.PV = { t: t, lang: lang, icon: icon, el: el, toast: toast, store: store, applyI18n: applyI18n, wireChrome: wireChrome, request: request, readTextLimited: readTextLimited };
})();
