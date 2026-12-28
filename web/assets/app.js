/* Halal Export Certification Organizer: the local interface.
 *
 * Every rule lives in the Go package behind /api; this file draws the answers
 * and works nothing out itself. Everything is built with createElement and
 * textContent, never innerHTML: names and notes are whatever the owner typed. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (k) {
      if (params[k] === undefined || params[k] === null || params[k] === "") return;
      parts.push(encodeURIComponent(k) + "=" + encodeURIComponent(params[k]));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }
  function api(method, path, body) {
    var options = { method: method, headers: {} };
    // every write is JSON, even one with nothing to send: the server refuses anything else
    if (method !== "GET") { options.headers["Content-Type"] = "application/json"; options.body = JSON.stringify(body === undefined ? {} : body); }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      }, function () { throw new Error("the tool returned " + response.status + " and no readable answer"); });
    });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); window.scrollTo(0, 0); }

  var STATUS_TEXT = { clear: "lines up", check: "check", gap: "gap", info: "context", tick: "you attach",
    overdue: "overdue", urgent: "urgent", soon: "coming up", later: "later", missing: "no date" };
  function chip(status) { return el("span", "chip " + status, STATUS_TEXT[status] || status); }

  function option(value, label) { var o = el("option", null, label); o.value = value; return o; }
  function fillSelect(select, items, placeholder) {
    var keep = select.multiple ? selected(select) : [select.value];
    clear(select);
    if (placeholder !== undefined) select.appendChild(option("", placeholder));
    items.forEach(function (it) {
      var o = option(it.value, it.label);
      if (keep.indexOf(it.value) >= 0) o.selected = true;
      select.appendChild(o);
    });
  }
  function selected(select) {
    return Array.prototype.filter.call(select.options, function (o) { return o.selected && o.value !== ""; })
      .map(function (o) { return o.value; });
  }
  function setSelected(select, values) {
    Array.prototype.forEach.call(select.options, function (o) { o.selected = values.indexOf(o.value) >= 0; });
  }
  function dl(pairs) {
    var list = el("dl");
    pairs.forEach(function (p) {
      var d = el("div"); d.appendChild(el("dt", null, p[0])); d.appendChild(el("dd", null, p[1] || "not recorded")); list.appendChild(d);
    });
    return list;
  }
  function button(label, fn, cls) { var b = el("button", cls || null, label); b.type = "button"; b.addEventListener("click", fn); return b; }

  var state = null;

  function productName(id) {
    for (var i = 0; i < state.products.length; i++) if (state.products[i].id === id) return state.products[i].name;
    return "(removed product)";
  }
  function certifierName(id) {
    for (var i = 0; i < state.certifiers.length; i++) if (state.certifiers[i].id === id) return state.certifiers[i].name;
    return "(removed certifier)";
  }

  function load() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      // an answer drawn from the records before this change must not stay on screen
      clear(byId("s-answer")); clear(byId("b-body")); byId("b-csv").hidden = true; byId("b-print").hidden = true;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      var products = s.products.map(function (p) { return { value: p.id, label: p.name }; });
      var markets = s.markets.map(function (m) { return { value: m.name, label: m.name + (m.confirmedOn ? "" : " (rules not confirmed)") }; });
      var plainMarkets = s.markets.map(function (m) { return { value: m.name, label: m.name }; });
      fillSelect(byId("s-product"), products, s.products.length ? "Choose a product" : "Add a product first (Products tab)");
      fillSelect(byId("s-market"), markets, "Choose a market");
      fillSelect(byId("b-market"), markets, "Choose a market");
      fillSelect(byId("b-products"), products);
      fillSelect(byId("c-products"), products);
      fillSelect(byId("c-markets"), plainMarkets);
      fillSelect(byId("p-markets"), plainMarkets);
      fillSelect(byId("c-certifier"), s.certifiers.map(function (c) { return { value: c.id, label: c.name }; }),
        s.certifiers.length ? "Choose the certifier" : "Add a certifier first (Certifiers tab)");
      byId("d-exporter").value = s.settings.exporter || "";
      byId("d-home").value = s.settings.home || "";
      var t = s.settings.tiers.length ? s.settings.tiers : s.defaultTiers;
      byId("d-t1").value = t[0] || ""; byId("d-t2").value = t[1] || ""; byId("d-t3").value = t[2] || "";
      drawCertificates(); drawCertifiers(); drawProducts(); drawMarkets();
    });
  }

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
    if (name === "matrix") runMatrix();
    if (name === "reminders") runReminders();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- verdict ---------- */
  function drawLines(lines) {
    var list = el("ul", "lines");
    lines.forEach(function (l) {
      var li = el("li"), top = el("div", "top");
      top.appendChild(chip(l.status));
      top.appendChild(el("span", null, l.says));
      li.appendChild(top);
      var rule = el("span", "rule", "Rule: " + l.rule + " ");
      if (!l.sourced) rule.appendChild(el("span", "tagline unsourced", "not a published rule"));
      li.appendChild(rule);
      list.appendChild(li);
    });
    return list;
  }
  function drawVerdict(host, v) {
    var box = el("div", "verdict " + v.status);
    box.appendChild(el("p", "k", v.product + " to " + v.market + " · leaves " + v.ship + " · arrives " + v.arrive));
    box.appendChild(el("p", "v", v.headline));
    if (v.others > 0) box.appendChild(el("p", "small", v.others + " other certificate" + (v.others === 1 ? "" : "s") + " also list this product; the one with the fewest problems is shown."));
    box.appendChild(drawLines(v.lines));
    host.appendChild(box);
  }

  ["s-product", "s-market", "s-ship", "s-arrive"].forEach(function (id) {
    byId(id).addEventListener("change", function () { clear(byId("s-answer")); });
  });
  byId("s-run").addEventListener("click", function () {
    var host = byId("s-answer"); clear(host);
    if (!byId("s-product").value) return fail(new Error("Choose a product."));
    if (!byId("s-market").value) return fail(new Error("Choose a market."));
    if (!byId("s-ship").value) return fail(new Error("Type the date the shipment leaves."));
    api("GET", "api/check" + query({ product: byId("s-product").value, market: byId("s-market").value,
      ship: byId("s-ship").value, arrive: byId("s-arrive").value }))
      .then(function (v) { flash(""); drawVerdict(host, v); }, fail);
  });

  /* ---------- matrix ---------- */
  function runMatrix() {
    var host = byId("m-body");
    api("GET", "api/matrix" + query({ asOf: byId("m-asof").value })).then(function (out) {
      clear(host);
      host.appendChild(el("p", "small", "As of " + out.asOf));
      if (!out.rows.length) { host.appendChild(el("p", "empty", "No products yet. Add them under Products, with the markets each is sold to.")); return; }
      out.rows.forEach(function (row) {
        var card = el("div", "rec"), head = el("div", "head");
        head.appendChild(el("span", "name", row.product)); card.appendChild(head);
        var cells = el("div", "cells");
        if (!row.cells.length) cells.appendChild(el("p", "small", "No markets chosen for this product."));
        row.cells.forEach(function (c) {
          var line = el("div", "cell");
          line.appendChild(el("span", "mk", c.market)); line.appendChild(chip(c.status)); line.appendChild(el("span", null, c.headline));
          cells.appendChild(line);
        });
        card.appendChild(cells); host.appendChild(card);
      });
    }, fail);
  }
  byId("m-run").addEventListener("click", runMatrix);

  /* ---------- reminders ---------- */
  function runReminders() {
    api("GET", "api/reminders").then(function (out) {
      var counts = byId("r-counts"), host = byId("r-body");
      clear(counts); clear(host);
      var n = { overdue: 0, missing: 0, urgent: 0, soon: 0, later: 0 };
      out.reminders.forEach(function (r) { n[r.level]++; });
      [["overdue", "Overdue"], ["urgent", "Within " + out.tiers[out.tiers.length - 1] + " days"], ["soon", "Within " + out.tiers[0] + " days"], ["missing", "No date recorded"], ["later", "Later"]].forEach(function (p) {
        var c = el("div", "c"); c.appendChild(el("div", "n", n[p[0]])); c.appendChild(el("div", "l", p[1])); counts.appendChild(c);
      });
      if (!out.reminders.length) { host.appendChild(el("p", "empty", "Nothing to remind you of yet: add certificates and certifiers first. An empty list here means no records, not that everything is in date.")); return; }
      out.reminders.forEach(function (r) {
        var card = el("div", "rec"), head = el("div", "head");
        head.appendChild(chip(r.level)); head.appendChild(el("span", "name", r.what));
        card.appendChild(head);
        card.appendChild(dl([["Date", r.due], ["Days left", r.due ? String(r.daysLeft) : ""]]));
        host.appendChild(card);
      });
      host.insertBefore(el("p", "small", "As of " + out.asOf + ". Reminder tiers: " + out.tiers.join(", ") + " days."), host.firstChild);
    }, fail);
  }

  /* ---------- bundle ---------- */
  ["b-market", "b-products", "b-ship", "b-arrive"].forEach(function (id) {
    byId(id).addEventListener("change", function () { clear(byId("b-body")); byId("b-csv").hidden = true; byId("b-print").hidden = true; });
  });
  byId("b-run").addEventListener("click", function () {
    var host = byId("b-body"); clear(host);
    var params = { market: byId("b-market").value, products: selected(byId("b-products")).join(","), ship: byId("b-ship").value, arrive: byId("b-arrive").value };
    if (!params.market) return fail(new Error("Choose a market."));
    if (!params.products) return fail(new Error("Choose at least one product."));
    if (!params.ship) return fail(new Error("Type the date the shipment leaves."));
    api("GET", "api/bundle" + query(params)).then(function (b) {
      flash("");
      var tone = !b.complete ? "gap" : (b.draft ? "check" : "clear");
      var headBox = el("div", "bundle-head");
      headBox.appendChild(el("h3", "sub", "Halal documentation bundle: " + b.market));
      headBox.appendChild(el("p", null, (b.exporter ? b.exporter + " · " : "") + "leaves " + b.ship + " · arrives " + b.arrive));
      host.appendChild(headBox);
      host.appendChild(el("p", "stamp " + tone, b.stamp));
      host.appendChild(el("p", "note", b.layout));
      b.items.forEach(function (it) {
        var card = el("div", "rec"), head = el("div", "head");
        if (it.status === "tick") head.appendChild(el("span", "tickbox"));
        head.appendChild(el("span", "name", it.no + ". " + it.document));
        head.appendChild(chip(it.status));
        card.appendChild(head);
        card.appendChild(dl([["For", it.for], ["Where it is kept", it.ref]]));
        if (it.note) card.appendChild(el("p", "small", it.note));
        host.appendChild(card);
      });
      host.appendChild(el("h3", "sub", "Why, product by product"));
      b.verdicts.forEach(function (v) { drawVerdict(host, v); });
      var csv = byId("b-csv"); csv.href = "api/bundle.csv" + query(params); csv.hidden = false;
      byId("b-print").hidden = false;
    }, fail);
  });
  byId("b-print").addEventListener("click", function () { window.print(); });

  /* ---------- certificates ---------- */
  var editingCert = "";
  function drawCertificates() {
    var host = byId("c-list"); clear(host);
    if (!state.certificates.length) { host.appendChild(el("p", "empty", "No certificates yet.")); return; }
    state.certificates.forEach(function (c) {
      var card = el("div", "rec"), head = el("div", "head");
      head.appendChild(el("span", "name", c.number));
      head.appendChild(el("span", "small", certifierName(c.certifierId) + (c.icas ? " · i-CAS Halal" : "")));
      card.appendChild(head);
      card.appendChild(dl([["Scope", c.products.map(productName).join(", ")], ["Limited to", c.markets.join(", ") || "no market named"],
        ["Valid", (c.issuedOn || "?") + " to " + c.validUntil], ["Next audit", c.nextAuditDue], ["Plant", c.plant], ["Kept at", c.docRef]]));
      var acts = el("div", "acts");
      acts.appendChild(button("Edit", function () { editCert(c); }));
      acts.appendChild(button("Remove", function () { removeRecord("certificate", c.id, "certificate " + c.number); }, "danger"));
      card.appendChild(acts); host.appendChild(card);
    });
  }
  function editCert(c) {
    editingCert = c.id;
    byId("c-title").textContent = "Edit certificate " + c.number;
    byId("c-number").value = c.number; byId("c-certifier").value = c.certifierId; byId("c-plant").value = c.plant;
    setSelected(byId("c-products"), c.products); setSelected(byId("c-markets"), c.markets);
    byId("c-icas").checked = c.icas; byId("c-issued").value = c.issuedOn; byId("c-until").value = c.validUntil;
    byId("c-lastaudit").value = c.lastAuditOn; byId("c-nextaudit").value = c.nextAuditDue;
    byId("c-docref").value = c.docRef; byId("c-auditref").value = c.auditRef;
    byId("c-number").focus();
  }
  byId("c-form").addEventListener("reset", function () { editingCert = ""; byId("c-title").textContent = "Add a certificate"; });
  byId("c-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/certificate", { id: editingCert, number: byId("c-number").value, certifierId: byId("c-certifier").value,
      plant: byId("c-plant").value, products: selected(byId("c-products")), markets: selected(byId("c-markets")),
      icas: byId("c-icas").checked, issuedOn: byId("c-issued").value, validUntil: byId("c-until").value,
      lastAuditOn: byId("c-lastaudit").value, nextAuditDue: byId("c-nextaudit").value,
      docRef: byId("c-docref").value, auditRef: byId("c-auditref").value })
      .then(function (c) { byId("c-form").reset(); return load().then(function () { flash("Saved certificate " + c.number + ".", "ok"); }); }, fail);
  });

  /* ---------- certifiers ---------- */
  var editingCertifier = "";
  function recLine(rec) {
    var box = el("div", "recline"), n = document.querySelectorAll(".recline").length + Date.now();
    function field(label, input) {
      var f = el("div", "field"), id = "rec-" + n + "-" + label.replace(/\W+/g, "").toLowerCase();
      input.id = id; var l = el("label", null, label); l.htmlFor = id; f.appendChild(l); f.appendChild(input); return f;
    }
    var market = el("select"); market.className = "r-market";
    fillSelect(market, state.markets.map(function (m) { return { value: m.name, label: m.name }; }), "Choose a market");
    market.value = rec.market || "";
    var by = el("input"); by.type = "text"; by.className = "r-by"; by.value = rec.by || ""; by.placeholder = "listing, letter or registration";
    var ref = el("input"); ref.type = "text"; ref.className = "r-ref"; ref.value = rec.ref || "";
    var until = el("input"); until.type = "date"; until.className = "r-until"; until.value = rec.validUntil || "";
    var row = el("div", "row2"); row.appendChild(field("Market", market)); row.appendChild(field("Accepted by way of", by)); box.appendChild(row);
    row = el("div", "row2"); row.appendChild(field("Where the evidence is kept", ref)); row.appendChild(field("Valid until", until)); box.appendChild(row);
    box.appendChild(button("Remove this market", function () { box.remove(); }));
    byId("f-recs").appendChild(box);
  }
  byId("f-addrec").addEventListener("click", function () { recLine({}); });
  function drawCertifiers() {
    var host = byId("f-list"); clear(host);
    if (!state.certifiers.length) { host.appendChild(el("p", "empty", "No certifiers yet.")); return; }
    state.certifiers.forEach(function (c) {
      var card = el("div", "rec"), head = el("div", "head");
      head.appendChild(el("span", "name", c.name)); card.appendChild(head);
      var a = c.accreditation;
      card.appendChild(dl([["Accredited by", a.body + (a.icas ? " (i-CAS Halal)" : "")], ["Until", a.validUntil],
        ["Accepted in", c.recognitions.map(function (r) { return r.market + " to " + (r.validUntil || "?"); }).join(", ")]]));
      var acts = el("div", "acts");
      acts.appendChild(button("Edit", function () { editCertifier(c); }));
      acts.appendChild(button("Remove", function () { removeRecord("certifier", c.id, c.name); }, "danger"));
      card.appendChild(acts); host.appendChild(card);
    });
  }
  function editCertifier(c) {
    editingCertifier = c.id;
    byId("f-title").textContent = "Edit " + c.name;
    byId("f-name").value = c.name; byId("f-accbody").value = c.accreditation.body; byId("f-accuntil").value = c.accreditation.validUntil;
    byId("f-accref").value = c.accreditation.ref; byId("f-icas").checked = c.accreditation.icas;
    clear(byId("f-recs")); c.recognitions.forEach(recLine);
    byId("f-name").focus();
  }
  byId("f-form").addEventListener("reset", function () { editingCertifier = ""; byId("f-title").textContent = "Add a certifier"; clear(byId("f-recs")); });
  byId("f-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var recs = Array.prototype.map.call(document.querySelectorAll("#f-recs .recline"), function (box) {
      return { market: box.querySelector(".r-market").value, by: box.querySelector(".r-by").value,
        ref: box.querySelector(".r-ref").value, validUntil: box.querySelector(".r-until").value };
    });
    api("PUT", "api/certifier", { id: editingCertifier, name: byId("f-name").value, recognitions: recs,
      accreditation: { body: byId("f-accbody").value, ref: byId("f-accref").value, validUntil: byId("f-accuntil").value, icas: byId("f-icas").checked } })
      .then(function (c) { byId("f-form").reset(); return load().then(function () { flash("Saved " + c.name + ".", "ok"); }); }, fail);
  });

  /* ---------- products ---------- */
  var editingProduct = "";
  function drawProducts() {
    var alike = byId("p-alike"); clear(alike);
    if (state.lookAlikes.length) {
      alike.className = "alike";
      alike.appendChild(el("strong", null, "These names look like the same product typed two ways: "));
      alike.appendChild(document.createTextNode(state.lookAlikes.map(function (p) { return "\u201c" + p[0] + "\u201d and \u201c" + p[1] + "\u201d"; }).join("; ") +
        ". A certificate that lists one does not cover the other."));
    } else alike.className = "";
    var host = byId("p-list"); clear(host);
    if (!state.products.length) { host.appendChild(el("p", "empty", "No products yet.")); return; }
    state.products.forEach(function (p) {
      var card = el("div", "rec"), head = el("div", "head");
      head.appendChild(el("span", "name", p.name));
      if (p.meat) head.appendChild(el("span", "tagline", "i-CAS meat product"));
      card.appendChild(head);
      card.appendChild(dl([["Sold to", p.markets.join(", ")]]));
      var acts = el("div", "acts");
      acts.appendChild(button("Edit", function () { editProduct(p); }));
      acts.appendChild(button("Remove", function () { removeRecord("product", p.id, p.name); }, "danger"));
      card.appendChild(acts); host.appendChild(card);
    });
  }
  function editProduct(p) {
    editingProduct = p.id; byId("p-title").textContent = "Edit " + p.name;
    byId("p-name").value = p.name; byId("p-meat").checked = p.meat; setSelected(byId("p-markets"), p.markets);
    byId("p-name").focus();
  }
  byId("p-form").addEventListener("reset", function () { editingProduct = ""; byId("p-title").textContent = "Add a product"; });
  byId("p-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/product", { id: editingProduct, name: byId("p-name").value, meat: byId("p-meat").checked, markets: selected(byId("p-markets")) })
      .then(function (p) { byId("p-form").reset(); return load().then(function () { flash("Saved " + p.name + ".", "ok"); }); }, fail);
  });

  /* ---------- markets ---------- */
  var editingMarket = "";
  function drawMarkets() {
    var host = byId("k-list"); clear(host);
    state.markets.forEach(function (m) {
      var card = el("div", "rec"), head = el("div", "head");
      head.appendChild(el("span", "name", m.name));
      head.appendChild(m.confirmedOn ? el("span", "chip clear", "confirmed " + m.confirmedOn) : el("span", "chip check", "not confirmed"));
      if (m.checkWithImporter) head.appendChild(el("span", "chip check", "always check with importer"));
      card.appendChild(head);
      card.appendChild(dl([["i-CAS Halal from", m.icasFrom || "not on the list"], ["Recognised by", m.authority], ["Import halal from", m.importHalalFrom],
        ["Extra documents", m.docs.join("; ")]]));
      if (m.icasSource) card.appendChild(el("p", "small", "Source: " + m.icasSource));
      if (m.note) card.appendChild(el("p", "small", m.note));
      var acts = el("div", "acts");
      if (!m.confirmedOn) acts.appendChild(button("I have checked these rules", function () {
        api("POST", "api/market/confirm" + query({ name: m.name })).then(load).then(function () { flash("Confirmed " + m.name + ".", "ok"); }, fail);
      }));
      acts.appendChild(button("Edit", function () { editMarket(m); }));
      acts.appendChild(button("Remove", function () { removeRecord("market", m.name, m.name); }, "danger"));
      card.appendChild(acts); host.appendChild(card);
    });
  }
  function editMarket(m) {
    editingMarket = m.name; byId("k-title").textContent = "Edit " + m.name;
    byId("k-name").value = m.name; byId("k-icas").value = m.icasFrom; byId("k-source").value = m.icasSource; byId("k-auth").value = m.authority;
    byId("k-import").value = m.importHalalFrom; byId("k-importer").checked = m.checkWithImporter; byId("k-note").value = m.note;
    byId("k-docs").value = m.docs.join("\n");
    byId("k-name").focus();
  }
  byId("k-form").addEventListener("reset", function () { editingMarket = ""; byId("k-title").textContent = "Add a market"; });
  byId("k-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/market" + query({ original: editingMarket }), { name: byId("k-name").value, icasFrom: byId("k-icas").value,
      icasSource: byId("k-source").value, authority: byId("k-auth").value, importHalalFrom: byId("k-import").value,
      checkWithImporter: byId("k-importer").checked, note: byId("k-note").value, docs: byId("k-docs").value.split("\n"), confirmedOn: "" })
      .then(function (m) { byId("k-form").reset(); return load().then(function () { flash("Saved " + m.name + (m.confirmedOn ? "." : ". Its rules now need confirming again."), "ok"); }); }, fail);
  });

  /* ---------- settings and removal ---------- */
  byId("d-save").addEventListener("click", function () {
    var tiers = ["d-t1", "d-t2", "d-t3"].map(function (id) { return byId(id).value.trim(); }).filter(Boolean);
    for (var i = 0; i < tiers.length; i++) if (!/^\d+$/.test(tiers[i])) return fail(new Error("A reminder tier must be a whole number of days; \u201c" + tiers[i] + "\u201d is not."));
    api("PUT", "api/settings", { exporter: byId("d-exporter").value, home: byId("d-home").value, tiers: tiers.map(Number) })
      .then(load).then(function () { flash("Settings saved.", "ok"); }, fail);
  });
  function removeRecord(kind, id, label) {
    if (!window.confirm("Remove " + label + "? This cannot be undone.")) return;
    api("DELETE", "api/record" + query({ kind: kind, id: id })).then(load).then(function () { flash("Removed " + label + ".", "ok"); }, fail);
  }

  load().catch(fail);
})();
