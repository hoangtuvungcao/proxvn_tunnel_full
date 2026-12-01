/* ProxVN File Share — folder browser on top of the WebDAV endpoint (/webdav). */
(function () {
  "use strict";
  var t = PV.t, el = PV.el, icon = PV.icon, toast = PV.toast, store = PV.store;
  var DAV = "/webdav";
  var EDIT_LIMIT = 2 * 1024 * 1024;

  var state = {
    path: "/",          // decoded, always starts and ends with "/"
    items: [],
    canWrite: false,
    view: store.get("pv-fs-view") === "grid" ? "grid" : "list",
    sort: store.get("pv-fs-sort") || "name",
    dir: store.get("pv-fs-dir") === "desc" ? "desc" : "asc",
    q: "",
    loadSeq: 0
  };

  var $ = function (id) { return document.getElementById(id); };
  var listing = $("listing"), crumbs = $("crumbs"), meta = $("meta"), filter = $("filter");

  // ------------------------------------------------------------ paths & types
  function encPath(p) { return p.split("/").map(encodeURIComponent).join("/"); }
  function davURL(p) { return DAV + encPath(p); }
  function safeDecode(s) { try { return decodeURIComponent(s); } catch (e) { return s; } }
  function joinPath(dir, name, isDir) { return dir + name + (isDir ? "/" : ""); }
  function parentOf(p) { var s = p.replace(/\/$/, ""); return s.slice(0, s.lastIndexOf("/") + 1) || "/"; }
  function ext(name) { var i = name.lastIndexOf("."); return i > 0 ? name.slice(i + 1).toLowerCase() : ""; }

  var KINDS = {
    image: "jpg jpeg png gif webp svg bmp ico avif heic",
    video: "mp4 webm mov mkv avi ogv m4v",
    audio: "mp3 wav flac ogg m4a aac opus",
    archive: "zip rar 7z tar gz tgz bz2 xz zst iso",
    code: "js mjs ts tsx jsx go py rb rs java kt c h cpp hpp cs php sh bash zsh ps1 bat cmd html htm css scss json yaml yml toml xml sql lua swift dart vue svelte ini conf env dockerfile makefile",
    doc: "pdf doc docx odt rtf txt md markdown log epub csv",
    sheet: "xls xlsx ods tsv",
    bin: "exe dll so dylib bin msi deb rpm apk dmg app jar"
  };
  var KIND_ICON = { folder: "folder", image: "image", video: "video", audio: "music", archive: "archive", code: "file-code", doc: "file-text", sheet: "sheet", bin: "cog", file: "file" };
  var kindOf = (function () {
    var map = {};
    Object.keys(KINDS).forEach(function (k) { KINDS[k].split(" ").forEach(function (e) { map[e] = k; }); });
    return function (it) {
      if (it.dir) return "folder";
      var e = ext(it.name) || it.name.toLowerCase();
      return map[e] || "file";
    };
  })();
  var BINARY = "exe dll so dylib bin iso img msi deb rpm apk dmg jar class o a zip rar 7z tar gz tgz bz2 xz zst mp4 mkv avi mov webm ogv m4v mp3 wav flac ogg m4a aac opus jpg jpeg png gif bmp webp tiff ico avif heic pdf epub doc docx xls xlsx ppt pptx odt ods odp woff woff2 ttf otf sqlite db".split(" ");
  function isEditable(it) { return !it.dir && BINARY.indexOf(ext(it.name)) === -1; }
  function previewKind(it) {
    if (it.dir) return null;
    var e = ext(it.name), k = kindOf(it);
    if (k === "image" && e !== "heic") return "image";
    if (k === "video" && /^(mp4|webm|mov|ogv|m4v)$/.test(e)) return "video";
    if (k === "audio" && /^(mp3|wav|ogg|m4a|aac|opus|flac)$/.test(e)) return "audio";
    if (e === "pdf") return "pdf";
    return null;
  }

  function fmtSize(b) {
    if (!b) return "0 B";
    var u = ["B", "KB", "MB", "GB", "TB"], i = Math.min(u.length - 1, Math.floor(Math.log(b) / Math.log(1024)));
    var v = b / Math.pow(1024, i);
    return (v >= 100 || i === 0 ? Math.round(v) : v.toFixed(1)) + " " + u[i];
  }
  var dtf;
  try { dtf = new Intl.DateTimeFormat(PV.lang === "vi" ? "vi-VN" : "en-GB", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" }); } catch (e) { dtf = null; }
  function fmtDate(d) { if (!d || isNaN(d)) return ""; return dtf ? dtf.format(d) : d.toLocaleString(); }

  // ------------------------------------------------------------ network
  function req(method, path, opts) {
    opts = opts || {};
    return PV.request(path, {
      method: method, credentials: "same-origin", headers: opts.headers || {}, body: opts.body
    }).then(function (r) {
      if (r.status === 401) { toast(t("err_auth"), true); setTimeout(function () { location.href = "/login"; }, 900); throw new Error("auth"); }
      return r;
    });
  }
  function httpError(r) {
    if (r.status === 403) return t("err_forbidden");
    if (r.status === 405 || r.status === 412) return t("err_exists");
    return t("err_generic") + " (" + r.status + ")";
  }

  function parseListing(xmlText, base) {
    var doc = new DOMParser().parseFromString(xmlText, "application/xml");
    if (doc.getElementsByTagName("parsererror").length) throw new Error(t("err_load"));
    var resp = doc.getElementsByTagNameNS("DAV:", "response");
    var out = [];
    var baseNorm = base.replace(/\/$/, "");
    for (var i = 0; i < resp.length; i++) {
      var r = resp[i];
      var hrefEl = r.getElementsByTagNameNS("DAV:", "href")[0];
      if (!hrefEl) continue;
      var href = hrefEl.textContent.trim();
      try { var url = new URL(href, location.origin); if (url.origin !== location.origin) continue; href = url.pathname; } catch (e) { continue; }
      if (href !== DAV && href.indexOf(DAV + "/") !== 0) continue;
      href = href.slice(DAV.length);
      var segments = href.split("/").map(safeDecode);
      if (segments.some(function (segment) { return segment && !validName(segment); })) continue;
      var p = segments.join("/");
      if (p.charAt(0) !== "/") p = "/" + p;
      if (p.replace(/\/$/, "") === baseNorm) continue; // the folder itself
      var isDir = r.getElementsByTagNameNS("DAV:", "collection").length > 0;
      var lenEl = r.getElementsByTagNameNS("DAV:", "getcontentlength")[0];
      var modEl = r.getElementsByTagNameNS("DAV:", "getlastmodified")[0];
      var name = p.replace(/\/$/, "").split("/").pop();
      if (!name || parentOf(p) !== base) continue;
      out.push({
        name: name, dir: isDir,
        path: joinPath(base, name, isDir),
        size: lenEl ? parseInt(lenEl.textContent, 10) || 0 : 0,
        mtime: modEl ? new Date(modEl.textContent) : null
      });
    }
    return out;
  }

  function load(path, keepScroll) {
    var seq = ++state.loadSeq;
    state.path = path;
    renderCrumbs();
    if (!keepScroll) renderSkeleton();
    return req("PROPFIND", davURL(path), { headers: { Depth: "1" } }).then(function (r) {
      if (r.status === 404) { if (path !== "/") { go("/"); } throw new Error("404"); }
      if (!r.ok) throw new Error(httpError(r));
      return r.text();
    }).then(function (txt) {
      if (seq !== state.loadSeq) return;
      state.items = parseListing(txt, path);
      render();
    }).catch(function (e) {
      if (seq !== state.loadSeq || e.message === "auth" || e.message === "404") return;
      listing.replaceChildren(emptyBox("alert", t("err_load"), e.message, el("button.btn.btn-ghost", { type: "button", onclick: function () { load(state.path); } }, [icon("refresh"), t("refresh")])));
      meta.textContent = "";
    });
  }

  // ------------------------------------------------------------ routing (hash keeps back/forward + reload working)
  function pathFromHash() {
    var h = location.hash.replace(/^#/, "");
    if (!h || h.charAt(0) !== "/") return "/";
    var segments = h.split("/").map(safeDecode);
    if (segments.some(function (segment) { return segment && !validName(segment); })) return "/";
    var p = segments.join("/");
    return p.charAt(p.length - 1) === "/" ? p : p + "/";
  }
  function go(path) {
    var h = "#" + encPath(path);
    if (location.hash === h) load(path); else location.hash = h;
  }
  window.addEventListener("hashchange", function () { state.q = ""; filter.value = ""; load(pathFromHash()); window.scrollTo(0, 0); });

  // ------------------------------------------------------------ rendering
  function renderCrumbs() {
    var parts = state.path.split("/").filter(Boolean);
    var kids = [];
    var home = el("a", { href: "#/", title: t("home") }, [icon("home"), el("span", { text: parts.length ? "" : t("home") })]);
    if (!parts.length) home = el("span.cur", null, [icon("home"), t("home")]);
    kids.push(home);
    var acc = "/";
    parts.forEach(function (p, i) {
      acc += p + "/";
      kids.push(icon("chevron", "sep"));
      kids.push(i === parts.length - 1 ? el("span.cur", { text: p, "aria-current": "page" }) : el("a", { href: "#" + encPath(acc), text: p }));
    });
    crumbs.replaceChildren.apply(crumbs, kids);
    crumbs.scrollLeft = crumbs.scrollWidth;
    document.title = (parts.length ? parts[parts.length - 1] + " · " : "") + t("product") + " · ProxVN";
  }

  function renderSkeleton() {
    var box = el("div.files.list");
    for (var i = 0; i < 6; i++) box.appendChild(el("div.skel"));
    listing.replaceChildren(box);
    meta.textContent = "";
  }

  function emptyBox(ic, title, sub, action) {
    return el("div.empty", null, [el("div.ft" + (ic === "folder" ? ".folder" : ""), null, icon(ic)), el("b", { text: title }), sub ? el("span", { text: sub }) : null, action ? el("div", null, action) : null]);
  }

  function sorted() {
    var q = state.q.toLowerCase();
    var arr = state.items.filter(function (it) { return !q || it.name.toLowerCase().indexOf(q) !== -1; });
    var m = state.dir === "desc" ? -1 : 1;
    var coll = typeof Intl !== "undefined" && Intl.Collator ? new Intl.Collator(undefined, { numeric: true, sensitivity: "base" }) : null;
    arr.sort(function (a, b) {
      if (a.dir !== b.dir) return a.dir ? -1 : 1;
      var r = 0;
      if (state.sort === "size") r = a.size - b.size;
      else if (state.sort === "date") r = (a.mtime ? a.mtime.getTime() : 0) - (b.mtime ? b.mtime.getTime() : 0);
      if (!r) r = coll ? coll.compare(a.name, b.name) : a.name.localeCompare(b.name);
      return r * m;
    });
    return arr;
  }

  function render() {
    var items = sorted();
    var nd = state.items.filter(function (i) { return i.dir; }).length, nf = state.items.length - nd;
    meta.replaceChildren(el("span", { text: t("folders", { n: nd }) }), el("span", { text: t("files", { n: nf }) }));
    Array.prototype.forEach.call(document.querySelectorAll("[data-view]"), function (b) { b.setAttribute("aria-pressed", b.getAttribute("data-view") === state.view ? "true" : "false"); });

    if (!state.items.length) {
      listing.replaceChildren(emptyBox("folder", t("empty"), state.canWrite ? t("empty_hint") : t("empty_ro"),
        state.canWrite ? el("button.btn.btn-primary", { type: "button", onclick: pickFiles }, [icon("upload"), t("upload")]) : null));
      return;
    }
    if (!items.length) { listing.replaceChildren(emptyBox("search", t("no_match", { q: state.q }))); return; }

    var box = el("div.files." + state.view, { role: "list" });
    box.style.setProperty("--acts-w", (state.canWrite ? 136 : 92) + "px");
    if (state.view === "list") box.appendChild(listHead());
    items.forEach(function (it) { box.appendChild(row(it)); });
    listing.replaceChildren(box);
  }

  function listHead() {
    function col(cls, key, label) {
      var b = el("button", { type: "button", onclick: function () { setSort(key); } }, [label]);
      if (state.sort === key) { b.appendChild(icon("arrow-up")); b.setAttribute("data-dir", state.dir); }
      return el("span." + cls, null, b);
    }
    return el("div.head", { role: "presentation" }, [col("h-name", "name", t("name")), col("h-size", "size", t("size")), col("h-date", "date", t("modified")), el("span.h-act")]);
  }
  function setSort(key) {
    if (state.sort === key) state.dir = state.dir === "asc" ? "desc" : "asc";
    else { state.sort = key; state.dir = key === "name" ? "asc" : "desc"; }
    store.set("pv-fs-sort", state.sort); store.set("pv-fs-dir", state.dir);
    render();
  }

  function row(it) {
    var kind = kindOf(it);
    var ft = el("span.ft." + (kind === "file" ? "bin" : kind), null, icon(KIND_ICON[kind]));
    var thumb = el("span.thumb", null, ft);
    if (state.view === "grid" && kind === "image" && previewKind(it) && it.size < 15 * 1024 * 1024) {
      var img = el("img", { src: davURL(it.path), alt: "", loading: "lazy", decoding: "async" });
      img.addEventListener("load", function () { ft.remove(); });
      img.addEventListener("error", function () { img.remove(); });
      thumb.appendChild(img);
    }
    var subTxt = state.view === "grid" ? (it.dir ? t("folder") : fmtSize(it.size))
      : it.dir ? fmtDate(it.mtime) : fmtSize(it.size) + (it.mtime ? " · " + fmtDate(it.mtime) : "");
    var open = el("button.open", { type: "button", title: it.name, onclick: function () { activate(it); } }, [
      thumb,
      el("span.txt", null, [el("span.nm", { text: it.name }), el("span.sub", { text: subTxt })]),
      el("span.sz", { text: it.dir ? "—" : fmtSize(it.size) }),
      el("span.dt", { text: fmtDate(it.mtime) })
    ]);
    var acts = el("span.acts");
    if (!it.dir) acts.appendChild(el("a.icon-btn.q", { href: davURL(it.path), download: it.name, title: t("download"), "aria-label": t("download") + " " + it.name }, icon("download")));
    if (state.canWrite) acts.appendChild(el("button.icon-btn.q.danger", { type: "button", title: t("del"), "aria-label": t("del") + " " + it.name, onclick: function () { confirmDelete(it); } }, icon("trash")));
    acts.appendChild(el("button.icon-btn", { type: "button", title: t("more"), "aria-label": t("more") + ": " + it.name, "aria-haspopup": "menu", onclick: function (e) { openMenu(it, e.currentTarget); } }, icon("more")));
    var li = el("div.file", { role: "listitem" }, [open, acts]);
    li.addEventListener("contextmenu", function (e) { e.preventDefault(); openMenu(it, null, e.clientX, e.clientY); });
    return li;
  }

  function activate(it) {
    if (it.dir) return go(it.path);
    if (previewKind(it)) return openViewer(it);
    if (isEditable(it)) return state.canWrite ? openEditor(it) : openTextViewer(it);
    download(it);
  }

  function download(it) {
    var a = el("a", { href: davURL(it.path), download: it.name });
    document.body.appendChild(a); a.click(); a.remove();
  }

  // ------------------------------------------------------------ overlays (menu / modal) with focus restore + Esc
  var layers = [];
  function pushLayer(node, onClose) {
    var prev = document.activeElement;
    var closed = false;
    var layer = { node: node, close: function () {
      if (closed) return; closed = true;
      // Stop playback and release network resources before removing a preview.
      Array.prototype.forEach.call(node.querySelectorAll("video, audio"), function (media) { media.pause(); media.removeAttribute("src"); media.load(); });
      node.remove(); layers.splice(layers.indexOf(layer), 1); if (!layers.length) document.body.classList.remove("overlay-open");
      if (onClose) onClose(); if (prev && prev.isConnected && prev.focus) prev.focus();
    } };
    layers.push(layer);
    document.body.classList.add("overlay-open");
    document.body.appendChild(node);
    return layer;
  }
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && layers.length) { e.preventDefault(); layers[layers.length - 1].tryClose ? layers[layers.length - 1].tryClose() : layers[layers.length - 1].close(); }
  });

  function openMenu(it, anchor, x, y) {
    var items = [];
    function add(ic, label, fn, danger) {
      items.push(el("button" + (danger ? ".danger" : ""), { type: "button", role: "menuitem", onclick: function () { layer.close(); fn(); } }, [icon(ic), label]));
    }
    if (it.dir) add("folder", t("open"), function () { go(it.path); });
    else if (previewKind(it)) add("eye", t("preview"), function () { openViewer(it); });
    else if (isEditable(it) && !state.canWrite) add("eye", t("preview"), function () { openTextViewer(it); });
    if (!it.dir) add("download", t("download"), function () { download(it); });
    if (state.canWrite && isEditable(it)) add("pencil", t("edit"), function () { openEditor(it); });
    add("link", t("copy_link"), function () { copyText(location.origin + davURL(it.path)); });
    if (state.canWrite) {
      items.push(el("hr"));
      add("rename", t("rename"), function () { promptName("rename", it); });
      add("trash", t("del"), function () { confirmDelete(it); }, true);
    }
    var kind = kindOf(it);
    var head = el("div.mh", null, [el("span.ft." + (kind === "file" ? "bin" : kind), null, icon(KIND_ICON[kind])), el("span.nm", { text: it.name })]);
    var menu = el("div.menu", { role: "menu" }, [head].concat(items));
    var bg = el("div.sheet-bg", { onclick: function () { layer.close(); } });
    var wrap = el("div", null, [bg, menu]);
    var layer = pushLayer(wrap);
    // position near anchor/cursor (desktop); CSS turns it into a bottom sheet on phones
    var r = anchor ? anchor.getBoundingClientRect() : { left: x, right: x, top: y, bottom: y };
    var mw = menu.offsetWidth, mh = menu.offsetHeight, vw = window.innerWidth, vh = window.innerHeight;
    var left = Math.min(Math.max(8, (anchor ? r.right - mw : r.left)), vw - mw - 8);
    var top = r.bottom + 4; if (top + mh > vh - 8) top = Math.max(8, r.top - mh - 4);
    menu.style.left = left + "px"; menu.style.top = top + "px";
    var first = menu.querySelector("button"); if (first) first.focus();
    menu.addEventListener("keydown", function (e) {
      var btns = Array.prototype.slice.call(menu.querySelectorAll("button")), i = btns.indexOf(document.activeElement);
      if (e.key === "ArrowDown") { e.preventDefault(); btns[(i + 1) % btns.length].focus(); }
      if (e.key === "ArrowUp") { e.preventDefault(); btns[(i - 1 + btns.length) % btns.length].focus(); }
      if (e.key === "Tab") { e.preventDefault(); layer.close(); }
    });
  }

  function modal(opts) {
    var body = el("div.modal-body", null, opts.body);
    var foot = el("div.modal-foot", null, opts.foot);
    var closeBtn = el("button.icon-btn.plain", { type: "button", "aria-label": t("close"), onclick: function () { layer.tryClose ? layer.tryClose() : layer.close(); } }, icon("x"));
    var box = el("div.modal" + (opts.wide ? ".wide" : ""), { role: "dialog", "aria-modal": "true", "aria-label": opts.title }, [el("div.modal-head", null, [el("h3", { text: opts.title }), closeBtn]), body, foot]);
    var bg = el("div.modal-bg", null, box);
    bg.addEventListener("mousedown", function (e) { if (e.target === bg) { layer.tryClose ? layer.tryClose() : layer.close(); } });
    var layer = pushLayer(bg, opts.onClose);
    trapFocus(box);
    return layer;
  }
  function trapFocus(box) {
    box.addEventListener("keydown", function (e) {
      if (e.key !== "Tab") return;
      var f = Array.prototype.filter.call(box.querySelectorAll('button, [href], input, textarea, select, audio[controls], video[controls], iframe, [tabindex="0"]'), function (n) { return !n.disabled && n.offsetParent !== null; });
      if (!f.length) return;
      if (e.shiftKey && document.activeElement === f[0]) { e.preventDefault(); f[f.length - 1].focus(); }
      else if (!e.shiftKey && document.activeElement === f[f.length - 1]) { e.preventDefault(); f[0].focus(); }
    });
  }

  // ------------------------------------------------------------ create / rename / delete
  function validName(n) { return n && n !== "." && n !== ".." && !/[\/\\\x00-\x1f\x7f]/.test(n); }

  function promptName(mode, it) {
    var title = mode === "folder" ? t("new_folder") : mode === "file" ? t("new_file") : t("rename");
    var input = el("input", { type: "text", value: it ? it.name : "", placeholder: mode === "folder" ? t("folder_name") : mode === "file" ? t("file_name") : t("new_name"), "aria-label": title, autocomplete: "off", autocapitalize: "none", spellcheck: "false" });
    var err = el("div.alert", { hidden: true, role: "alert" });
    var ok = el("button.btn.btn-primary", { type: "submit" }, mode === "rename" ? t("save") : t("create"));
    var form = el("form", { novalidate: true }, [err, input]);
    var layer = modal({ title: title, body: form, foot: [el("button.btn.btn-ghost", { type: "button", onclick: function () { layer.close(); } }, t("cancel")), ok] });
    ok.addEventListener("click", function (e) { e.preventDefault(); submit(); });
    form.addEventListener("submit", function (e) { e.preventDefault(); submit(); });
    input.focus();
    if (it && !it.dir && it.name.lastIndexOf(".") > 0) input.setSelectionRange(0, it.name.lastIndexOf(".")); else input.select();

    function fail(msg) { err.replaceChildren(icon("alert"), el("span", { text: msg })); err.hidden = false; ok.classList.remove("busy"); input.focus(); }
    function submit() {
      if (ok.classList.contains("busy")) return;
      var name = input.value.trim();
      if (!name || (it && name === it.name)) { layer.close(); return; }
      if (!validName(name)) return fail(t("err_name"));
      if (state.items.some(function (x) { return x.name === name; })) return fail(t("err_exists"));
      ok.classList.add("busy");
      var p;
      if (mode === "folder") p = req("MKCOL", davURL(state.path + name));
      else if (mode === "file") p = req("PUT", davURL(state.path + name), { body: "", headers: { "If-None-Match": "*" } });
      else p = req("MOVE", davURL(it.path), { headers: { Destination: davURL(joinPath(parentOf(it.path), name, it.dir)), Overwrite: "F" } });
      p.then(function (r) {
        if (!r.ok) return fail(httpError(r));
        layer.close();
        toast(mode === "rename" ? t("renamed") : t("created"));
        load(state.path, true).then(function () {
          if (mode === "file") { var n = state.items.filter(function (x) { return x.name === name; })[0]; if (n) openEditor(n); }
        });
      }).catch(function (e) { if (e.message !== "auth") fail(t("err_generic")); });
    }
  }

  function confirmDelete(it) {
    var go2 = el("button.btn.btn-danger", { type: "button" }, [icon("trash"), t("del")]);
    var layer = modal({
      title: t("del_q", { n: it.name }),
      body: el("p", { text: it.dir ? t("del_folder_d") : t("del_file_d") }),
      foot: [el("button.btn.btn-ghost", { type: "button", onclick: function () { layer.close(); } }, t("cancel")), go2]
    });
    go2.focus();
    go2.addEventListener("click", function () {
      if (go2.disabled) return;
      go2.disabled = true;
      go2.classList.add("busy");
      req("DELETE", davURL(it.path)).then(function (r) {
        layer.close();
        if (!r.ok && r.status !== 404) { toast(httpError(r), true); return; }
        toast(t("deleted"));
        load(state.path, true);
      }).catch(function (e) { layer.close(); if (e.message !== "auth") toast(t("err_generic"), true); });
    });
  }

  function copyText(s) {
    function fallback() {
      var ta = el("textarea", { readonly: true }); ta.value = s; ta.style.position = "fixed"; ta.style.opacity = "0";
      document.body.appendChild(ta); ta.select();
      var copied = false; try { copied = document.execCommand("copy"); } catch (e) {}
      toast(copied ? t("copied") : t("copy_failed"), !copied);
      ta.remove();
    }
    if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(s).then(function () { toast(t("copied")); }, fallback);
    else fallback();
  }

  // ------------------------------------------------------------ editor
  function openEditor(it) {
    if (it.size > EDIT_LIMIT) { toast(t("err_big"), true); return; }
    var etag = "";
    req("GET", davURL(it.path), { headers: { "Cache-Control": "no-cache" } }).then(function (r) {
      if (!r.ok) throw new Error(httpError(r));
      etag = r.headers.get("ETag") || "";
      return PV.readTextLimited(r, EDIT_LIMIT);
    }).then(function (text) {
      var ln = el("div.ln", { "aria-hidden": "true" });
      var ta = el("textarea", { spellcheck: "false", autocapitalize: "off", autocomplete: "off", "aria-label": it.name });
      ta.setAttribute("wrap", "off");
      ta.value = text;
      var info = el("span.editor-meta");
      var original = text;
      function sync() {
        var n = ta.value.split("\n").length, s = "";
        for (var i = 1; i <= n; i++) s += i + "\n";
        ln.textContent = s;
        info.textContent = t("lines", { n: n }) + (ta.value !== original ? " · " + t("dirty") : "");
      }
      ta.addEventListener("input", sync);
      ta.addEventListener("scroll", function () { ln.scrollTop = ta.scrollTop; });
      ta.addEventListener("keydown", function (e) {
        if (e.key === "Tab" && !e.shiftKey && !e.ctrlKey && !e.metaKey) {
          e.preventDefault();
          var s = ta.selectionStart, en = ta.selectionEnd;
          ta.setRangeText("\t", s, en, "end"); sync();
        }
        if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") { e.preventDefault(); save(); }
      });
      var saveBtn = el("button.btn.btn-primary", { type: "button", onclick: function () { save(); } }, [icon("save"), t("save")]);
      var layer = modal({
        title: it.name, wide: true,
        body: el("div.editor", null, [ln, ta]),
        foot: [info, el("button.btn.btn-ghost", { type: "button", onclick: function () { layer.tryClose(); } }, t("close")), saveBtn]
      });
      layer.tryClose = function () { if (ta.value === original || confirm(t("unsaved"))) layer.close(); };
      var beforeUnload = function (event) { if (ta.value !== original) { event.preventDefault(); event.returnValue = ""; } };
      window.addEventListener("beforeunload", beforeUnload);
      var closeEditor = layer.close;
      layer.close = function () { window.removeEventListener("beforeunload", beforeUnload); closeEditor(); };
      sync();
      ta.focus(); ta.setSelectionRange(0, 0); ta.scrollTop = 0;

      function save() {
        if (saveBtn.classList.contains("busy")) return;
        saveBtn.classList.add("busy");
        var body = ta.value;
        var headers = { "Content-Type": "text/plain; charset=utf-8" };
        if (etag && etag.indexOf("W/") !== 0) headers["If-Match"] = etag;
        req("PUT", davURL(it.path), { body: body, headers: headers }).then(function (r) {
          saveBtn.classList.remove("busy");
          if (r.status === 412) { toast(t("err_conflict"), true); return; }
          if (!r.ok) { toast(httpError(r), true); return; }
          etag = r.headers.get("ETag") || "";
          original = body; sync();
          toast(t("saved"));
          load(state.path, true);
        }).catch(function (e) { saveBtn.classList.remove("busy"); if (e.message !== "auth") toast(t("err_generic"), true); });
      }
    }).catch(function (e) { if (e.message !== "auth") toast(e.message || t("err_generic"), true); });
  }

  // ------------------------------------------------------------ viewer (image / video / audio / pdf / text)
  function openViewer(it) {
    var media = sorted().filter(function (x) { return previewKind(x); });
    var idx = Math.max(0, media.indexOf(it));
    var body = el("div.viewer-body");
    var nm = el("span.nm");
    var dl = el("a.icon-btn", { title: t("download"), "aria-label": t("download") }, icon("download"));
    var prev = el("button.icon-btn", { type: "button", "aria-label": "Previous", title: "←" }, icon("chevron"));
    prev.firstChild.style.transform = "rotate(180deg)";
    var next = el("button.icon-btn", { type: "button", "aria-label": "Next", title: "→" }, icon("chevron"));
    var close = el("button.icon-btn", { type: "button", "aria-label": t("close"), title: t("close") }, icon("x"));
    var box = el("div.viewer", { role: "dialog", "aria-modal": "true" }, [el("div.viewer-bar", null, [nm, media.length > 1 ? prev : null, media.length > 1 ? next : null, dl, close]), body]);
    var layer = pushLayer(box, function () { document.removeEventListener("keydown", keys); });
    trapFocus(box);
    close.addEventListener("click", function () { layer.close(); });
    prev.addEventListener("click", function () { show(idx - 1); });
    next.addEventListener("click", function () { show(idx + 1); });
    body.addEventListener("click", function (e) { if (e.target === body) layer.close(); });
    function keys(e) {
      if (layers[layers.length - 1] !== layer) return;
      if (e.key === "ArrowLeft") show(idx - 1);
      if (e.key === "ArrowRight") show(idx + 1);
    }
    document.addEventListener("keydown", keys);
    // swipe left/right on touch screens
    var sx = null;
    body.addEventListener("touchstart", function (e) { sx = e.touches.length === 1 ? e.touches[0].clientX : null; }, { passive: true });
    body.addEventListener("touchend", function (e) {
      if (sx === null || media.length < 2) return;
      var dx = e.changedTouches[0].clientX - sx;
      if (Math.abs(dx) > 60) show(idx + (dx < 0 ? 1 : -1));
      sx = null;
    });
    function show(i) {
      if (!media.length) return;
      idx = (i + media.length) % media.length;
      var m = media[idx], url = davURL(m.path), k = previewKind(m);
      nm.textContent = m.name; dl.setAttribute("href", url); dl.setAttribute("download", m.name);
      var node;
      if (k === "image") node = el("img", { src: url, alt: m.name });
      else if (k === "video") node = el("video", { src: url, controls: true, autoplay: true, playsinline: true });
      else if (k === "audio") node = el("audio", { src: url, controls: true, autoplay: true });
      else if (k === "pdf") node = el("iframe", { src: url, title: m.name, sandbox: "", referrerpolicy: "no-referrer" });
      Array.prototype.forEach.call(body.querySelectorAll("video, audio"), function (media) { media.pause(); media.removeAttribute("src"); media.load(); });
      body.replaceChildren(node || el("p", { text: t("no_preview") }));
    }
    show(idx);
    close.focus();
  }

  function openTextViewer(it) {
    if (it.size > EDIT_LIMIT) { download(it); return; }
    req("GET", davURL(it.path)).then(function (r) { if (!r.ok) throw new Error(httpError(r)); return PV.readTextLimited(r, EDIT_LIMIT); }).then(function (text) {
      var close = el("button.icon-btn", { type: "button", "aria-label": t("close") }, icon("x"));
      var dl = el("a.icon-btn", { href: davURL(it.path), download: it.name, "aria-label": t("download") }, icon("download"));
      var box = el("div.viewer", { role: "dialog", "aria-modal": "true" }, [el("div.viewer-bar", null, [el("span.nm", { text: it.name }), dl, close]), el("div.viewer-body", null, el("pre", { text: text }))]);
      var layer = pushLayer(box);
      trapFocus(box);
      close.addEventListener("click", function () { layer.close(); });
      close.focus();
    }).catch(function (e) { if (e.message !== "auth") toast(e.message || t("err_generic"), true); });
  }

  // ------------------------------------------------------------ upload (progress, folders, drag & drop)
  var tray = null, queue = [], active = 0, done = 0, failed = 0, total = 0, made = {};
  var CONCURRENCY = 3;

  function pickFiles() { $("fileInput").click(); }
  $("fileInput").addEventListener("change", function (e) { enqueue(Array.prototype.map.call(e.target.files, function (f) { return { file: f, rel: f.name }; })); e.target.value = ""; });
  $("dirInput").addEventListener("change", function (e) { enqueue(Array.prototype.map.call(e.target.files, function (f) { return { file: f, rel: f.webkitRelativePath || f.name }; })); e.target.value = ""; });

  function ensureTray() {
    if (tray) return tray;
    var title = el("span");
    var list = el("div.tray-list");
    var x = el("button.icon-btn.plain", { type: "button", "aria-label": t("close"), hidden: true, onclick: function () { tray.node.remove(); tray = null; } }, icon("x"));
    var node = el("div.tray", { role: "status", "aria-live": "polite" }, [el("div.tray-head", null, [icon("upload"), title, x]), list]);
    document.body.appendChild(node);
    tray = { node: node, title: title, list: list, x: x };
    return tray;
  }
  function updateTray() {
    if (!tray) return;
    var busy = active > 0 || queue.length > 0;
    tray.title.textContent = (busy ? t("uploading", { d: done, t: total }) : t("uploaded", { d: done - failed, t: total })) + (failed ? " · " + t("up_fail", { f: failed }) : "");
    tray.x.hidden = busy;
  }

  function enqueue(entries) {
    if (!entries.length) return;
    if (!state.canWrite) { toast(t("err_forbidden"), true); return; }
    if (!active && !queue.length) { done = 0; failed = 0; total = 0; made = {}; if (tray) tray.list.replaceChildren(); }
    ensureTray();
    var base = state.path;
    entries.forEach(function (en) {
      var rel = en.rel.replace(/^\/+/, "");
      if (!rel || rel.split("/").some(function (segment) { return !validName(segment); })) { toast(t("err_name"), true); return; }
      var bar = el("i"), st = el("span.s", { text: "0%" });
      var item = el("div.tray-item", null, [el("div.r", null, [el("span.n", { text: rel, title: rel }), st]), el("div.bar", null, bar)]);
      tray.list.appendChild(item);
      queue.push({ file: en.file, dest: base + rel, base: base, bar: bar, st: st });
      total++;
    });
    updateTray();
    pump();
  }

  function mkdirs(job) {
    // create each missing parent folder once (MKCOL on an existing folder returns 405 — fine)
    var rel = job.dest.slice(job.base.length).split("/");
    rel.pop();
    var p = Promise.resolve(), acc = job.base;
    rel.forEach(function (seg) {
      acc += seg + "/";
      var dir = acc;
      if (!made[dir]) made[dir] = p.then(function () { return req("MKCOL", davURL(dir)).then(function (response) { if (!response.ok && response.status !== 405) throw new Error(httpError(response)); }); });
      p = made[dir];
    });
    return p;
  }

  function pump() {
    while (active < CONCURRENCY && queue.length) (function (job) {
      active++;
      mkdirs(job).then(function () { return put(job); }).then(function () {
        job.bar.className = "ok"; job.bar.style.width = "100%"; job.st.className = "s ok"; job.st.replaceChildren(icon("check"));
      }, function (msg) {
        failed++; job.bar.className = "err"; job.bar.style.width = "100%"; job.st.className = "s err"; if (msg) job.st.textContent = msg.message || msg; else job.st.replaceChildren(icon("x"));
      }).then(function () {
        active--; done++; updateTray();
        if (!active && !queue.length) { load(state.path, true); if (!failed) setTimeout(function () { if (tray && !active && !queue.length) { tray.node.remove(); tray = null; } }, 3500); }
        pump();
      });
    })(queue.shift());
  }

  function put(job) {
    return new Promise(function (resolve, reject) {
      var x = new XMLHttpRequest();
      x.open("PUT", davURL(job.dest));
      x.withCredentials = true;
      x.setRequestHeader("If-None-Match", "*");
      var stallTimer;
      function watchProgress() { clearTimeout(stallTimer); stallTimer = setTimeout(function () { x.abort(); }, 120000); }
      watchProgress();
      x.upload.onprogress = function (e) {
        watchProgress();
        if (!e.lengthComputable) return;
        var pc = Math.round(e.loaded / e.total * 100);
        job.bar.style.width = pc + "%"; job.st.textContent = pc + "%";
      };
      x.onload = function () {
        if (x.status === 401) { location.href = "/login"; return reject("401"); }
        if (x.status >= 200 && x.status < 300) resolve(); else reject(x.status === 403 ? t("read_only") : x.status === 412 ? t("err_exists") : String(x.status));
      };
      x.onerror = function () { reject(t("net_err").split("—")[0].trim()); };
      x.onabort = function () { reject(t("net_err").split("—")[0].trim()); };
      x.onloadend = function () { clearTimeout(stallTimer); };
      x.send(job.file);
    });
  }

  // Drag & drop anywhere on the page, including whole folders (webkitGetAsEntry is supported by Chrome, Edge, Firefox, Safari).
  var drop = $("drop"), dragDepth = 0;
  function hasFiles(e) { var ty = e.dataTransfer && e.dataTransfer.types; return ty && Array.prototype.indexOf.call(ty, "Files") !== -1; }
  window.addEventListener("dragenter", function (e) { if (!hasFiles(e) || !state.canWrite) return; e.preventDefault(); dragDepth++; drop.hidden = false; });
  window.addEventListener("dragover", function (e) { if (!hasFiles(e) || !state.canWrite) return; e.preventDefault(); e.dataTransfer.dropEffect = "copy"; });
  window.addEventListener("dragleave", function (e) { if (!hasFiles(e)) return; dragDepth = Math.max(0, dragDepth - 1); if (!dragDepth) drop.hidden = true; });
  window.addEventListener("drop", function (e) {
    if (!hasFiles(e)) return;
    e.preventDefault(); dragDepth = 0; drop.hidden = true;
    if (!state.canWrite) { toast(t("err_forbidden"), true); return; }
    var items = e.dataTransfer.items;
    var entries = [];
    if (items && items.length && items[0].webkitGetAsEntry) {
      for (var i = 0; i < items.length; i++) { var en = items[i].webkitGetAsEntry(); if (en) entries.push(en); }
      Promise.all(entries.map(function (en) { return walk(en, ""); })).then(function (lists) { enqueue([].concat.apply([], lists)); });
    } else {
      enqueue(Array.prototype.map.call(e.dataTransfer.files, function (f) { return { file: f, rel: f.name }; }));
    }
  });
  function walk(entry, prefix) {
    return new Promise(function (resolve) {
      if (entry.isFile) { entry.file(function (f) { resolve([{ file: f, rel: prefix + f.name }]); }, function () { resolve([]); }); return; }
      if (!entry.isDirectory) { resolve([]); return; }
      var reader = entry.createReader(), all = [];
      (function readBatch() {
        reader.readEntries(function (batch) {
          if (!batch.length) {
            Promise.all(all.map(function (c) { return walk(c, prefix + entry.name + "/"); })).then(function (l) {
              var flat = [].concat.apply([], l);
              resolve(flat.length ? flat : []);
            });
            return;
          }
          all = all.concat(Array.prototype.slice.call(batch));
          readBatch();
        }, function () { resolve([]); });
      })();
    });
  }

  // ------------------------------------------------------------ wiring
  PV.wireChrome();
  $("uploadBtn").addEventListener("click", pickFiles);
  $("fab").addEventListener("click", pickFiles);
  $("uploadDirBtn").addEventListener("click", function () { $("dirInput").click(); });
  $("newFolderBtn").addEventListener("click", function () { promptName("folder"); });
  $("newFileBtn").addEventListener("click", function () { promptName("file"); });
  $("refreshBtn").addEventListener("click", function () { load(state.path, true); });
  $("logoutBtn").addEventListener("click", function () {
    PV.request("/api/logout", { method: "POST", credentials: "same-origin" }).then(function (response) { if (!response.ok) throw new Error(t("err_generic")); location.replace("/login"); }).catch(function () { toast(t("net_err"), true); });
  });
  Array.prototype.forEach.call(document.querySelectorAll("[data-view]"), function (b) {
    b.addEventListener("click", function () { state.view = b.getAttribute("data-view"); store.set("pv-fs-view", state.view); render(); });
  });
  var ft;
  filter.addEventListener("input", function () { clearTimeout(ft); ft = setTimeout(function () { state.q = filter.value.trim(); render(); }, 80); });
  document.addEventListener("keydown", function (e) {
    if (layers.length) return;
    var tag = (document.activeElement && document.activeElement.tagName) || "";
    if (e.key === "/" && tag !== "INPUT" && tag !== "TEXTAREA") { e.preventDefault(); filter.focus(); }
    if (e.key === "Backspace" && tag !== "INPUT" && tag !== "TEXTAREA" && state.path !== "/") { e.preventDefault(); go(parentOf(state.path)); }
  });

  // Folder pickers don't work on iOS/iPadOS Safari — hide the button there.
  var iOS = /iP(hone|ad|od)/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
  if (iOS || !("webkitdirectory" in document.createElement("input"))) $("uploadDirBtn").hidden = true;

  function applyPerms() {
    Array.prototype.forEach.call(document.querySelectorAll("[data-w]"), function (n) { n.hidden = !state.canWrite || (n.id === "uploadDirBtn" && (iOS || !("webkitdirectory" in document.createElement("input")))); });
    var p = $("perm");
    p.textContent = state.canWrite ? t("read_write") : t("read_only");
    p.className = "perm" + (state.canWrite ? " rw" : "");
    p.hidden = false;
  }

  applyPerms();
  PV.request("/api/info", { credentials: "same-origin" }).then(function (r) {
    if (r.status === 401) { location.replace("/login"); throw new Error("auth"); }
    return r.ok ? r.json() : null;
  }).then(function (info) {
    if (info && typeof info.write === "boolean") state.canWrite = info.write;
  }).catch(function () {}).then(function () {
    applyPerms();
    load(pathFromHash());
  });
})();
