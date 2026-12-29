(function () {
  "use strict";
  var S = { boot: null, view: "browse", category: null, detail: null, cyber: [], winget: [], cats: [], updates: null,
            query: "", typeFilter: "all", jobs: {}, updatesLoading: false };
  var sbUserScroll = 0;
  var WHY = "https://www.veteranprepper.org/p/why-its-free.html";

  function el(tag, attrs, children) {
    var n = document.createElement(tag);
    attrs = attrs || {};
    Object.keys(attrs).forEach(function (k) {
      if (k === "text") n.textContent = attrs[k];
      else if (k === "onclick") n.addEventListener("click", attrs[k]);
      else if (attrs[k] !== null && attrs[k] !== undefined) n.setAttribute(k, attrs[k]);
    });
    (children || []).forEach(function (c) { if (c) n.appendChild(typeof c === "string" ? document.createTextNode(c) : c); });
    return n;
  }

  function api(path, opts) {
    opts = opts || {};
    var init = { method: opts.method || "GET", headers: { "X-WCAS-Token": window.__wcasToken } };
    if (opts.body !== undefined) { init.headers["Content-Type"] = "application/json"; init.body = JSON.stringify(opts.body); }
    return fetch(path, init).then(function (r) { return r.json().then(function (j) { if (!r.ok) throw new Error(j.error || ("HTTP " + r.status)); return j; }); });
  }

  function toast(msg) {
    var t = document.getElementById("toast");
    t.textContent = msg;
    t.classList.remove("hidden");
    clearTimeout(toast.timer);
    toast.timer = setTimeout(function () { t.classList.add("hidden"); }, 4000);
  }

  function openLink(url) { api("/api/open", { method: "POST", body: { url: url } }).catch(function (e) { toast(e.message); }); }

  function applyTheme(pref) {
    var dark = pref === "dark" || (pref === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches);
    document.documentElement.setAttribute("data-theme", dark ? "dark" : "light");
    document.documentElement.setAttribute("data-theme-pref", pref);
    try { localStorage.setItem("wcas-theme", pref); } catch (e) {}
    var btn = document.getElementById("theme-toggle");
    if (btn) {
      var lbl = dark ? "Light Mode" : "Dark Mode";
      btn.textContent = lbl;
      btn.setAttribute("aria-label", "Switch to " + lbl);
      btn.title = "Switch to " + lbl;
    }
  }
  window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", function () {
    if ((document.documentElement.getAttribute("data-theme-pref") || "system") === "system") applyTheme("system");
  });

  function whySentence() {
    var a = el("a", { href: WHY, text: "Why It's Free!" });
    a.addEventListener("click", function (e) { e.preventDefault(); openLink(WHY); });
    return el("p", { class: "muted" }, ["Cyberdeck App Store is free for everyone. Read why here: ", a, "."]);
  }

  function icon(item, lg) {
    var i = el("div", { class: "appicon" + (lg ? " lg" : ""), "aria-hidden": "true", text: item.icon || "📦" });
    if (item.color && /^#[0-9a-fA-F]{6}$/.test(item.color)) i.classList.add("c-" + item.color.slice(1).toLowerCase());
    return i;
  }

  // ------------------------------------------------------------ nav
  function navButton(id, label, ico, current, onclick, count) {
    var b = el("button", { type: "button", onclick: onclick }, [el("span", { class: "ico", "aria-hidden": "true", text: ico }), el("span", { text: label })]);
    if (current) b.setAttribute("aria-current", "page");
    b.dataset.nav = id;
    if (count !== undefined && count !== null) b.appendChild(el("span", { class: "count", text: String(count) }));
    return b;
  }

  function updateCount() {
    if (!S.updates) return null;
    return S.updates.rows.filter(function (r) { return r.status === "update"; }).length;
  }

  function renderNav() {
    var main = document.getElementById("nav-main");
    var cats = document.getElementById("nav-cats");
    main.textContent = ""; cats.textContent = "";
    var v = S.view;
    main.appendChild(navButton("browse", "Browse", "🏬", v === "browse", function () { go("browse"); }));
    main.appendChild(navButton("library", "Library", "📚", v === "library", function () { go("library"); },
      S.winget.filter(function (w) { return w.installed; }).length + S.cyber.filter(function (c) { return c.installed; }).length));
    var ub = navButton("updates", "Updates", "🔄", v === "updates", function () { go("updates"); });
    var n = updateCount();
    if (n) ub.appendChild(el("span", { class: "count badge-count", text: String(n), "aria-label": n + (n === 1 ? " update" : " updates") }));
    main.appendChild(ub);
    main.appendChild(navButton("about", "About", "ℹ️", v === "about", function () { go("about"); }));
    cats.appendChild(el("div", { class: "nav-label", text: "Categories" }));
    cats.appendChild(navButton("cat-cyberdeck", "Cyberdeck", "🛡️", (v === "category" && S.category === "cyberdeck") || (v === "detail" && S.detail && S.detail.source === "cyberdeck" && S.detail.id !== "cyberdeck-os"), function () { go("category", "cyberdeck"); }, S.cyber.length));
    S.cats.forEach(function (c) {
      var cnt = S.winget.filter(function (w) { return w.category === c.id; }).length;
      cats.appendChild(navButton("cat-" + c.id, c.label, c.icon, v === "category" && S.category === c.id, function () { go("category", c.id); }, cnt));
    });
    var sc = document.getElementById("switch-card");
    if (v === "cyberdeck-os") sc.setAttribute("aria-current", "page"); else sc.removeAttribute("aria-current");
  }

  function go(view, category, detail) {
    S.view = view; S.category = category || null; S.detail = detail || null;
    if (view !== "search") { S.query = ""; var s = document.getElementById("search"); if (s.value) s.value = ""; }
    var sb = document.querySelector(".sidebar");
    var sbTop = (Date.now() - sbUserScroll < 1500) ? sb.scrollTop : 0;
    render();
    sb.scrollTop = sbTop;
    requestAnimationFrame(function () { sb.scrollTop = sbTop; });
    setTimeout(function () { sb.scrollTop = sbTop; }, 0);
    var c = document.getElementById("content");
    c.scrollTop = 0;
    c.focus({ preventScroll: true });
    if (view === "updates") loadUpdates(false);
  }

  // ------------------------------------------------------------ actions
  function refreshAll() {
    return Promise.all([
      api("/api/cyberdeck").then(function (r) { S.cyber = r.items || []; }),
      api("/api/winget").then(function (r) { S.winget = r.items || []; S.wingetAvailable = r.available; S.wingetError = r.error; }),
      api("/api/updates").then(function (r) { S.updates = r; })
    ]).then(render);
  }

  function startAction(source, action, id) {
    api("/api/action", { method: "POST", body: { source: source, action: action, id: id } }).then(function (r) {
      watchJob(r.job);
    }).catch(function (e) { toast(e.message); });
  }

  function watchJob(id) {
    document.getElementById("jobs").classList.remove("hidden");
    (function poll() {
      api("/api/job?id=" + encodeURIComponent(id)).then(function (j) {
        S.jobs[j.id] = j;
        renderJobs();
        if (j.state === "running") setTimeout(poll, 500);
        else { refreshAll(); if (S.view === "updates") loadUpdates(false); }
      }).catch(function () { setTimeout(poll, 1500); });
    })();
  }

  function renderJobs() {
    var box = document.getElementById("jobs");
    var ids = Object.keys(S.jobs);
    box.textContent = "";
    if (!ids.length) { box.classList.add("hidden"); document.querySelector(".main").classList.remove("has-jobs"); return; }
    document.querySelector(".main").classList.add("has-jobs");
    box.classList.remove("hidden");
    var head = el("div", { class: "section-head" }, [el("strong", { text: "Activity" }),
      el("button", { type: "button", class: "btn small", text: "Clear finished", onclick: function () {
        ids.forEach(function (k) { if (S.jobs[k].state !== "running") delete S.jobs[k]; });
        renderJobs();
      } })]);
    box.appendChild(head);
    ids.reverse().forEach(function (k) {
      var j = S.jobs[k];
      var stateText = j.state === "running" ? j.percent + "%" : (j.state === "done" ? "✓ Done" : "✕ Not finished");
      var row = el("div", { class: "job" }, [
        el("div", {}, [el("div", { class: "job-title", text: j.name || "All updates" }), el("div", { class: "muted", text: j.message })]),
        el("div", { class: "job-state " + j.state, text: stateText })
      ]);
      var p = el("div", { class: "progress", role: "progressbar", "aria-valuemin": "0", "aria-valuemax": "100", "aria-valuenow": String(j.percent) }, [el("div")]);
      p.firstChild.className = "p-" + (Math.round(j.percent / 5) * 5);
      row.appendChild(p);
      if (j.command) row.appendChild(el("div", { class: "job-log", text: j.command }));
      else if (j.log && j.log.length) row.appendChild(el("div", { class: "job-log", text: j.log.slice(-6).join("\n") }));
      box.appendChild(row);
    });
  }

  function wingetButtons(w, small) {
    var cls = "btn" + (small ? " small" : "");
    var out = [];
    if (w.status === "update") {
      out.push(el("button", { type: "button", class: cls + " primary", text: "Update", "aria-label": "Update " + w.name, onclick: function (e) { e.stopPropagation(); startAction("winget", "update", w.id); } }));
      out.push(el("button", { type: "button", class: cls + " danger", text: "Uninstall", "aria-label": "Uninstall " + w.name, onclick: function (e) { e.stopPropagation(); startAction("winget", "uninstall", w.id); } }));
    } else if (w.installed) {
      out.push(el("button", { type: "button", class: cls + " danger", text: "Uninstall", "aria-label": "Uninstall " + w.name, onclick: function (e) { e.stopPropagation(); startAction("winget", "uninstall", w.id); } }));
    } else {
      out.push(el("button", { type: "button", class: cls + " primary", text: "Install", "aria-label": "Install " + w.name, onclick: function (e) { e.stopPropagation(); startAction("winget", "install", w.id); } }));
    }
    return out;
  }

  function cyberButtons(c, small) {
    var cls = "btn" + (small ? " small" : "");
    var out = [];
    if (c.id === "cyberdeck-os") {
      out.push(el("button", { type: "button", class: cls + " primary", text: "Switch to Cyberdeck OS", onclick: function (e) { e.stopPropagation(); go("cyberdeck-os"); } }));
      return out;
    }
    if (c.installable) {
      if (c.status === "update") out.push(el("button", { type: "button", class: cls + " primary", text: "Update", onclick: function (e) { e.stopPropagation(); startAction("cyberdeck", "update", c.id); } }));
      else if (c.installed) out.push(el("button", { type: "button", class: cls + " danger", text: "Remove", onclick: function (e) { e.stopPropagation(); startAction("cyberdeck", "uninstall", c.id); } }));
      else out.push(el("button", { type: "button", class: cls + " primary", text: c.artifacts && c.artifacts[0] && c.artifacts[0].format === "zip" ? "Download" : "Install", onclick: function (e) { e.stopPropagation(); startAction("cyberdeck", "install", c.id); } }));
    } else {
      var url = c.download_url || c.homepage;
      if (url) out.push(el("button", { type: "button", class: cls, text: c.type === "bot" ? "Add bot" : "Open", onclick: function (e) { e.stopPropagation(); openLink(url); } }));
    }
    return out;
  }

  function statusBadgeW(w) {
    if (w.status === "update") return el("span", { class: "badge upd", text: "⬆ Update ready" });
    if (w.installed) return el("span", { class: "badge ok", text: "✓ On this PC" });
    return null;
  }

  function wingetCard(w) {
    var card = el("div", { class: "card", role: "button", tabindex: "0", "data-id": w.id });
    card.appendChild(el("div", { class: "card-top" }, [icon(w), el("div", { class: "card-text" }, [
      el("div", { class: "card-name", text: w.name }),
      el("div", { class: "publisher" }, [w.publisher, el("span", { class: "verified", title: "Publisher listed in the winget catalog", "aria-label": "winget publisher", text: " ✓" })])
    ])]));
    card.appendChild(el("div", { class: "card-tag", text: w.summary }));
    var foot = el("div", { class: "card-foot" });
    var badges = el("div", { class: "badges" }, [el("span", { class: "badge winget", text: "winget" }), statusBadgeW(w)]);
    foot.appendChild(badges);
    var acts = el("div", { class: "row-actions" }, wingetButtons(w, true));
    foot.appendChild(acts);
    card.appendChild(foot);
    function open() { go("detail", null, { source: "winget", id: w.id }); }
    card.addEventListener("click", open);
    card.addEventListener("keydown", function (e) { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); open(); } });
    return card;
  }

  function cyberBadge(c) {
    return el("span", { class: "badge type type-" + c.type, text: c.type_label });
  }

  function cyberCard(c) {
    var card = el("div", { class: "card", role: "button", tabindex: "0", "data-id": c.id });
    card.appendChild(el("div", { class: "card-top" }, [icon(c), el("div", { class: "card-text" }, [
      el("div", { class: "card-name", text: c.name }),
      el("div", { class: "card-tag", text: c.summary || c.type_label })
    ])]));
    var foot = el("div", { class: "card-foot" });
    var badges = el("div", { class: "badges" }, [el("span", { class: "badge src src-cyberdeck", text: "Cyberdeck" }), cyberBadge(c)]);
    if (c.status === "update") badges.appendChild(el("span", { class: "badge upd", text: "⬆ Update ready" }));
    else if (c.installed) badges.appendChild(el("span", { class: "badge ok", text: "✓ On this PC" }));
    foot.appendChild(badges);
    if (c.version) foot.appendChild(el("span", { class: "muted", text: "v" + c.version }));
    card.appendChild(foot);
    function open() { if (c.id === "cyberdeck-os") go("cyberdeck-os"); else go("detail", null, { source: "cyberdeck", id: c.id }); }
    card.addEventListener("click", open);
    card.addEventListener("keydown", function (e) { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); open(); } });
    return card;
  }

  function osBanner() {
    var b = S.boot;
    return el("section", { class: "os-banner", "aria-labelledby": "os-banner-title" }, [
      el("div", { class: "appicon os", "aria-hidden": "true", text: "💿" }),
      el("div", {}, [el("h2", { id: "os-banner-title", text: "Switch to Cyberdeck OS" }),
        el("p", { text: "Cyberdeck OS is a free, security-first Linux desktop based on Debian. Run it on Windows with the free Cyberdeck OS WSL2 Edition from the Microsoft Store, or read what it can do." })]),
      el("div", { class: "os-actions" }, [
        el("button", { type: "button", class: "btn primary", text: "Explore Cyberdeck OS", onclick: function () { go("cyberdeck-os"); } }),
        el("button", { type: "button", class: "btn", text: "Get the WSL2 Edition", onclick: function () { openLink(b.ms_store); } })
      ])
    ]);
  }

  function catLabel(id) {
    if (id === "cyberdeck") return "Cyberdeck";
    for (var i = 0; i < S.cats.length; i++) if (S.cats[i].id === id) return S.cats[i].label;
    return id;
  }

  // ------------------------------------------------------------ views
  function viewBrowse(c) {
    c.appendChild(el("h1", { text: "Browse" }));
    c.appendChild(el("p", { class: "lead", text: "Cyberdeck apps from VeteranPrepper, plus winget packages for Windows." }));
    c.appendChild(osBanner());
    var sec = el("section", { class: "section" });
    sec.classList.add("mt0");
    sec.appendChild(el("div", { class: "section-head" }, [el("h2", { text: "Cyberdeck" }),
      el("button", { type: "button", class: "btn small", text: "See all " + S.cyber.length, onclick: function () { go("category", "cyberdeck"); } })]));
    var g = el("div", { class: "grid" });
    S.cyber.filter(function (x) { return x.group === "Software"; }).slice(0, 6).forEach(function (x) { g.appendChild(cyberCard(x)); });
    sec.appendChild(g);
    c.appendChild(sec);

    var tiles = el("section", { class: "section" }, [el("div", { class: "section-head" }, [el("h2", { text: "Categories" })])]);
    var tg = el("div", { class: "cat-tiles" });
    S.cats.forEach(function (ct) {
      var n = S.winget.filter(function (w) { return w.category === ct.id; }).length;
      tg.appendChild(el("button", { type: "button", class: "cat-tile", onclick: function () { go("category", ct.id); } }, [
        el("span", { "aria-hidden": "true", text: ct.icon }), el("span", { text: ct.label }), el("span", { class: "count", text: String(n) })]));
    });
    tiles.appendChild(tg);
    c.appendChild(tiles);

    var pop = el("section", { class: "section" }, [el("div", { class: "section-head" }, [el("h2", { text: "Popular winget packages" })])]);
    var pg = el("div", { class: "grid" });
    S.winget.slice(0, 8).forEach(function (w) { pg.appendChild(wingetCard(w)); });
    pop.appendChild(pg);
    c.appendChild(pop);
  }

  function viewCyberdeck(c) {
    c.appendChild(el("h1", { text: "Cyberdeck" }));
    c.appendChild(el("p", { class: "lead", text: "Apps and tools from the VeteranPrepper / Cyberdeck workshop. " + S.cyber.length + " releases from the signed Unified Release System feed." }));
    var groups = ["Software", "Operating system", "Web apps", "Browser extensions", "Bots"];
    var labels = { "Software": "Windows software", "Operating system": "Operating system", "Web apps": "Web apps", "Browser extensions": "Browser extensions", "Bots": "Bots" };
    var filters = el("div", { class: "filters", role: "group", "aria-label": "Filter releases by type" });
    var opts = [["all", "All releases (" + S.cyber.length + ")"]];
    groups.forEach(function (gname) {
      var n = S.cyber.filter(function (x) { return x.group === gname; }).length;
      if (n) opts.push([gname, labels[gname] + " (" + n + ")"]);
    });
    opts.forEach(function (o) {
      filters.appendChild(el("button", { type: "button", class: "chip", "aria-pressed": S.typeFilter === o[0] ? "true" : "false", text: o[1], onclick: function () { S.typeFilter = o[0]; render(); } }));
    });
    c.appendChild(filters);
    if (!S.cyber.length) {
      c.appendChild(el("div", { class: "empty", text: "The signed release feed is not available right now. Check for updates later to load it again." }));
      return;
    }
    groups.forEach(function (gname) {
      if (S.typeFilter !== "all" && S.typeFilter !== gname) return;
      var list = S.cyber.filter(function (x) { return x.group === gname; });
      if (!list.length) return;
      var sec = el("section", { class: "release-group" }, [el("div", { class: "section-head" }, [el("h2", { text: labels[gname] }), el("span", { class: "muted", text: list.length + (list.length === 1 ? " release" : " releases") })])]);
      var g = el("div", { class: "grid" });
      list.forEach(function (x) { g.appendChild(cyberCard(x)); });
      sec.appendChild(g);
      c.appendChild(sec);
    });
  }

  function viewWingetCategory(c, cat) {
    var list = S.winget.filter(function (w) { return w.category === cat; });
    c.appendChild(el("h1", { text: catLabel(cat) }));
    c.appendChild(el("p", { class: "lead", text: list.length + " winget packages. Install, update and uninstall run through winget." }));
    if (S.wingetError) c.appendChild(el("div", { class: "notice", text: S.wingetError }));
    var filters = el("div", { class: "filters", role: "group", "aria-label": "Filter packages" });
    [["all", "All"], ["installed", "On this PC"], ["update", "Updates"]].forEach(function (o) {
      filters.appendChild(el("button", { type: "button", class: "chip", "aria-pressed": S.typeFilter === o[0] ? "true" : "false", text: o[1], onclick: function () { S.typeFilter = o[0]; render(); } }));
    });
    c.appendChild(filters);
    if (S.typeFilter === "installed") list = list.filter(function (w) { return w.installed; });
    if (S.typeFilter === "update") list = list.filter(function (w) { return w.status === "update"; });
    if (!list.length) { c.appendChild(el("div", { class: "empty", text: "No packages match this filter. Choose All to see every package in this category." })); return; }
    var g = el("div", { class: "grid" });
    list.forEach(function (w) { g.appendChild(wingetCard(w)); });
    c.appendChild(g);
  }

  function viewSearch(c) {
    var q = S.query.toLowerCase();
    var cy = S.cyber.filter(function (x) { return (x.name + " " + x.summary + " " + x.type_label).toLowerCase().indexOf(q) >= 0; });
    var wg = S.winget.filter(function (x) { return (x.name + " " + x.summary + " " + x.publisher + " " + x.id).toLowerCase().indexOf(q) >= 0; });
    c.appendChild(el("h1", { text: "Search results" }));
    c.appendChild(el("p", { class: "lead", text: (cy.length + wg.length) + " results for “" + S.query + "”" }));
    if (!cy.length && !wg.length) { c.appendChild(el("div", { class: "empty", text: "Nothing matches. Try a different name, publisher or category." })); return; }
    if (cy.length) {
      var s1 = el("section", {}, [el("div", { class: "section-head" }, [el("h2", { text: "Cyberdeck" })])]);
      var g1 = el("div", { class: "grid" }); cy.forEach(function (x) { g1.appendChild(cyberCard(x)); }); s1.appendChild(g1); c.appendChild(s1);
    }
    if (wg.length) {
      var s2 = el("section", { class: "section" }, [el("div", { class: "section-head" }, [el("h2", { text: "winget packages" })])]);
      var g2 = el("div", { class: "grid" }); wg.forEach(function (x) { g2.appendChild(wingetCard(x)); }); s2.appendChild(g2); c.appendChild(s2);
    }
  }

  function metaList(pairs) {
    var dl = el("dl", { class: "meta" });
    pairs.forEach(function (p) { if (p[1]) dl.appendChild(el("div", {}, [el("dt", { text: p[0] }), el("dd", { text: p[1], class: p[2] ? "mono" : "" })])); });
    return dl;
  }

  function backButton(to, cat) {
    return el("div", { class: "detail-back" }, [el("button", { type: "button", class: "btn small", text: "← Back", onclick: function () { go(to, cat); } })]);
  }

  function viewDetail(c) {
    var d = S.detail;
    if (d.source === "winget") {
      var w = S.winget.filter(function (x) { return x.id === d.id; })[0];
      if (!w) { go("browse"); return; }
      c.appendChild(backButton("category", w.category));
      var acts = el("div", { class: "detail-actions" }, wingetButtons(w, false));
      c.appendChild(el("div", { class: "detail-head" }, [icon(w, true), el("div", { class: "detail-title" }, [
        el("h1", { text: w.name }), el("div", { class: "publisher" }, [w.publisher, el("span", { class: "verified", text: " ✓" })]),
        el("div", { class: "badge-row" }, [el("span", { class: "badge winget", text: "winget" }), el("span", { class: "badge", text: catLabel(w.category) }), statusBadgeW(w)])]), acts]));
      c.appendChild(el("section", { class: "section prose" }, [el("h2", { text: "About this app" }), el("p", { class: "mt8", text: w.summary })]));
      c.appendChild(metaList([["Package id", w.id, true], ["Publisher", w.publisher], ["Version on this PC", w.installed || "Not on this PC"], ["Available version", w.available], ["Source", "winget"]]));
      return;
    }
    var x = S.cyber.filter(function (y) { return y.id === d.id; })[0];
    if (!x) { go("category", "cyberdeck"); return; }
    c.appendChild(backButton("category", "cyberdeck"));
    c.appendChild(el("div", { class: "detail-head" }, [icon(x, true), el("div", { class: "detail-title" }, [
      el("h1", { text: x.name }), el("div", { class: "muted", text: "VeteranPrepper" }),
      el("div", { class: "badge-row" }, [el("span", { class: "badge src src-cyberdeck", text: "Cyberdeck" }), cyberBadge(x),
        x.status === "update" ? el("span", { class: "badge upd", text: "⬆ Update ready" }) : (x.installed ? el("span", { class: "badge ok", text: "✓ On this PC" }) : null)])]),
      el("div", { class: "detail-actions" }, cyberButtons(x, false).concat(x.homepage ? [el("button", { type: "button", class: "btn", text: "Learn more", onclick: function () { openLink(x.homepage); } })] : []))]));
    c.appendChild(el("section", { class: "section prose" }, [el("h2", { text: "About this release" }), el("p", { class: "mt8", text: x.summary || x.type_label })]));
    if (x.install_method) c.appendChild(el("p", { class: "prose muted", text: "How to install: " + x.install_method }));
    var art = (x.artifacts || [])[0];
    c.appendChild(metaList([["Version", x.version || "Hosted"], ["On this PC", x.installed], ["Type", x.type_label], ["Platforms", (x.platforms || []).join(", ")],
      ["License", x.license], ["Windows download", art ? art.name : "", true], ["SHA-256", art ? art.sha256 : "", true]]));
  }

  function viewCyberdeckOS(c) {
    var b = S.boot;
    var os = S.cyber.filter(function (x) { return x.id === "cyberdeck-os"; })[0] || {};
    c.appendChild(backButton("browse"));
    c.appendChild(el("div", { class: "detail-head" }, [el("div", { class: "appicon lg os", "aria-hidden": "true", text: "💿" }),
      el("div", { class: "detail-title" }, [el("h1", { text: "Switch to Cyberdeck OS" }), el("p", { class: "lead", text: "A free, security-first Linux desktop based on Debian, from VeteranPrepper." }),
        el("div", { class: "badge-row" }, [el("span", { class: "badge type type-os", text: "Operating system" }), os.version ? el("span", { class: "badge", text: "Version " + os.version }) : null])]),
      el("div", { class: "detail-actions" }, [
        el("button", { type: "button", class: "btn primary", text: "Get the free WSL2 Edition", onclick: function () { openLink(b.ms_store); } }),
        el("button", { type: "button", class: "btn", text: "Cyberdeck OS page", onclick: function () { openLink(b.cyberdeck_os); } })])]));
    var about = el("section", { class: "section prose" }, [el("h2", { text: "What Cyberdeck OS is" }),
      el("p", { class: "mt8", text: "Cyberdeck OS is a free Linux desktop based on Debian. It puts prepping, homesteading and offline-first tools in one place, and it runs on everyday PCs." }),
      el("h2", { text: "Why switch" })]);
    about.appendChild(el("ul", { class: "feature-list" }, [
      el("li", { text: "It is free, open source and based on Debian." }),
      el("li", { text: "Cyberdeck App Store on Cyberdeck OS installs the Cyberdeck suite, Debian packages and Flatpak apps." }),
      el("li", { text: "AIME, your offline AI agent, runs on your own computer." }),
      el("li", { text: "On Windows, the WSL2 Edition runs Cyberdeck OS inside Windows, side by side with your Windows apps." })]));
    c.appendChild(about);
    var how = el("section", { class: "section prose" }, [el("h2", { text: "Two ways to start" }),
      el("p", { class: "mt8" }, ["Keep Windows and add Cyberdeck OS: install the free ", el("a", { href: b.ms_store, text: "Cyberdeck OS WSL2 Edition from the Microsoft Store", onclick: function (e) { e.preventDefault(); openLink(b.ms_store); } }), "."]),
      el("p", {}, ["Read features, screenshots and downloads on the ", el("a", { href: b.cyberdeck_os, text: "Cyberdeck OS page", onclick: function (e) { e.preventDefault(); openLink(b.cyberdeck_os); } }), "."])]);
    c.appendChild(how);
  }

  function viewLibrary(c) {
    c.appendChild(el("h1", { text: "Library" }));
    c.appendChild(el("p", { class: "lead", text: "Cyberdeck apps and winget packages on this PC." }));
    var rows = el("ul", { class: "rows release-rows" });
    var any = false;
    S.cyber.filter(function (x) { return x.installed; }).forEach(function (x) {
      any = true;
      rows.appendChild(el("li", {}, [icon(x), el("div", { class: "grow" }, [el("div", { class: "row-name", text: x.name }), el("div", { class: "muted", text: "Cyberdeck · " + x.type_label + " · " + x.installed })]),
        el("div", { class: "row-actions" }, cyberButtons(x, true))]));
    });
    S.winget.filter(function (w) { return w.installed; }).forEach(function (w) {
      any = true;
      rows.appendChild(el("li", {}, [icon(w), el("div", { class: "grow" }, [el("div", { class: "row-name", text: w.name }), el("div", { class: "muted", text: w.publisher + " · winget · " + w.installed })]),
        el("div", { class: "row-actions" }, wingetButtons(w, true))]));
    });
    if (!any) { c.appendChild(el("div", { class: "empty", text: "Nothing from this store is on this PC yet. Browse the Cyberdeck category or a winget category to install something." })); return; }
    c.appendChild(el("div", { class: "panel" }, [rows]));
  }

  function loadUpdates(refresh) {
    S.updatesLoading = true;
    api("/api/updates" + (refresh ? "?refresh=1" : "")).then(function (r) { S.updates = r; S.updatesLoading = false; render(); })
      .catch(function () { S.updatesLoading = false; });
  }

  function viewUpdates(c) {
    c.appendChild(el("h1", { text: "Updates" }));
    c.appendChild(el("p", { class: "lead", text: "Updates from the signed Unified Release System feed and from winget. Nothing installs until you choose an update button." }));
    var ups = S.updates ? S.updates.rows.filter(function (r) { return r.status === "update"; }) : [];
    var bar = el("div", { class: "toolbar" }, [
      el("button", { type: "button", class: "btn primary", text: "Update all" + (ups.length ? " (" + ups.length + ")" : ""), onclick: function () {
        api("/api/update-all", { method: "POST", body: {} }).then(function (r) { watchJob(r.job); }).catch(function (e) { toast(e.message); });
      } }),
      el("button", { type: "button", class: "btn", text: S.updatesLoading ? "Checking…" : "Check for updates", onclick: function () { S.updatesLoading = true; render(); loadUpdates(true); } })
    ]);
    if (!ups.length) bar.firstChild.setAttribute("disabled", "disabled");
    c.appendChild(bar);
    if (!S.updates) { c.appendChild(el("p", { class: "muted mt8", text: "Checking for updates…" })); return; }
    var f = S.updates.feed || {};
    c.appendChild(el("p", { class: "muted mt8", text: (f.ok ? "✓ Release feed signature verified (Ed25519), " + f.source + " copy from " + f.generated_at : "✕ Release feed signature check fails: " + (f.error || "")) +
      " · " + (S.updates.winget_available ? "✓ winget available" : "winget not found") }));
    if (S.updates.winget_error) c.appendChild(el("div", { class: "notice", text: S.updates.winget_error }));

    function table(title, rows, emptyText) {
      var sec = el("section", { class: "section" }, [el("div", { class: "section-head" }, [el("h2", { text: title }), el("span", { class: "muted", text: rows.length + (rows.length === 1 ? " item" : " items") })])]);
      if (!rows.length) { sec.appendChild(el("div", { class: "empty", text: emptyText })); c.appendChild(sec); return; }
      var ul = el("ul", { class: "rows release-rows" });
      rows.forEach(function (r) {
        var st = r.status === "update" ? el("span", { class: "badge upd status", text: "⬆ Update ready" }) :
          r.status === "current" ? el("span", { class: "badge ok status", text: "✓ Up to date" }) :
          r.status === "hosted" ? el("span", { class: "badge status", text: "Hosted online" }) : el("span", { class: "badge status", text: "Not on this PC" });
        var actions = el("div", { class: "row-actions" });
        if (r.status === "update" && r.action === "update") {
          actions.appendChild(el("button", { type: "button", class: "btn small primary", text: "Update", "aria-label": "Update " + r.name, onclick: function () { startAction(r.source, "update", r.id); } }));
        } else if (r.source === "cyberdeck") {
          actions.appendChild(el("button", { type: "button", class: "btn small", text: "View", "aria-label": "View " + r.name, onclick: function () { if (r.id === "cyberdeck-os") go("cyberdeck-os"); else go("detail", null, { source: "cyberdeck", id: r.id }); } }));
        }
        ul.appendChild(el("li", {}, [icon(r), el("div", { class: "grow" }, [el("div", { class: "row-name", text: r.name }),
          el("div", { class: "muted", text: (r.source === "cyberdeck" ? "Cyberdeck · " + r.type_label : r.publisher + " · winget") + " · on this PC: " + (r.installed || "—") + " · latest: " + (r.latest || "—") })]), st, actions]));
      });
      sec.appendChild(el("div", { class: "panel" }, [ul]));
      c.appendChild(sec);
    }
    var cy = S.updates.rows.filter(function (r) { return r.source === "cyberdeck"; });
    var wg = S.updates.rows.filter(function (r) { return r.source === "winget"; });
    table("Cyberdeck releases", cy, "The signed release feed lists no Cyberdeck releases right now.");
    table("winget packages", wg, "winget reports no updates for packages on this PC.");
  }

  function viewAbout(c) {
    var b = S.boot;
    c.appendChild(el("h1", { text: "About Cyberdeck App Store for Windows" }));
    c.appendChild(el("p", { class: "lead", text: "Version " + b.version }));
    var box = el("div", { class: "prose" });
    box.appendChild(el("p", { text: "Cyberdeck App Store for Windows brings the Cyberdeck apps from VeteranPrepper and winget packages for Windows into one place." }));
    box.appendChild(el("p", { text: "The Cyberdeck category comes first and lists only the VeteranPrepper releases that run on Windows, in a browser or on the web, from the signed Unified Release System feed. Windows software, the operating system, web apps, browser extensions and bots each carry a clear label." }));
    box.appendChild(el("p", { text: "The other categories show winget packages, such as Productivity, Media, Utilities, Development, Security, Communication, Games, Graphics and Education. Install, Update and Uninstall run through winget, and each command passes the package id as its own argument, never through a shell." }));
    box.appendChild(el("p", { text: "The Updates view checks the signed Unified Release System feed and winget, and lists every update with one-click Update and Update all." }));
    box.appendChild(el("p", { text: "The release feed carries an Ed25519 signature, and the store checks it every time it loads. The store ignores an unsigned or changed feed. Every Cyberdeck download passes a SHA-256 check before it opens, and a file that fails the check never opens." }));
    box.appendChild(el("p", { text: "Downloads come only from GitHub over HTTPS with TLS 1.2 or newer and full certificate checks. The store window is a local page served on 127.0.0.1 with a per-session token." }));
    box.appendChild(el("p", { text: "Switch to Cyberdeck OS stays one click away in the sidebar, for anyone who wants the free Linux desktop based on Debian." }));
    box.appendChild(el("p", { text: "Richard Colbert, a disabled Navy vet, makes Cyberdeck App Store and Cyberdeck OS." }));
    c.appendChild(box);
    var f = b.feed || {};
    c.appendChild(metaList([["Version", b.version], ["System", "Windows (" + b.arch + ")"], ["winget", b.winget_available ? "Available" : "Not found"],
      ["Release feed", f.ok ? "Signature verified · " + f.source : "Signature check fails"], ["Mode", b.dry_run ? "Dry run (nothing changes)" : "Normal"]]));
    c.appendChild(whySentence());
    if (b.start_view === "about") c.appendChild(el("div", { class: "toolbar" }, [el("button", { type: "button", class: "btn primary", text: "Open Browse", onclick: function () { go("browse"); } })]));
  }

  // ------------------------------------------------------------ render
  function render() {
    renderNav();
    var c = document.getElementById("content");
    c.textContent = "";
    if (!S.boot) { c.appendChild(el("p", { class: "muted", text: "Loading…" })); return; }
    if (S.view === "browse") viewBrowse(c);
    else if (S.view === "category" && S.category === "cyberdeck") viewCyberdeck(c);
    else if (S.view === "category") viewWingetCategory(c, S.category);
    else if (S.view === "search") viewSearch(c);
    else if (S.view === "library") viewLibrary(c);
    else if (S.view === "updates") viewUpdates(c);
    else if (S.view === "about") viewAbout(c);
    else if (S.view === "detail") viewDetail(c);
    else if (S.view === "cyberdeck-os") viewCyberdeckOS(c);
    document.title = "Cyberdeck App Store for Windows";
  }

  function boot() {
    api("/api/bootstrap").then(function (b) {
      S.boot = b;
      S.cats = b.categories || [];
      document.getElementById("brand-version").textContent = "for Windows · Version " + b.version;
      document.getElementById("env-chip").textContent = "Windows · " + b.arch + (b.winget_available ? " · winget" : "");
      if (b.dry_run) { var m = document.getElementById("mode-chip"); m.textContent = "Dry run: actions change nothing"; m.classList.remove("hidden"); }
      applyTheme(b.settings && b.settings.theme ? b.settings.theme : "system");
      S.view = b.start_view === "about" ? "about" : "browse";
      return refreshAll();
    }).then(function () { loadUpdates(false); }).catch(function () {
      document.getElementById("content").textContent = "The store cannot reach its own service. Close the window and open Cyberdeck App Store again.";
    });
  }

  document.getElementById("theme-toggle").addEventListener("click", function () {
    var next = document.documentElement.getAttribute("data-theme") === "dark" ? "light" : "dark";
    applyTheme(next);
    api("/api/settings", { method: "POST", body: { theme: next } }).catch(function () {});
  });
  document.getElementById("whyfree").addEventListener("click", function () { openLink(WHY); });
  document.getElementById("switch-card").addEventListener("click", function () { go("cyberdeck-os"); });
  var searchTimer = null;
  document.getElementById("search").addEventListener("input", function (e) {
    var q = e.target.value.trim();
    clearTimeout(searchTimer);
    searchTimer = setTimeout(function () {
      S.query = q;
      if (q) { S.view = "search"; S.category = null; S.detail = null; render(); }
      else if (S.view === "search") { go("browse"); }
    }, 120);
  });
  document.getElementById("search").addEventListener("keydown", function (e) {
    if (e.key === "Escape") { e.target.value = ""; S.query = ""; go("browse"); }
  });

  document.querySelector(".sidebar").addEventListener("wheel", function () { sbUserScroll = Date.now(); }, { passive: true });
  document.querySelector(".sidebar").addEventListener("touchmove", function () { sbUserScroll = Date.now(); }, { passive: true });

  // Tell the store the window is open; when the window closes, the store can leave.
  function alive() { api("/api/alive", { method: "POST" }).catch(function () {}); }
  alive();
  setInterval(alive, 2000);
  window.addEventListener("pageshow", alive);
  window.addEventListener("pagehide", function () {
    try { fetch("/api/closing", { method: "POST", headers: { "X-WCAS-Token": window.__wcasToken }, keepalive: true }).catch(function () {}); } catch (e) {}
  });

  boot();
})();
