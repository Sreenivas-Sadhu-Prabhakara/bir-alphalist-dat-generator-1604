/* Alphalist generator interface. All checking happens in the Go binary; this
   only gathers the inputs, posts them to the same-origin API and shows the
   answer. Amounts arrive as whole centavos and are formatted as strings. */
(function () {
  "use strict";

  var form = "1604C";
  var amountNames = {};
  var byId = function (id) { return document.getElementById(id); };

  function peso(c) {
    var neg = c < 0, s = String(Math.abs(c));
    while (s.length < 3) s = "0" + s;
    var whole = s.slice(0, -2).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    return (neg ? "-" : "") + "₱" + whole + "." + s.slice(-2);
  }

  function el(tag, attrs, text) {
    var e = document.createElement(tag);
    Object.keys(attrs || {}).forEach(function (k) { e.setAttribute(k, attrs[k]); });
    if (text !== undefined) e.textContent = text;
    return e;
  }

  function flash(message, level) {
    var f = byId("flash");
    f.textContent = message;
    f.dataset.level = level || "";
    f.hidden = !message;
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") === 0) {
        return response.json().then(function (data) {
          if (!response.ok) throw new Error(data.error || ("HTTP " + response.status));
          return data;
        });
      }
      if (!response.ok) throw new Error("HTTP " + response.status);
      return response;
    });
  }

  function setForm(f) {
    form = f;
    document.querySelectorAll("#form-seg button").forEach(function (b) {
      b.setAttribute("aria-pressed", String(b.dataset.form === f));
    });
    byId("template").href = "api/template?form=" + f;
    byId("download").disabled = true;
    byId("results").hidden = true;
  }

  function request() {
    return {
      form: form,
      csv: byId("csv").value,
      agent: {
        tin: byId("a-tin").value, branch: byId("a-branch").value, rdo: byId("a-rdo").value,
        name: byId("a-name").value, year: parseInt(byId("a-year").value, 10) || 0
      },
      branchWidth: parseInt(byId("p-width").value, 10),
      defaultSchedule: parseInt(byId("p-sched").value, 10) || 1,
      thirteenthMonthCeiling: byId("p-ceiling").value
    };
  }

  function counts(r) {
    var rows = (r.employees || r.payees || []).length;
    var box = byId("counts");
    box.textContent = "";
    [[rows, "rows", "green"], [r.errors, "errors", r.errors ? "red" : "green"],
     [r.warnings, "warnings", r.warnings ? "amber" : "green"], [r.totals.length, "schedules", ""]]
      .forEach(function (c) {
        var d = el("div", { "class": "c " + c[2] });
        d.appendChild(el("div", { "class": "n" }, String(c[0])));
        d.appendChild(el("div", { "class": "l" }, c[1]));
        box.appendChild(d);
      });
  }

  function table(id, head, rows, numFrom) {
    var t = byId(id);
    var thead = t.querySelector("thead"), tbody = t.querySelector("tbody");
    thead.textContent = ""; tbody.textContent = "";
    var tr = el("tr");
    head.forEach(function (h, i) { tr.appendChild(el("th", i >= numFrom ? { "class": "num" } : {}, h)); });
    thead.appendChild(tr);
    rows.forEach(function (row) {
      var r = el("tr");
      row.forEach(function (v, i) {
        if (v instanceof Node) { var td = el("td"); td.appendChild(v); r.appendChild(td); return; }
        r.appendChild(el("td", i >= numFrom ? { "class": "num" } : (i === head.length - 1 ? { "class": "msg" } : {}), v));
      });
      tbody.appendChild(r);
    });
  }

  function personName(p) {
    if (p.registeredName) return p.registeredName;
    return [p.lastName + ",", p.firstName, p.middleName].join(" ").trim();
  }

  function render(data) {
    var r = data.result;
    byId("results").hidden = false;
    counts(r);

    var issues = byId("issues");
    issues.textContent = "";
    if (r.issues.length) {
      var wrap = el("div", { "class": "tablewrap" });
      var t = el("table", { "class": "breakdown", id: "issue-table" });
      t.appendChild(el("thead")); t.appendChild(el("tbody"));
      wrap.appendChild(t); issues.appendChild(wrap);
      table("issue-table", ["Level", "Where", "Column", "What to look at"], r.issues.map(function (i) {
        return [el("span", { "class": "lvl " + i.level }, i.level), i.line ? "CSV line " + i.line : "return",
          i.field || "", i.message];
      }), 99);
    } else {
      issues.appendChild(el("p", { "class": "hint" }, "No errors and no warnings."));
    }

    var names = amountNames[r.form] || [];
    table("totals", ["Schedule", "Rows"].concat(names), r.totals.map(function (t) {
      return [String(t.schedule), String(t.rows)].concat(t.sums.map(peso));
    }), 1);

    if (r.form === "1604C") {
      table("rows", ["Sched", "Seq", "TIN", "Name", "Period", "Taxable", "Table tax", "Tax due", "Withheld"],
        r.employees.map(function (e) {
          return [String(e.schedule), String(e.seq), e.tin + "-" + e.branch, personName(e),
            e.from.slice(5, 10) + " to " + e.to.slice(5, 10),
            peso(e.txTotal), peso(e.computedTax), peso(e.taxDue), peso(e.withheldAdjusted)];
        }), 5);
    } else {
      table("rows", ["Sched", "Seq", "TIN", "Name", "ATC", "Rate %", "Income", "Rate × income", "Withheld"],
        r.payees.map(function (p) {
          return [String(p.schedule), String(p.seq), p.tin + "-" + p.branch, personName(p), p.atc, p.rate,
            peso(p.income), peso(p.expected), peso(p.withheld)];
        }), 5);
    }

    byId("dat").textContent = data.dat;
    byId("dat").hidden = byId("dat-h").hidden = !data.dat;
    byId("download").disabled = !data.dat;
    byId("download").textContent = data.dat ? "Download " + r.fileName : "Download the .DAT file";
    if (r.errors) flash(r.errors + " error(s) to fix before the file can be written.", "bad");
    else flash("Ready: " + r.fileName + (r.warnings ? " — " + r.warnings + " warning(s) worth a look." : ""), "ok");
  }

  function check() {
    flash("");
    api("POST", "api/check", request()).then(render).catch(function (e) {
      byId("results").hidden = true;
      byId("download").disabled = true;
      flash(e.message, "bad");
    });
  }

  function download() {
    var name = "";
    api("POST", "api/dat", request()).then(function (response) {
      var cd = response.headers.get("Content-Disposition") || "";
      var m = /filename="([^"]+)"/.exec(cd);
      name = m ? m[1] : "alphalist.DAT";
      return response.blob();
    }).then(function (blob) {
      var url = URL.createObjectURL(blob);
      var a = el("a", { href: url, download: name });
      document.body.appendChild(a); a.click(); a.remove();
      setTimeout(function () { URL.revokeObjectURL(url); }, 1000);
      flash("Saved " + name + ". Validate it in the BIR's own module before submitting.", "ok");
    }).catch(function (e) { flash(e.message, "bad"); });
  }

  function load() {
    api("GET", "api/state").then(function (s) {
      amountNames = s.amounts;
      byId("data-file").textContent = s.dataFile.split(/[\\/]/).pop();
      byId("data-file").title = "Agent details are remembered in " + s.dataFile;
      var p = s.profile, a = p.agent || {};
      byId("a-tin").value = a.tin || "";
      byId("a-branch").value = a.branch || "";
      byId("a-rdo").value = a.rdo || "";
      byId("a-name").value = a.name || "";
      byId("a-year").value = a.year || "";
      byId("p-width").value = String(p.branchWidth || 4);
      byId("p-sched").value = String(p.defaultSchedule || 1);
      byId("p-ceiling").value = p.thirteenthMonthCeiling || "90000.00";
    }).catch(function (e) { flash("Could not load: " + e.message, "bad"); });
  }

  document.querySelectorAll("#form-seg button").forEach(function (b) {
    b.addEventListener("click", function () { setForm(b.dataset.form); });
  });
  byId("file").addEventListener("change", function () {
    var f = this.files && this.files[0];
    if (!f) return;
    f.text().then(function (text) { byId("csv").value = text; flash("Loaded " + f.name + ".", "ok"); });
  });
  byId("check").addEventListener("click", check);
  byId("download").addEventListener("click", download);
  load();
})();
