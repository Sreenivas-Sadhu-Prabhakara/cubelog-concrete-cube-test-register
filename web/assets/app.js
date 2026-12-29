/* CubeLog page. The server does every calculation; this file only shows what
   it returns and sends what was typed, as text, for the server to parse. All
   text goes in through textContent, never innerHTML. */
(function () {
  "use strict";

  var state = null;
  var $ = function (id) { return document.getElementById(id); };

  // ---------- small helpers ----------
  function el(tag, attrs) {
    var n = document.createElement(tag);
    if (attrs) Object.keys(attrs).forEach(function (k) {
      var v = attrs[k];
      if (v === null || v === undefined || v === false) return;
      if (k === "text") n.textContent = v;
      else if (k === "cls") n.className = v;
      else if (k.slice(0, 2) === "on") n.addEventListener(k.slice(2), v);
      else n.setAttribute(k, v === true ? "" : v);
    });
    for (var i = 2; i < arguments.length; i++) {
      var c = arguments[i];
      if (c === null || c === undefined || c === false) continue;
      if (Array.isArray(c)) c.forEach(function (x) { if (x) n.appendChild(typeof x === "string" ? document.createTextNode(x) : x); });
      else n.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
    }
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); return n; }
  function option(value, label, selected) { var o = el("option", { value: value, text: label }); if (selected) o.selected = true; return o; }
  function h(v) { return (v / 100).toFixed(2); } // hundredths of N/mm2 -> "25.00"
  function key(s) { return String(s || "").toLowerCase().replace(/[^\p{L}\p{N}]/gu, ""); }
  function td(label, content, cls) { return el("td", { "data-label": label, cls: cls }, content); }
  function chip(status) {
    var map = { missed: ["red", "MISSED"], due: ["amber", "DUE"], upcoming: ["grey", "upcoming"], tested: ["green", "tested"],
      fails: ["red", "FAILS"], "not-judged": ["amber", "NOT YET JUDGED"], meets: ["green", "MEETS FIGURES"] };
    var m = map[status] || ["grey", status];
    return el("span", { cls: "chip " + m[0], text: m[1] });
  }
  function days(n) { return n === 0 ? "today" : n > 0 ? "in " + n + " day" + (n === 1 ? "" : "s") : -n + " day" + (n === -1 ? "" : "s") + " ago"; }
  function localTime(iso) { var d = new Date(iso); return isNaN(d) ? iso : d.toLocaleString(); }

  function flash(msg, level) {
    var f = $("flash");
    f.textContent = msg; f.dataset.level = level || "ok"; f.hidden = false;
    f.scrollIntoView({ block: "nearest" });
  }

  function api(path, body) {
    var opts = body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
    return fetch(path, opts).then(function (r) {
      return r.json().catch(function () { return { error: "the tool answered " + r.status + " with no readable reply" }; })
        .then(function (j) { if (!r.ok || j.error) throw new Error(j.error || ("status " + r.status)); return j; });
    });
  }

  // ---------- tabs ----------
  var tabs = document.querySelectorAll("[data-tab]");
  function show(name) {
    tabs.forEach(function (b) { b.setAttribute("aria-pressed", b.dataset.tab === name ? "true" : "false"); });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
    if (name === "report") renderReport();
    if (name === "log") renderLog();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { $("flash").hidden = true; show(b.dataset.tab); }); });

  // ---------- load ----------
  function load() {
    return api("/api/state").then(function (s) {
      state = s;
      $("data-file").textContent = s.dataFile;
      $("today").textContent = s.today;
      var cb = $("chain-banner");
      if (s.chain.break || s.problem) {
        cb.textContent = s.chain.break
          ? "The register's hash chain is broken at entry " + s.chain.break.seq + ": " + s.chain.break.reason + ". Results shown may not be what was recorded. Restore your backup of the data file; nothing new can be recorded until then."
          : "The register could not be replayed: " + s.problem;
        cb.hidden = false;
      } else cb.hidden = true;
      var un = ["IS456", "ACI318"].filter(function (k) { return !(s.rules[k] && s.rules[k].rules.confirmed); });
      var used = {}; s.sets.forEach(function (x) { used[x.standard] = true; });
      var shown = un.filter(function (k) { return used[k]; });
      $("rules-banner").hidden = shown.length === 0;
      $("rules-banner").textContent = shown.length ? "DRAFT: the acceptance figures for " + shown.map(function (k) { return k === "IS456" ? "IS 456" : "ACI 318 / NSCP"; }).join(" and ") +
        " are starting values nobody has confirmed. Verdicts and reports are stamped DRAFT until an engineer checks them against the current code under Acceptance figures." : "";
      renderBoard(); fillSetLists(); renderBatches(); renderTrend(); renderCorrect(); renderRules();
      if (!$("panel-report").hidden) renderReport();
      if (!$("panel-log").hidden) renderLog();
    }).catch(function (e) { flash("Could not load the register: " + e.message, "bad"); });
  }

  // ---------- tests due ----------
  function renderBoard() {
    var rows = state.board, tb = $("due-table").tBodies[0];
    clear(tb);
    var n = { missed: 0, due: 0, upcoming: 0 };
    rows.forEach(function (r) {
      n[r.status]++;
      tb.appendChild(el("tr", null,
        td("Status", chip(r.status)),
        td("Set", el("strong", { text: r.setId }), null),
        td("Batch · location", [r.batch, el("span", { cls: "sub2", text: r.location + " · " + r.grade + " · cast " + r.cast })]),
        td("Age", r.age + " days" + (r.age === 7 ? " (guide)" : "")),
        td("Due", [r.due, el("span", { cls: "sub2", text: days(r.daysLeft) })], "date"),
        td("Window", r.opens === r.closes ? "on " + r.due + " only" : r.opens + " to " + r.closes)));
    });
    var c = clear($("due-counts"));
    [["red", n.missed, "missed"], ["amber", n.due, "due now"], ["grey", n.upcoming, "upcoming"]].forEach(function (x) {
      c.appendChild(el("div", { cls: "c " + x[0] }, el("div", { cls: "n", text: String(x[1]) }), el("div", { cls: "l", text: x[2] })));
    });
    var e = $("due-empty");
    e.hidden = rows.length > 0;
    $("due-table").hidden = rows.length === 0;
    e.textContent = state.sets.length === 0
      ? "No sets are registered, so nothing is being tracked yet. Register each set on the day it is cast."
      : "Every live set has both its 7- and 28-day results recorded. Check Batches for what those results mean.";
  }

  // ---------- register a set ----------
  function syncStandard() {
    var aci = $("set-standard").value === "ACI318";
    $("set-grade-label").textContent = aci ? "Specified f'c (MPa)" : "Grade";
    $("set-grade").placeholder = aci ? "20.7" : "M25";
    $("set-size-label").textContent = aci ? "Cylinder diameter" : "Cube side";
    clear($("set-size"));
    $("set-size").appendChild(option("150", aci ? "150 mm (150 x 300)" : "150 mm"));
    $("set-size").appendChild(option("100", aci ? "100 mm (100 x 200)" : "100 mm"));
  }
  $("set-standard").addEventListener("change", function () { $("set-grade").value = ""; syncStandard(); });
  syncStandard();

  function batchHint() {
    var typed = $("set-batch").value, k = key(typed), hint = $("batch-hint");
    hint.textContent = "";
    if (!state || !k) return;
    var b = state.batches.filter(function (x) { return x.key === k; })[0];
    if (b) hint.textContent = (b.name === typed.trim() ? "Joins batch " : "Joins the existing batch \u201c" + b.name + "\u201d (typed differently): ") + b.grade + (b.mix ? ", mix " + b.mix : "") + ", " + b.sets.length + " set(s).";
    else hint.textContent = "A new batch.";
  }
  $("set-batch").addEventListener("input", batchHint);

  $("set-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body = { id: $("set-id").value, batch: $("set-batch").value, location: $("set-location").value, standard: $("set-standard").value,
      grade: $("set-grade").value, mix: $("set-mix").value, cast: $("set-cast").value, size: $("set-size").value, note: $("set-note").value };
    api("/api/set", body).then(function (e) {
      var s = e.set;
      flash("Registered set " + s.id + " in batch " + s.batch + ". Tests owed: 7 days on " + addDays(s.cast, 7) + ", 28 days on " + addDays(s.cast, 28) + ".", "ok");
      $("set-id").value = ""; $("set-note").value = ""; $("batch-hint").textContent = "";
      return load();
    }).catch(function (e) { flash("Not registered: " + e.message, "bad"); });
  });

  function addDays(d, n) { // d is YYYY-MM-DD; work in UTC so no clock change moves it
    var p = d.split("-"), t = new Date(Date.UTC(+p[0], +p[1] - 1, +p[2] + n));
    return t.toISOString().slice(0, 10);
  }

  function fillSetLists() {
    var dl = clear($("batch-list"));
    state.batches.forEach(function (b) { dl.appendChild(option(b.name, b.grade)); });
    var live = state.sets.filter(function (s) { return !s.void; });
    [["res-set", live], ["cor-set", state.sets]].forEach(function (pair) {
      var sel = $(pair[0]), was = sel.value;
      clear(sel);
      sel.appendChild(option("", pair[1].length ? "Choose a set" : "No sets registered yet"));
      pair[1].forEach(function (s) { sel.appendChild(option(s.id, s.id + " · " + s.batch + " · cast " + s.cast + (s.void ? " (voided)" : ""), s.id === was)); });
    });
    resultInfo();
  }

  // ---------- record a result ----------
  function setById(id) { return state.sets.filter(function (s) { return s.id === id; })[0]; }
  function loadBoxes() { return ["res-l1", "res-l2", "res-l3", "res-l4"].map($); }

  function resultInfo() {
    var s = setById($("res-set").value), info = $("res-info");
    if (!s) { info.textContent = ""; return; }
    var age = +$("res-age").value, t = s.tests.filter(function (x) { return x.age === age; })[0];
    var rules = state.rules[s.standard].rules, need = s.size < rules.smallUnder ? rules.minSmall : rules.minSpecimens;
    info.textContent = s.id + ": " + s.gradeLabel + ", " + s.shape + " " + s.size + " mm, cast " + s.cast + ". The " + age + "-day test is due " + t.due +
      (t.opens === t.closes ? " (counted only if crushed that day)" : " (counted if crushed " + t.opens + " to " + t.closes + ")") +
      ". At least " + need + " specimens." + (t.result ? " A " + age + "-day result is already recorded; change it under Correct or void." : "");
  }
  // A different set or age makes everything typed below it belong to something else: clear it.
  function resetResultFields() { loadBoxes().forEach(function (b) { b.value = ""; }); $("res-tested").value = ""; $("res-note").value = ""; clear($("res-last")); resultInfo(); }
  $("res-set").addEventListener("change", resetResultFields);
  $("res-age").addEventListener("change", resetResultFields);

  $("result-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var id = $("res-set").value, age = +$("res-age").value;
    if (!id) { flash("Choose the set the cubes belong to.", "bad"); return; }
    var body = { set: id, age: age, tested: $("res-tested").value, loads: loadBoxes().map(function (b) { return b.value; }), by: $("res-by").value, note: $("res-note").value };
    api("/api/result", body).then(function () { return load(); }).then(function () {
      var s = setById(id), r = s && s.tests.filter(function (x) { return x.age === age; })[0].result;
      if (r) {
        flash("Recorded the " + age + "-day result of " + id + ": " + h(r.mean) + " N/mm\u00b2 (mean of " + r.strengths.length + ")." +
          (r.valid ? "" : " It is NOT judged: " + r.problems.join("; ")) + (r.warnings.length ? " Check: " + r.warnings.join("; ") : ""), r.valid && !r.warnings.length ? "ok" : "bad");
        var box = clear($("res-last"));
        box.appendChild(resultTable(s, r));
      }
      loadBoxes().forEach(function (b) { b.value = ""; }); $("res-tested").value = ""; $("res-note").value = "";
      resultInfo();
    }).catch(function (e) { flash("Not recorded: " + e.message, "bad"); });
  });

  function resultTable(s, r) {
    var tb = el("tbody");
    r.loads.forEach(function (l, i) {
      tb.appendChild(el("tr", null, td("Specimen", String(i + 1)), td("Load (kN)", l, "num"), td("Strength (N/mm\u00b2)", h(r.strengths[i]), "num")));
    });
    tb.appendChild(el("tr", { cls: "total" }, td("Specimen", "Sample"), td("Load (kN)", "largest deviation " + r.devPct.toFixed(1) + " %", "num"), td("Strength (N/mm\u00b2)", h(r.mean), "num")));
    return el("div", { cls: "tablewrap", tabindex: "0", role: "region", "aria-label": "Result of " + s.id },
      el("table", { cls: "breakdown stack" }, el("thead", null, el("tr", null, el("th", { text: "Specimen" }), el("th", { cls: "num", text: "Load (kN)" }), el("th", { cls: "num", text: "Strength (N/mm\u00b2)" }))), tb));
  }

  // ---------- batches ----------
  function list(label, items) {
    if (!items || !items.length) return null;
    return [el("div", { cls: "lab", text: label }), el("ul", null, items.map(function (x) { return el("li", { text: x }); }))];
  }
  function groupsTable(v) {
    if (!v.groups.length) return null;
    var tb = el("tbody");
    v.groups.forEach(function (g) {
      tb.appendChild(el("tr", null,
        td("Sets", g.sets.join(", ")),
        td("Results", g.results.map(h).join(", "), "mono"),
        td("Mean", h(g.mean), "num"),
        td("Required", g.judged ? h(g.required) : "\u2014", "num"),
        td("SD used", [g.sd ? h(g.sd) + (g.sdTerm ? " \u2192 term " + h(g.sdTerm) : "") : "\u2014", el("span", { cls: "sub2", text: g.sdBasis })]),
        td("Outcome", g.judged ? chip(g.pass ? "meets" : "fails") : chip("not-judged"))));
    });
    return el("div", { cls: "tablewrap", tabindex: "0", role: "region", "aria-label": "Groups" },
      el("table", { cls: "breakdown stack" }, el("thead", null, el("tr", null, ["Sets", "Results", "Mean", "Required", "SD used", "Outcome"].map(function (x) { return el("th", { text: x }); }))), tb));
  }
  function smallLotText(v) {
    var s = v.smallLot;
    if (!s) return null;
    return el("p", { cls: "rule", text: "Small-pour check, shown for reference only: it applies if this whole pour gave fewer than four samples (up to 30 m\u00b3 under IS 456 15.2.2), which this tool cannot know. Mean of the " + s.count + " result(s) " + h(s.mean) + " against " + h(s.required) + "; each at least " + h(s.indivMin) + (s.low.length ? " (below: " + s.low.join(", ") + ")" : "") + ": " + (s.pass ? "within these figures." : "NOT within these figures.") + " The figures come from secondary sources and are unconfirmed." });
  }
  function renderBatches() {
    var box = clear($("batches"));
    $("batches-empty").hidden = state.batches.length > 0;
    state.batches.forEach(function (b) {
      var v = b.verdict;
      box.appendChild(el("article", { cls: "batch " + v.status },
        el("h3", null, b.name + " ", chip(v.status)),
        el("p", { cls: "rule", text: b.grade + (b.mix ? " \u00b7 mix " + b.mix : "") + " \u00b7 " + b.sets.length + " set(s) \u00b7 " + v.judged + " valid 28-day result(s)" }),
        el("p", { cls: "headline", text: v.headline }),
        v.rule ? el("p", { cls: "rule", text: "Rule applied: " + v.rule + (v.unconfirmed ? ". These figures are unconfirmed." : ".") }) : null,
        list("Failures", v.failures), list("Not yet judged", v.open), groupsTable(v), smallLotText(v), list("Notes", v.notes),
        el("div", { cls: "btnrow" }, el("button", { cls: "btn ghost small", type: "button", text: "Open the report", onclick: function () { $("rep-batch").value = b.key; show("report"); } }))));
    });
    var sel = $("rep-batch"), was = sel.value;
    clear(sel);
    if (!state.batches.length) sel.appendChild(option("", "No batches yet"));
    state.batches.forEach(function (b) { sel.appendChild(option(b.key, b.name + " (" + b.grade + ")", b.key === was)); });
  }

  // ---------- trend ----------
  function renderTrend() {
    var box = clear($("trend"));
    $("trend-empty").hidden = state.series.length > 0;
    state.series.forEach(function (s) {
      var tb = el("tbody");
      s.points.forEach(function (p) {
        tb.appendChild(el("tr", null, td("n", String(p.n), "num"), td("Set", p.setId), td("Batch", p.batch), td("Cast", p.cast),
          td("Result", h(p.result), "num"), td("Running mean", p.runMean.toFixed(2), "num"), td("Running SD", p.n > 1 ? p.runSD.toFixed(2) : "\u2014", "num")));
      });
      var rules = state.rules[s.standard].rules;
      var last = s.points[s.points.length - 1];
      box.appendChild(el("h3", { text: s.grade + (s.mix ? " \u00b7 mix " + s.mix : " \u00b7 no mix reference") }));
      box.appendChild(el("p", { cls: "rule", text: last.n + " result(s). " + (last.n >= rules.establishedN ? "Enough for an established standard deviation under your setting (" + rules.establishedN + ")." : "An established standard deviation needs " + rules.establishedN + " results under your setting; until then the acceptance test uses the assumed value.") }));
      box.appendChild(el("div", { cls: "tablewrap", tabindex: "0", role: "region", "aria-label": "Trend " + s.grade },
        el("table", { cls: "breakdown stack" }, el("thead", null, el("tr", null, ["n", "Set", "Batch", "Cast", "Result", "Running mean", "Running SD"].map(function (x) { return el("th", { text: x }); }))), tb)));
    });
  }

  // ---------- report ----------
  function renderReport() {
    var sheet = clear($("report-sheet")), k = $("rep-batch").value;
    if (!k) { sheet.appendChild(el("p", { cls: "empty", text: "Register a set first; its batch's report appears here." })); return; }
    api("/api/report?batch=" + encodeURIComponent(k)).then(function (rep) { drawReport(sheet, rep); })
      .catch(function (e) { sheet.appendChild(el("p", { cls: "empty", text: "Could not build the report: " + e.message })); });
  }
  $("rep-batch").addEventListener("change", renderReport);
  $("rep-print").addEventListener("click", function () { window.print(); });

  function drawReport(sheet, rep) {
    clear(sheet);
    var b = rep.batch, v = b.verdict, rules = b.rules.rules, conf = rules.confirmed, broken = rep.chain.break;
    sheet.appendChild(el("h2", { text: "Concrete strength test report: " + b.name }));
    var meta = el("div", { cls: "meta" });
    [["Grade", b.grade], ["Mix reference", b.mix || "none given"], ["Code", b.standard === "IS456" ? "IS 456:2000, tests to IS 516 (Part 1/Sec 1):2021" : "ACI 318 / NSCP 2015, tests to ASTM C39"],
      ["Sets", String(b.sets.length)], ["As of", rep.asOf], ["Printed", rep.generated]].forEach(function (m) { meta.appendChild(el("div", null, el("b", { text: m[0] }), m[1])); });
    sheet.appendChild(meta);

    var stamp = el("div", { cls: "stamp" + (conf && !broken ? "" : " draft") });
    stamp.appendChild(el("p", { cls: "big", text: broken ? "REGISTER DAMAGED: DO NOT RELY ON THIS REPORT" : conf ? ({ meets: "MEETS THE ACCEPTANCE FIGURES IN FORCE", fails: "DOES NOT MEET THE ACCEPTANCE FIGURES", "not-judged": "NOT YET JUDGED" })[v.status] : "DRAFT: ACCEPTANCE FIGURES NOT CONFIRMED" }));
    stamp.appendChild(el("p", { text: v.headline }));
    stamp.appendChild(el("p", { text: conf ? "Figures confirmed by " + conf.by + " on " + conf.on + " against " + conf.reference + " (register entry " + b.rules.seq + ")." : b.rules.seq ? "Figures saved at register entry " + b.rules.seq + " but not confirmed by an engineer." : "Figures are the tool's built-in starting values; no engineer has confirmed them." }));
    stamp.appendChild(el("p", { text: broken ? "Hash chain broken at entry " + broken.seq + ": " + broken.reason + "." : "Hash chain verified over " + rep.chain.entries + " entries; last entry hash " + (rep.chain.head || "").slice(0, 16) + "." }));
    stamp.appendChild(el("p", { cls: "mono", text: "Report fingerprint " + rep.fingerprint + " (same register, figures and day give the same fingerprint)." }));
    sheet.appendChild(stamp);
    if (v.rule) sheet.appendChild(el("p", { cls: "rule", text: "Rule applied: " + v.rule + ". Each result is the mean of a set's specimens (IS 456 15.4" + (b.standard === "IS456" ? ", invalid if a specimen is more than " + rules.variationPct + " % off" : "") + "). Only 28-day results crushed inside the age window are judged; 7-day results are a guide." }));

    var tb = el("tbody");
    b.sets.forEach(function (s) {
      var t7 = s.tests[0], t28 = s.tests[1], r7 = t7.result, r = t28.result;
      var corrections = s.history.map(function (c) { return "set corrected at entry " + c.seq + " (" + c.reason + "), was " + c.was; });
      if (r) r.history.forEach(function (c) { corrections.push("28-day result corrected at entry " + c.seq + " (" + c.reason + "), was " + c.was); });
      if (r7) r7.history.forEach(function (c) { corrections.push("7-day result corrected at entry " + c.seq + " (" + c.reason + "), was " + c.was); });
      var status = s.void ? "voided: " + s.void.reason : !r ? (t28.status === "missed" ? "28-day test MISSED" : "28-day due " + t28.due) : r.valid ? "judged" : "NOT judged: " + r.problems.join("; ");
      tb.appendChild(el("tr", { cls: s.void ? "voided" : null },
        td("Set", [el("strong", { text: s.id }), el("span", { cls: "sub2", text: s.location })]),
        td("Cast", [s.cast, el("span", { cls: "sub2", text: s.shape + " " + s.size + " mm" })], "date"),
        td("7 days (guide)", r7 ? [h(r7.mean), el("span", { cls: "sub2", text: "at " + r7.actualAge + " d" })] : "\u2014", "num"),
        td("28-day loads (kN)", r ? r.loads.join(", ") : "\u2014", "mono"),
        td("Specimens (N/mm\u00b2)", r ? r.strengths.map(h).join(", ") : "\u2014", "mono"),
        td("28-day result", r ? [el("strong", { text: h(r.mean) }), el("span", { cls: "sub2", text: "at " + r.actualAge + " d, " + r.tested + ", " + r.by })] : "\u2014", "num"),
        td("Status", [status].concat(corrections.length ? [el("span", { cls: "sub2", text: corrections.join(" | ") })] : []))));
    });
    sheet.appendChild(el("h3", { text: "Sets in casting order" }));
    sheet.appendChild(el("div", { cls: "tablewrap", tabindex: "0", role: "region", "aria-label": "Sets in the report" },
      el("table", { cls: "breakdown stack" }, el("thead", null, el("tr", null, ["Set", "Cast", "7 days (guide)", "28-day loads (kN)", "Specimens (N/mm\u00b2)", "28-day result", "Status"].map(function (x) { return el("th", { text: x }); }))), tb)));
    var g = groupsTable(v);
    if (g) { sheet.appendChild(el("h3", { text: "Groups of consecutive results" })); sheet.appendChild(g); }
    var sl = smallLotText(v); if (sl) sheet.appendChild(sl);
    [["Failures", v.failures], ["Not yet judged", v.open], ["Notes", v.notes]].forEach(function (x) {
      if (x[1].length) { sheet.appendChild(el("h3", { text: x[0] })); sheet.appendChild(el("ul", null, x[1].map(function (t) { return el("li", { text: t }); }))); }
    });
    sheet.appendChild(el("p", { cls: "rule", text: "This report is arithmetic on the results and acceptance figures in the register. It is not a certificate and does not make the concrete compliant; acceptance is the engineer-in-charge's decision." }));
    sheet.appendChild(el("div", { cls: "sign" }, el("div", { text: "Tested by (name, signature, date)" }), el("div", { text: "Checked by engineer (name, signature, date)" })));
  }

  // ---------- correct or void ----------
  function field(id, label, value, attrs) {
    return el("div", { cls: "field" }, el("label", { for: id, text: label }), el("input", Object.assign({ type: "text", id: id, value: value == null ? "" : value }, attrs || {})));
  }
  function renderCorrect() {
    var body = clear($("cor-body")), s = setById($("cor-set").value);
    if (!s) return;
    if (s.void) { body.appendChild(el("p", { cls: "note", text: "Set " + s.id + " was voided at entry " + s.void.seq + ": " + s.void.reason + ". A voided set stays in the register and on its batch report, struck through. To use it again, register it under a new ID." })); return; }
    s.history.forEach(function (c) { body.appendChild(el("p", { cls: "hist", text: "Corrected at entry " + c.seq + " on " + localTime(c.recorded) + " (" + c.reason + "). Was: " + c.was })); });

    var f = el("form", { cls: "corblock", novalidate: true },
      el("h3", { text: "Correct the set's details (now entry " + s.currentSeq + ")" }),
      el("div", { cls: "row2" }, field("cs-batch", "Batch", s.batch), field("cs-location", "Pour location", s.location)),
      el("div", { cls: "row3" }, field("cs-grade", s.standard === "IS456" ? "Grade (N/mm\u00b2)" : "f'c (MPa)", h(s.grade)),
        el("div", { cls: "field" }, el("label", { for: "cs-size", text: s.standard === "IS456" ? "Cube side" : "Cylinder diameter" }),
          el("select", { id: "cs-size" }, option("150", "150 mm", s.size === 150), option("100", "100 mm", s.size === 100))),
        el("div", { cls: "field" }, el("label", { for: "cs-cast", text: "Casting date" }), el("input", { type: "date", id: "cs-cast", value: s.cast }))),
      el("div", { cls: "row2" }, field("cs-mix", "Mix reference", s.mix), field("cs-note", "Note", s.note)),
      field("cs-reason", "Reason for the correction (required)", "", { placeholder: "e.g. casting date copied from the wrong docket" }),
      el("div", { cls: "btnrow" }, el("button", { cls: "btn primary", type: "submit", text: "Save correction" })));
    f.addEventListener("submit", function (ev) {
      ev.preventDefault();
      api("/api/correct-set", { supersedes: s.currentSeq, reason: $("cs-reason").value, id: s.id, batch: $("cs-batch").value, location: $("cs-location").value,
        standard: s.standard, grade: $("cs-grade").value, mix: $("cs-mix").value, cast: $("cs-cast").value, size: $("cs-size").value, note: $("cs-note").value })
        .then(function () { flash("Correction saved. The original entry stays in the register.", "ok"); return load(); })
        .catch(function (e) { flash("Not saved: " + e.message, "bad"); });
    });
    body.appendChild(f);

    s.tests.forEach(function (t) {
      var r = t.result;
      if (!r) return;
      var p = "cr" + t.age + "-";
      var boxes = [0, 1, 2, 3].map(function (i) { return field(p + "l" + i, "Specimen " + (i + 1) + " (kN)", r.loads[i] || "", { inputmode: "decimal" }); });
      var rf = el("form", { cls: "corblock", novalidate: true },
        el("h3", { text: "Correct the " + t.age + "-day result (now entry " + r.seq + ")" }),
        r.history.map(function (c) { return el("p", { cls: "hist", text: "Corrected at entry " + c.seq + " (" + c.reason + "). Was: " + c.was }); }),
        el("div", { cls: "row2" },
          el("div", { cls: "field" }, el("label", { for: p + "tested", text: "Date crushed" }), el("input", { type: "date", id: p + "tested", value: r.tested })),
          field(p + "by", "Tested by", r.by)),
        el("div", { cls: "row4" }, boxes),
        field(p + "note", "Note", r.note),
        field(p + "reason", "Reason for the correction (required)", "", { placeholder: "e.g. specimen 2 load read from the next row" }),
        el("div", { cls: "btnrow" }, el("button", { cls: "btn primary", type: "submit", text: "Save correction" })));
      rf.addEventListener("submit", function (ev) {
        ev.preventDefault();
        api("/api/correct-result", { supersedes: r.seq, reason: $(p + "reason").value, set: s.id, age: t.age, tested: $(p + "tested").value,
          loads: [0, 1, 2, 3].map(function (i) { return $(p + "l" + i).value; }), by: $(p + "by").value, note: $(p + "note").value })
          .then(function () { flash("Correction saved. The original result stays in the register and on the report.", "ok"); return load(); })
          .catch(function (e) { flash("Not saved: " + e.message, "bad"); });
      });
      body.appendChild(rf);
    });

    var vf = el("form", { cls: "corblock", novalidate: true },
      el("h3", { text: "Void this set" }),
      el("p", { cls: "hint", text: "Only for a set registered in error (a duplicate, a set that was never cast). A voided set is left out of the verdict but stays on the report, struck through, with your reason. Do not void a low result: that is what the acceptance test is for." }),
      field("cv-reason", "Reason (required)", ""),
      el("div", { cls: "btnrow" }, el("button", { cls: "btn danger", type: "submit", text: "Void set " + s.id })));
    vf.addEventListener("submit", function (ev) {
      ev.preventDefault();
      if (!window.confirm("Void set " + s.id + "? This cannot be undone.")) return;
      api("/api/void", { set: s.id, reason: $("cv-reason").value })
        .then(function () { flash("Set " + s.id + " voided.", "ok"); return load(); })
        .catch(function (e) { flash("Not voided: " + e.message, "bad"); });
    });
    body.appendChild(vf);
  }
  $("cor-set").addEventListener("change", renderCorrect);

  // ---------- acceptance figures ----------
  var SOURCES = {
    IS456: [
      "IS 456:2000 with Amendments 1 (June 2001) and 2 (September 2005), BIS copy at law.resource.org, read 29 Dec 2026: clause 16.1 \u201cany group of four non-overlapping consecutive test results\u201d; Table 11 M15: mean \u2265 fck + 0.825 x SD (rounded to 0.5) or fck + 3, individual \u2265 fck \u2212 3; M20 and above: fck + 4 and fck \u2212 4.",
      "Amendment 3 (August 2007) is reported by secondary sources to change the M20-and-above row to fck + 3 and fck \u2212 3. The starting values use that; it was not read in the amendment itself.",
      "Table 8 assumed SD (3.5 for M10\u2013M15, 4.0 for M20\u2013M25, 5.0 for M30\u2013M50). The Table 8 note: these values assume good site control (cement stored properly, weigh batching of all materials, controlled water, regular checks of aggregate grading, moisture, workability and strength); where control falls short of that, increase them by 1 N/mm\u00b2, which the starting values do not do. 9.2.4.1: at least 30 results for an established SD; 15.4: mean of three specimens, a specimen more than 15 % off voids the sample. From the 2000 text.",
      "Small-pour rule (fewer than four samples, up to 30 m\u00b3: mean \u2265 fck + 4, individual \u2265 fck \u2212 2): secondary sources only."],
    ACI318: [
      "ACI 318 26.12.3.1 as carried into NSCP 2015 Vol. I 426.12.3.1, read from secondary sources only: every average of any three consecutive strength tests \u2265 f'c; no test below f'c by more than 3.5 MPa when f'c \u2264 35 MPa, or below 0.90 f'c above 35 MPa.",
      "A strength test is the mean of at least two 150 x 300 mm or three 100 x 200 mm cylinders (ACI 318 26.12.1.1, secondary source). ASTM C39 is reported to allow 28 days \u00b1 20 h; dates here are whole days, so the window starts at 0."]
  };

  function rulesInput(id, label, value, hint) {
    return el("div", { cls: "field" }, el("label", { for: id }, label, hint ? el("span", { cls: "hint", text: " " + hint }) : null), el("input", { type: "text", id: id, value: value, inputmode: "decimal" }));
  }
  function renderRules(fromDefaults) {
    var std = $("rules-standard").value, rs = state.rules[std], r = fromDefaults ? state.defaults[std] : rs.rules;
    var st = clear($("rules-status")), c = rs.rules.confirmed;
    st.appendChild(el("p", { cls: c ? "note" : "banner warnb", text: c ? "In force: confirmed by " + c.by + " on " + c.on + " against " + c.reference + " (entry " + rs.seq + ")." :
      rs.default ? "In force: the built-in starting values below. NOT confirmed: every verdict and report under this code is stamped DRAFT." : "In force: figures saved at entry " + rs.seq + ", NOT confirmed. Reports are stamped DRAFT." }));
    st.appendChild(el("ul", { cls: "source" }, SOURCES[std].map(function (t) { return el("li", { text: t }); })));

    var f = clear($("rules-form"));
    r.bands.forEach(function (b, i) {
      var p = "rb" + i + "-";
      f.appendChild(el("div", { cls: "bandrow" }, el("p", { cls: "lab", text: "Grade band " + (i + 1) }), el("div", { cls: "rgrid" },
        rulesInput(p + "from", "From grade (N/mm\u00b2)", h(b.fromFck)), rulesInput(p + "mean", "Mean \u2265 grade +", h(b.meanMargin)),
        rulesInput(p + "sdf", "or grade + SD x", (b.sdFactor / 1000).toFixed(3), "0 = no SD term"),
        rulesInput(p + "ind", "Each \u2265 grade \u2212", h(b.indivMargin)), rulesInput(p + "pct", "or each \u2265 grade x (100 \u2212 %)", String(b.indivPct), "0 = use the margin"))));
    });
    f.appendChild(el("div", { cls: "rgrid" },
      rulesInput("rr-group", "Results per group", String(r.groupSize)),
      el("div", { cls: "field" }, el("label", { for: "rr-rolling" }, el("input", { type: "checkbox", id: "rr-rolling", checked: r.rolling }), "Every run (rolling), not non-overlapping")),
      rulesInput("rr-sdround", "Round SD term to (N/mm\u00b2)", h(r.sdRound)),
      rulesInput("rr-estn", "Results for an established SD", String(r.establishedN)),
      rulesInput("rr-var", "Specimen variation limit (%)", String(r.variationPct), "0 = no check"),
      rulesInput("rr-min", "Minimum specimens", String(r.minSpecimens)),
      rulesInput("rr-minsmall", "Minimum, small specimens", String(r.minSmall)),
      rulesInput("rr-smallunder", "Small means under (mm)", String(r.smallUnder)),
      rulesInput("rr-early", "Days early still counted", String(r.ageEarly)),
      rulesInput("rr-late", "Days late still counted", String(r.ageLate))));
    var sd = el("div", { cls: "rgrid" });
    (r.assumedSD || []).forEach(function (a, i) {
      sd.appendChild(rulesInput("ra" + i + "-up", "Assumed SD up to grade", h(a.upToFck)));
      sd.appendChild(rulesInput("ra" + i + "-sd", "SD (N/mm\u00b2)", h(a.sd)));
    });
    if ((r.assumedSD || []).length) { f.appendChild(el("h3", { text: "Assumed standard deviation until one is established" })); f.appendChild(sd); }
    if (std === "IS456") {
      var sl = r.smallLot || { meanMargin: 400, indivMargin: 200 };
      f.appendChild(el("h3", { text: "Small-pour check (reference only, never a pass)" }));
      f.appendChild(el("div", { cls: "rgrid" },
        el("div", { cls: "field" }, el("label", { for: "rr-sl" }, el("input", { type: "checkbox", id: "rr-sl", checked: !!r.smallLot }), "Show the small-pour check")),
        rulesInput("rr-slmean", "Mean \u2265 grade +", h(sl.meanMargin)), rulesInput("rr-slind", "Each \u2265 grade \u2212", h(sl.indivMargin))));
    }
    f.appendChild(el("h3", { text: "Confirmation" }));
    f.appendChild(el("div", { cls: "field" }, el("label", { for: "rr-confirm" }, el("input", { type: "checkbox", id: "rr-confirm" }),
      "I am the engineer responsible and I have checked every figure above against the current text of the code, with its amendments")));
    f.appendChild(el("div", { cls: "row3" }, field("rr-by", "Engineer's name", c ? c.by : ""),
      el("div", { cls: "field" }, el("label", { for: "rr-on", text: "Date checked" }), el("input", { type: "date", id: "rr-on" })),
      field("rr-ref", "Copy of the code checked", c ? c.reference : "", { placeholder: "e.g. BIS copy of IS 456:2000 with Amd 1 to 6" })));
    f.appendChild(el("div", { cls: "btnrow" },
      el("button", { cls: "btn primary", type: "submit", text: "Save figures" }),
      el("button", { cls: "btn ghost", type: "button", text: "Fill in the built-in starting values", onclick: function () { renderRules(true); flash("Starting values filled in. Nothing is saved until you press Save figures.", "ok"); } })));
    f.appendChild(el("p", { cls: "note", text: "Saving writes a new entry to the register; earlier verdicts are re-worked under the figures in force, and each report prints the entry its figures came from. Saving without the confirmation box ticked leaves the figures unconfirmed." }));
  }
  $("rules-standard").addEventListener("change", function () { renderRules(false); });
  $("rules-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var std = $("rules-standard").value, r = state.rules[std].rules, v = function (id) { return $(id).value; };
    var body = { standard: std, groupSize: v("rr-group"), rolling: $("rr-rolling").checked, sdRound: v("rr-sdround"), establishedN: v("rr-estn"),
      variationPct: v("rr-var"), minSpecimens: v("rr-min"), minSmall: v("rr-minsmall"), smallUnder: v("rr-smallunder"), ageEarly: v("rr-early"), ageLate: v("rr-late"),
      bands: r.bands.map(function (_, i) { var p = "rb" + i + "-"; return { fromFck: v(p + "from"), meanMargin: v(p + "mean"), sdFactor: v(p + "sdf"), indivMargin: v(p + "ind"), indivPct: v(p + "pct") }; }),
      assumedSD: (r.assumedSD || []).map(function (_, i) { return { upToFck: v("ra" + i + "-up"), sd: v("ra" + i + "-sd") }; }),
      smallLot: $("rr-sl") && $("rr-sl").checked ? { meanMargin: v("rr-slmean"), indivMargin: v("rr-slind") } : null,
      confirm: $("rr-confirm").checked, by: v("rr-by"), on: v("rr-on"), reference: v("rr-ref") };
    api("/api/rules", body).then(function () {
      flash(body.confirm ? "Figures saved and confirmed." : "Figures saved, NOT confirmed: reports stay DRAFT.", body.confirm ? "ok" : "bad");
      return load();
    }).catch(function (e) { flash("Not saved: " + e.message, "bad"); });
  });

  // ---------- log ----------
  function summary(e) {
    if (e.kind === "set") return "Set " + e.set.id + " registered: " + e.set.batch + ", " + e.set.location + ", cast " + e.set.cast;
    if (e.kind === "correct-set") return "Set " + e.set.id + " corrected (supersedes " + e.supersedes + "): " + e.reason;
    if (e.kind === "result") return e.result.age + "-day result for " + e.result.set + ": " + e.result.loads.length + " specimen(s), crushed " + e.result.tested;
    if (e.kind === "correct-result") return e.result.age + "-day result for " + e.result.set + " corrected (supersedes " + e.supersedes + "): " + e.reason;
    if (e.kind === "void") return "Set " + e.voidSet + " voided: " + e.reason;
    if (e.kind === "rules") return "Acceptance figures for " + e.rules.standard + (e.rules.confirmed ? " confirmed by " + e.rules.confirmed.by : " saved, not confirmed");
    return e.kind;
  }
  function renderLog() {
    api("/api/log").then(function (l) {
      var st = clear($("log-status")), b = l.chain.break;
      st.appendChild(el("p", { cls: b ? "banner" : "note", text: b ? "Chain BROKEN at entry " + b.seq + " (position " + (b.index + 1) + "): " + b.reason + "." : l.chain.entries ? "Chain verified: " + l.chain.entries + " entries, each linked to the one before." : "The register is empty." }));
      var tb = clear($("log-table").tBodies[0]);
      l.entries.slice().reverse().forEach(function (e) {
        tb.appendChild(el("tr", null, td("#", String(e.seq), "num"), td("Recorded", localTime(e.recorded)), td("Entry", summary(e)), td("Hash", e.hash.slice(0, 12), "mono")));
      });
    }).catch(function (e) { flash("Could not read the log: " + e.message, "bad"); });
  }

  load();
})();
