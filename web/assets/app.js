/* Attendance & Leave for Micro-Teams — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of the back-dating rule, the session pairing or the pay arithmetic to drift
 * out of step with the one that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a name, a place or a reason is whatever somebody typed, and it goes into the
 * page as text and never as markup.
 *
 * The only outward-facing thing here is a wa.me link, which is an anchor the
 * owner clicks. Nothing in this file fetches it. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      // An empty string is kept: site="" asks about the unnamed main
      // premises and is a real question. Only an absent value is dropped.
      if (value === undefined || value === null) return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body, isText) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = isText ? "text/csv" : "application/json";
      options.body = isText ? body : JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function option(value, label) {
    var node = el("option", null, label);
    node.value = value;
    return node;
  }

  function fill(select, items, keep) {
    var previous = keep === undefined ? select.value : keep;
    clear(select);
    items.forEach(function (item) { select.appendChild(option(item.code, item.label)); });
    if (previous !== null && previous !== undefined) select.value = previous;
    if (select.selectedIndex < 0 && select.options.length) select.selectedIndex = 0;
  }

  /* ---------- state the page keeps ---------- */

  var state = null;          // the last /api/state payload
  var lastDay = null;        // the last /api/day payload
  var MONTHS = ["January", "February", "March", "April", "May", "June",
    "July", "August", "September", "October", "November", "December"];

  // ALL_SITES is the sentinel the site dropdown uses for "everybody". It has
  // to become no site parameter at all rather than an empty one: the API
  // reads an absent site as the whole firm and an empty one as the unnamed
  // main premises, and they are different questions.
  var ALL_SITES = "__all";

  function currentSite() {
    var select = byId("site");
    return select && select.value !== null ? select.value : ALL_SITES;
  }

  function onDay() { return byId("on").value || undefined; }

  // siteParams puts the site into an object only when one branch is selected.
  function siteParams(params) {
    var site = currentSite();
    if (site !== ALL_SITES) params.site = site;
    return params;
  }

  function scope(extra) {
    var params = siteParams({ on: onDay() });
    if (extra) Object.keys(extra).forEach(function (key) { params[key] = extra[key]; });
    return params;
  }

  function staffOptions() {
    if (!state) return [];
    return state.roster.map(function (person) {
      return { code: person.code, label: person.name + (person.site ? " · " + person.site : "") };
    });
  }

  function personFor(code) {
    if (!state) return null;
    for (var i = 0; i < state.roster.length; i++) {
      if (state.roster[i].code === code) return state.roster[i];
    }
    return null;
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));

  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    if (name === "leave") drawLeave();
    if (name === "roster") drawRoster();
    if (name === "data") drawLog();
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- today ---------- */

  function countBox(className, number, label) {
    var box = el("div", "c " + className);
    box.appendChild(el("div", "n", number));
    box.appendChild(el("div", "l", label));
    return box;
  }

  function statusChip(row) {
    var chip = el("span", "chip " + row.tone, statusLabel(row));
    return chip;
  }

  function statusLabel(row) {
    switch (row.status) {
      case "present": return "Present";
      case "open": return "No check-out";
      case "leave": return "On leave";
      case "rest": return "Weekly off";
      case "absent": return "Not recorded";
      default: return row.status;
    }
  }

  function drawDay() {
    return api("GET", "api/day" + query(scope())).then(function (board) {
      lastDay = board;
      var counts = byId("day-counts");
      clear(counts);
      counts.appendChild(countBox("green", board.count.present, "Present"));
      counts.appendChild(countBox("amber", board.count.open, "No check-out"));
      counts.appendChild(countBox("amber", board.count.leave, "On leave"));
      counts.appendChild(countBox("red", board.count.absent, "Not recorded"));
      counts.appendChild(countBox("grey", board.count.rest, "Weekly off"));

      var body = byId("day-table").querySelector("tbody");
      clear(body);
      board.rows.forEach(function (row) {
        var tr = el("tr");
        if (row.status === "absent") tr.className = "gone";

        tr.appendChild(cell(statusChip(row)));

        var who = el("td");
        who.appendChild(el("strong", null, row.name));
        var sub = el("span", "sub2", row.staff + (row.field ? " · works away from the premises" : ""));
        who.appendChild(sub);
        tr.appendChild(who);

        tr.appendChild(text("mono", row.firstIn || "—"));
        tr.appendChild(text("mono", row.lastOut || "—"));
        tr.appendChild(text("num", row.worked));
        tr.appendChild(text("num", row.overtimeMinutes > 0 ? "+" + minutes(row.overtimeMinutes) : "—"));

        var flags = el("td", "flags");
        if (row.leaveType) flags.appendChild(el("div", null, leaveLabel(row.leaveType) + (row.leaveHalfDay ? " (half day)" : "")));
        row.flags.forEach(function (flag) { flags.appendChild(el("div", null, flag)); });
        tr.appendChild(flags);

        var acts = el("td", "acts");
        if (row.status === "open" || row.status === "absent") {
          var ask = el("button", null, "Message");
          ask.type = "button";
          ask.addEventListener("click", function () {
            byId("msg-kind").value = row.status === "open" ? "missing-punch" : "absent-query";
            byId("msg-staff").value = row.staff;
            show("messages");
            drawMessages();
          });
          acts.appendChild(ask);
        }
        tr.appendChild(acts);
        body.appendChild(tr);
      });
      byId("day-empty").hidden = board.rows.length > 0;
    });
  }

  function cell(child) {
    var td = el("td");
    td.appendChild(child);
    return td;
  }

  function text(className, value) { return el("td", className, value); }

  function minutes(total) {
    var hours = Math.floor(total / 60);
    var rest = total % 60;
    return hours + "h " + (rest < 10 ? "0" : "") + rest + "m";
  }

  function leaveLabel(code) {
    if (!state) return code;
    for (var i = 0; i < state.leaveTypes.length; i++) {
      if (state.leaveTypes[i].code === code) return state.leaveTypes[i].label;
    }
    return code;
  }

  byId("quick-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var body = {
      kind: byId("q-kind").value,
      staff: byId("q-staff").value,
      on: byId("on").value || state.today,
      at: byId("q-at").value,
      source: "whatsapp",
      place: byId("q-place").value
    };
    api("POST", "api/event", body).then(function (result) {
      flash(result.note, result.event.backDated ? "warn" : "ok");
      byId("q-at").value = "";
      byId("q-place").value = "";
      return refresh();
    }).catch(function (err) {
      // The commonest cause is an entry for an earlier day with no reason,
      // and the form for that lives on the next tab.
      fail(err);
      if (String(err.message || "").indexOf("back-dated") >= 0) {
        byId("e-staff").value = body.staff;
        byId("e-kind").value = body.kind;
        byId("e-on").value = body.on;
        byId("e-at").value = body.at;
        byId("e-place").value = body.place;
        kindChanged();
        show("record");
        flash("That day is in the past, so the entry needs a reason. Fill it in here and it will be recorded, marked as written up late.", "warn");
      }
    });
  });

  /* ---------- record an entry ---------- */

  function kindChanged() {
    var kind = byId("e-kind").value;
    var punch = kind === "in" || kind === "out";
    byId("e-at-field").hidden = !punch;
    byId("e-place-field").hidden = !punch;
    byId("e-photo-field").hidden = !punch;
    byId("e-leave-fields").hidden = kind !== "leave-request";
    byId("e-decision-fields").hidden = kind !== "leave-decision";
    byId("e-corrects-field").hidden = kind !== "correction";
    byId("e-text-field").hidden = kind !== "note";
    byId("e-at").required = punch;

    var hint = byId("e-reason-hint");
    if (kind === "correction") {
      hint.textContent = "required — say what was wrong with the entry you are correcting";
    } else {
      hint.textContent = "needed for any entry about an earlier day, at least " +
        (state ? state.minReasonLength : 6) + " characters";
    }
    backdateChanged();
  }

  function backdateChanged() {
    var note = byId("e-backdate-note");
    var day = byId("e-on").value;
    if (!state || !day || day >= state.today) {
      note.hidden = true;
      return;
    }
    var days = Math.round((Date.parse(state.today) - Date.parse(day)) / 86400000);
    note.textContent = "This entry is for " + day + " and today is " + state.today +
      ", so it will go into the register marked as written up " + days +
      " day(s) late, with the reason you give. That is normal — a shop does not stop to type on a Saturday — but it is never hidden.";
    note.hidden = false;
  }

  byId("e-kind").addEventListener("change", kindChanged);
  byId("e-on").addEventListener("change", backdateChanged);

  byId("event-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var kind = byId("e-kind").value;
    var body = {
      kind: kind,
      staff: byId("e-staff").value,
      on: byId("e-on").value,
      source: byId("e-source").value,
      reason: byId("e-reason").value
    };
    if (kind === "in" || kind === "out") {
      body.at = byId("e-at").value;
      body.place = byId("e-place").value;
      body.photoRef = byId("e-photo").value;
    }
    if (kind === "leave-request") {
      body.leave = {
        type: byId("e-leave-type").value,
        from: byId("e-leave-from").value,
        to: byId("e-leave-to").value,
        halfDay: byId("e-leave-half").checked,
        note: byId("e-leave-note").value
      };
    }
    if (kind === "leave-decision") {
      body.decision = {
        requestSeq: Number(byId("e-decision-seq").value),
        status: byId("e-decision-status").value,
        note: byId("e-decision-note").value
      };
    }
    if (kind === "correction") body.corrects = Number(byId("e-corrects").value);
    if (kind === "note") body.text = byId("e-text").value;

    api("POST", "api/event", body).then(function (result) {
      flash(result.note, result.event.backDated ? "warn" : "ok");
      byId("e-reason").value = "";
      byId("e-at").value = "";
      byId("e-corrects").value = "";
      byId("e-text").value = "";
      return refresh();
    }).catch(fail);
  });

  /* ---------- leave ---------- */

  function drawLeave() {
    return api("GET", "api/leave").then(function (records) {
      var list = byId("leave-list");
      clear(list);
      records.forEach(function (record) {
        var card = el("div", "leaverow " + record.status);
        var head = el("div", "head");
        head.appendChild(el("span", "who", record.name));
        head.appendChild(el("span", "chip " + toneForStatus(record.status), record.status));
        head.appendChild(el("span", "seq", "entry " + record.seq +
          (record.decidedSeq ? ", answered by entry " + record.decidedSeq : "")));
        if (record.backDated) head.appendChild(el("span", "basis late", "written up after it began"));
        card.appendChild(head);

        var dates = record.span.from + (record.span.to !== record.span.from ? " to " + record.span.to : "");
        card.appendChild(el("p", "dates", leaveLabel(record.span.type) + " · " + dates +
          (record.span.halfDay ? " · half day" : " · " + halves(record.halves) + " day(s)")));
        if (record.note) card.appendChild(el("p", "note2", record.note));
        card.appendChild(el("p", "note2", "Asked for on " + record.requestedOn +
          (record.decidedOn ? ", answered on " + record.decidedOn : ", not yet answered")));

        var buttons = el("div", "btnrow");
        if (record.status === "requested") {
          state.leaveStatuses.forEach(function (status) {
            var button = el("button", "btn ghost", status === "approved" ? "Approve" :
              status === "rejected" ? "Not this time" : "Cancel it");
            button.type = "button";
            button.addEventListener("click", function () { decide(record, status); });
            buttons.appendChild(button);
          });
        } else {
          var again = el("button", "btn ghost", "Change the answer");
          again.type = "button";
          again.addEventListener("click", function () {
            byId("e-kind").value = "leave-decision";
            kindChanged();
            byId("e-staff").value = record.staff;
            byId("e-on").value = state.today;
            fillDecisionRequests(record.seq);
            show("record");
          });
          buttons.appendChild(again);
        }
        var message = el("button", "btn ghost", "Message the answer");
        message.type = "button";
        message.addEventListener("click", function () {
          byId("msg-kind").value = "leave-decision";
          show("messages");
          drawMessages(record.seq);
        });
        buttons.appendChild(message);
        card.appendChild(buttons);
        list.appendChild(card);
      });
      byId("leave-empty").hidden = records.length > 0;
      fillDecisionRequests();
    });
  }

  function toneForStatus(status) {
    if (status === "approved") return "green";
    if (status === "rejected") return "red";
    if (status === "requested") return "amber";
    return "";
  }

  function halves(count) {
    var whole = Math.floor(count / 2);
    if (count % 2 === 0) return String(whole);
    return whole === 0 ? "½" : whole + "½";
  }

  function decide(record, status) {
    api("POST", "api/event", {
      kind: "leave-decision",
      staff: record.staff,
      on: state.today,
      decision: { requestSeq: record.seq, status: status, note: "" }
    }).then(function (result) {
      flash(result.note, "ok");
      return refresh();
    }).catch(fail);
  }

  function fillDecisionRequests(selected) {
    return api("GET", "api/leave").then(function (records) {
      var items = records.map(function (record) {
        return {
          code: String(record.seq),
          label: "#" + record.seq + " · " + record.name + " · " +
            leaveLabel(record.span.type) + " from " + record.span.from + " · " + record.status
        };
      });
      fill(byId("e-decision-seq"), items, selected !== undefined ? String(selected) : undefined);
    });
  }

  byId("bal-run").addEventListener("click", function () {
    var code = byId("bal-staff").value;
    api("GET", "api/balances" + query({ staff: code, year: byId("bal-year").value }))
      .then(function (payload) {
        var body = byId("bal-body");
        clear(body);
        var table = el("table", "bal");
        var head = el("tr");
        ["Leave", "Days a year", "Approved", "Waiting", "Left"].forEach(function (name, index) {
          head.appendChild(el("th", index === 0 ? null : "num", name));
        });
        table.appendChild(head);
        payload.balances.forEach(function (balance) {
          var tr = el("tr");
          var first = el("td");
          first.appendChild(el("span", null, leaveLabel(balance.type)));
          if (balance.statutory) first.appendChild(el("span", "basis statute", " art. 95"));
          tr.appendChild(first);
          tr.appendChild(el("td", "num", balance.entitled || "—"));
          tr.appendChild(el("td", "num", halves(balance.approvedHalves)));
          tr.appendChild(el("td", "num", halves(balance.pendingHalves)));
          tr.appendChild(el("td", "num" + (balance.remainingHalves < 0 ? " neg" : ""), halves(balance.remainingHalves)));
          table.appendChild(tr);
        });
        body.appendChild(table);
        byId("sil-note").textContent = payload.serviceIncentiveLeave.why;
      }).catch(fail);
  });

  /* ---------- monthly sheet ---------- */

  function sheetQuery() {
    return query(siteParams({ year: byId("m-year").value, month: byId("m-month").value }));
  }

  byId("m-run").addEventListener("click", drawSheet);
  byId("m-print").addEventListener("click", function () { window.print(); });

  function drawSheet() {
    byId("m-export").href = "api/month.csv" + sheetQuery();
    return api("GET", "api/month" + sheetQuery()).then(function (sheet) {
      var body = byId("sheet-body");
      clear(body);

      if (!sheet.chain.intact) {
        body.appendChild(el("p", "chainbar", "This sheet was built from a register whose hash chain is broken: " + sheet.chain.problem));
      }
      if (sheet.outOfDate.length > 0) {
        body.appendChild(el("p", "chainbar", "The amounts below still use " + sheet.outOfDate.length +
          " out-of-date pay setting(s), so pay may be too low. Not included yet: " +
          sheet.outOfDate.map(function (item) { return item.action; }).join("; ") + "."));
      }
      if (sheet.openDays > 0) {
        body.appendChild(el("p", "flash", sheet.openDays + " day(s) have a check-in and no check-out. Those days carry no hours. Settle them before payroll."));
      }

      var totals = el("div", "totals");
      totals.appendChild(totalBox(sheet.presentDays, "Days present"));
      totals.appendChild(totalBox(sheet.absentDays, "Not recorded"));
      totals.appendChild(totalBox(halves(sheet.leaveHalves), "Leave days"));
      totals.appendChild(totalBox(sheet.worked, "Hours"));
      totals.appendChild(totalBox(sheet.gross, "Comes to"));
      body.appendChild(totals);

      var wrap = el("div", "tablewrap");
      var table = el("table", "breakdown board");
      var head = el("tr");
      ["Who", "Present", "Leave", "Not recorded", "Weekly offs", "Hours", "Over", "Night", "Late", "Short", "Written up late", "Comes to"]
        .forEach(function (name, index) { head.appendChild(el("th", index === 0 ? null : "num", name)); });
      table.appendChild(head);

      sheet.rows.forEach(function (row) {
        var tr = el("tr");
        var who = el("td");
        who.appendChild(el("strong", null, row.name));
        who.appendChild(el("span", "sub2", row.staff + (row.field ? " · away from the premises" : "")));
        tr.appendChild(who);
        tr.appendChild(el("td", "num", row.presentDays + " / " + row.expected));
        tr.appendChild(el("td", "num", halves(row.leaveHalves)));
        tr.appendChild(el("td", "num", row.absentDays));
        tr.appendChild(el("td", "num", row.restDays + (row.restDaysWorked ? " (+" + row.restDaysWorked + " worked)" : "")));
        tr.appendChild(el("td", "num", row.worked));
        tr.appendChild(el("td", "num", row.overtimeMinutes ? minutes(row.overtimeMinutes) : "—"));
        tr.appendChild(el("td", "num", row.nightMinutes ? minutes(row.nightMinutes) : "—"));
        tr.appendChild(el("td", "num", row.lateDays ? row.lateDays + " · " + minutes(row.lateMinutes) : "—"));
        tr.appendChild(el("td", "num", row.shortMinutes ? minutes(row.shortMinutes) : "—"));
        tr.appendChild(el("td", "num", row.backDatedDays + (row.correctedDays ? " · " + row.correctedDays + " corrected" : "")));
        tr.appendChild(el("td", "num", row.priced ? row.gross : "no wage set"));
        table.appendChild(tr);
      });
      wrap.appendChild(table);
      body.appendChild(wrap);

      if (sheet.rows.length === 0) {
        body.appendChild(el("p", "empty", "Nobody was on the roster in " + sheet.label + "."));
      }
    }).catch(fail);
  }

  function totalBox(number, label) {
    var box = el("div", "t");
    box.appendChild(el("div", "n", number));
    box.appendChild(el("div", "l", label));
    return box;
  }

  /* ---------- prepared messages ---------- */

  byId("msg-run").addEventListener("click", function () { drawMessages(); });

  function messageQuery(seq) {
    var params = scope({ kind: byId("msg-kind").value, staff: byId("msg-staff").value });
    if (seq !== undefined) params.seq = seq;
    if (byId("msg-kind").value === "month-summary") {
      params.year = byId("m-year").value;
      params.month = byId("m-month").value;
    }
    return query(params);
  }

  function drawMessages(seq) {
    var suffix = messageQuery(seq);
    byId("msg-export").href = "api/messages.txt" + suffix;
    return api("GET", "api/messages" + suffix).then(function (payload) {
      var body = byId("msg-body");
      clear(body);
      payload.drafts.forEach(function (draft) {
        var card = el("div", "draft");
        card.appendChild(el("h3", null, messageLabel(draft.kind)));
        card.appendChild(el("p", "to", "To: " + draft.to + (draft.phone ? " · +" + draft.phone : "")));

        var pre = el("pre", "msg", draft.text);
        card.appendChild(pre);

        var buttons = el("div", "btnrow");
        var copy = el("button", "btn primary", "Copy the message");
        copy.type = "button";
        copy.addEventListener("click", function () { copyText(draft.text, copy); });
        buttons.appendChild(copy);
        card.appendChild(buttons);

        if (draft.link) {
          var line = el("p", "link");
          line.appendChild(el("span", null, "Open WhatsApp with it typed in: "));
          var anchor = el("a", null, draft.link);
          anchor.href = draft.link;
          anchor.target = "_blank";
          anchor.rel = "noreferrer noopener";
          line.appendChild(anchor);
          card.appendChild(line);
          card.appendChild(el("p", "note3", "That opens WhatsApp with the message in the box. Nothing is sent until you press send."));
        }
        if (draft.note) card.appendChild(el("p", "note3", draft.note));
        body.appendChild(card);
      });
      if (payload.drafts.length === 0) {
        body.appendChild(el("p", "empty", "Nothing to send for this day."));
      }
    }).catch(fail);
  }

  function messageLabel(code) {
    if (state) {
      for (var i = 0; i < state.messageKinds.length; i++) {
        if (state.messageKinds[i].code === code) return state.messageKinds[i].label;
      }
    }
    return code.replace(/-/g, " ");
  }

  function copyText(text, button) {
    var done = function () {
      var original = button.textContent;
      button.textContent = "Copied";
      button.classList.add("copied");
      window.setTimeout(function () {
        button.textContent = original;
        button.classList.remove("copied");
      }, 1500);
    };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done, function () {
        flash("The browser would not let the page copy. Select the message and copy it yourself.", "warn");
      });
      return;
    }
    flash("This browser has no clipboard for a page to use. Select the message and copy it yourself.", "warn");
  }

  /* ---------- roster ---------- */

  function drawRoster() {
    if (!state) return;
    var body = byId("roster-table").querySelector("tbody");
    clear(body);
    state.roster.forEach(function (person) {
      var tr = el("tr");
      if (person.leftOn) tr.className = "gone";
      tr.appendChild(el("td", "mono", person.code));
      tr.appendChild(el("td", null, person.name));
      tr.appendChild(el("td", "mono", person.phone ? "+" + person.phone : "—"));
      tr.appendChild(el("td", null, person.site || "main"));
      tr.appendChild(el("td", "mono", (person.shiftStart || "—") + (person.shiftEnd ? "–" + person.shiftEnd : "")));
      tr.appendChild(el("td", null, weekdayName(person.weeklyOff) +
        (person.secondOff >= 0 ? " + " + weekdayName(person.secondOff) : "")));
      tr.appendChild(el("td", "num", person.dailyWageMinor ? money(person.dailyWageMinor) : "—"));
      tr.appendChild(el("td", "mono", (person.joinedOn || "—") + (person.leftOn ? " to " + person.leftOn : "")));

      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { loadStaff(person); });
      acts.appendChild(edit);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    byId("roster-empty").hidden = state.roster.length > 0;
  }

  function weekdayName(index) {
    return state && state.weekdays[index] ? state.weekdays[index] : String(index);
  }

  function money(minor) {
    var sign = minor < 0 ? "-" : "";
    minor = Math.abs(minor);
    var major = Math.floor(minor / 100);
    var rest = minor % 100;
    return sign + (state ? state.params.currency + " " : "") +
      major.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ",") + "." + (rest < 10 ? "0" : "") + rest;
  }

  function loadStaff(person) {
    byId("s-code").value = person.code;
    byId("s-name").value = person.name;
    byId("s-phone").value = person.phone;
    byId("s-market").value = person.market;
    byId("s-site").value = person.site;
    byId("s-wage").value = person.dailyWageMinor ? (person.dailyWageMinor / 100).toFixed(2) : "";
    byId("s-start").value = person.shiftStart || "";
    byId("s-end").value = person.shiftEnd || "";
    byId("s-off").value = String(person.weeklyOff);
    byId("s-off2").value = String(person.secondOff);
    byId("s-joined").value = person.joinedOn || "";
    byId("s-left").value = person.leftOn || "";
    byId("s-field").checked = person.field;
    byId("s-notes").value = person.notes;
    drawEntitlements(person.entitlements || {});
    flash("Editing " + person.name + ". The short code is what the register points at — change it and you create a new person.", "warn");
  }

  function drawEntitlements(values) {
    var box = byId("s-entitlements");
    clear(box);
    if (!state) return;
    state.leaveTypes.forEach(function (leave) {
      if (leave.code === "unpaid" || leave.code === "other") return;
      var field = el("div", "field");
      var label = el("label", null, leave.label);
      label.htmlFor = "ent-" + leave.code;
      field.appendChild(label);
      var wrap = el("div", "inp has-suf");
      var input = el("input");
      input.type = "number";
      input.id = "ent-" + leave.code;
      input.min = "0";
      input.max = "365";
      input.step = "1";
      input.value = values[leave.code] || "";
      input.setAttribute("data-leave", leave.code);
      wrap.appendChild(input);
      wrap.appendChild(el("span", "suf", "days"));
      field.appendChild(wrap);
      box.appendChild(field);
    });
  }

  byId("staff-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var entitlements = {};
    Array.prototype.slice.call(document.querySelectorAll("[data-leave]")).forEach(function (input) {
      var days = Number(input.value);
      if (days > 0) entitlements[input.getAttribute("data-leave")] = days;
    });
    var wage = byId("s-wage").value.replace(/,/g, "").trim();
    var minor = 0;
    if (wage !== "") {
      if (!/^\d+(\.\d{1,2})?$/.test(wage)) {
        fail(new Error("\"" + wage + "\" is not an amount: use whole paise or centavos, like 610 or 610.50"));
        return;
      }
      var parts = wage.split(".");
      minor = Number(parts[0]) * 100 + Number(((parts[1] || "") + "00").slice(0, 2));
    }
    api("PUT", "api/staff", {
      code: byId("s-code").value,
      name: byId("s-name").value,
      phone: byId("s-phone").value,
      market: byId("s-market").value,
      site: byId("s-site").value,
      field: byId("s-field").checked,
      joinedOn: byId("s-joined").value,
      leftOn: byId("s-left").value,
      shiftStart: byId("s-start").value,
      shiftEnd: byId("s-end").value,
      weeklyOff: Number(byId("s-off").value),
      secondOff: Number(byId("s-off2").value),
      dailyWageMinor: minor,
      entitlements: entitlements,
      notes: byId("s-notes").value
    }).then(function (person) {
      flash(person.name + " is on the roster as " + person.code + ".", "ok");
      byId("staff-form").reset();
      return refresh();
    }).catch(fail);
  });

  byId("staff-form").addEventListener("reset", function () {
    window.setTimeout(function () {
      byId("s-off2").value = "-1";
      drawEntitlements({});
    }, 0);
  });

  /* ---------- the register and settings ---------- */

  function drawLog() {
    return api("GET", "api/ledger" + query({ staff: byId("log-staff").value, limit: byId("log-limit").value }))
      .then(function (payload) {
        var superseded = {};
        payload.superseded.forEach(function (seq) { superseded[seq] = true; });

        var body = byId("log-table").querySelector("tbody");
        clear(body);
        payload.entries.forEach(function (entry) {
          var tr = el("tr");
          if (superseded[entry.seq]) tr.className = "superseded";
          tr.appendChild(el("td", "mono num", entry.seq));
          var what = el("td");
          what.appendChild(el("span", null, entry.kind));
          if (entry.corrects) what.appendChild(el("span", "sub2", "corrects #" + entry.corrects));
          if (entry.leave) what.appendChild(el("span", "sub2", leaveLabel(entry.leave.type) + " " + entry.leave.from + " to " + entry.leave.to));
          if (entry.decision) what.appendChild(el("span", "sub2", entry.decision.status + " of #" + entry.decision.requestSeq));
          tr.appendChild(what);
          tr.appendChild(el("td", null, nameOf(entry.staff)));
          tr.appendChild(el("td", "mono", entry.on));
          tr.appendChild(el("td", "mono", entry.at || "—"));
          var written = el("td", "mono");
          written.appendChild(el("span", null, entry.recordedOn + " " + entry.recordedAt));
          if (entry.recordedOn > entry.on) {
            written.appendChild(el("span", "basis late", daysLate(entry) + " day(s) late"));
          }
          tr.appendChild(written);
          tr.appendChild(el("td", null, sourceLabel(entry.source)));
          var why = el("td", "flags");
          if (entry.reason) why.appendChild(el("div", null, entry.reason));
          if (entry.place) why.appendChild(el("div", null, "at " + entry.place));
          if (entry.photoRef) why.appendChild(el("div", null, "photo: " + entry.photoRef));
          if (entry.text) why.appendChild(el("div", null, entry.text));
          tr.appendChild(why);
          body.appendChild(tr);
        });
        if (payload.entries.length === 0) {
          var tr = el("tr");
          var td = el("td", "empty", "Nothing recorded yet.");
          td.colSpan = 8;
          tr.appendChild(td);
          body.appendChild(tr);
        }
      }).catch(fail);
  }

  function daysLate(entry) {
    return Math.round((Date.parse(entry.recordedOn) - Date.parse(entry.on)) / 86400000);
  }

  function nameOf(code) {
    var person = personFor(code);
    return person ? person.name : code;
  }

  function sourceLabel(code) {
    if (!state) return code;
    for (var i = 0; i < state.sources.length; i++) {
      if (state.sources[i].code === code) return state.sources[i].label;
    }
    return code;
  }

  byId("log-run").addEventListener("click", drawLog);

  function readParams() {
    return {
      market: byId("p-market").value,
      business: byId("p-business").value,
      normalMinutes: Number(byId("p-normal").value),
      weeklyMinutes: Number(byId("p-weekly").value),
      graceMinutes: Number(byId("p-grace").value),
      overtimeBasisPoints: Number(byId("p-ot").value),
      restDayOvertimeBasisPoints: Number(byId("p-rest").value),
      restDayBeyondBasisPoints: Number(byId("p-rest-beyond").value),
      nightBasisPoints: Number(byId("p-night").value),
      nightOnHourRate: byId("p-nighton").value === "hour",
      nightStart: byId("p-nightstart").value,
      nightEnd: byId("p-nightend").value,
      currency: byId("p-currency").value,
      retentionYears: Number(byId("p-retention").value),
      headcount: Number(byId("p-headcount").value)
    };
  }

  function writeParams(params) {
    byId("p-market").value = params.market;
    byId("p-business").value = params.business;
    byId("p-normal").value = params.normalMinutes;
    byId("p-weekly").value = params.weeklyMinutes;
    byId("p-grace").value = params.graceMinutes;
    byId("p-ot").value = params.overtimeBasisPoints;
    byId("p-rest").value = params.restDayOvertimeBasisPoints;
    byId("p-rest-beyond").value = params.restDayBeyondBasisPoints;
    byId("p-night").value = params.nightBasisPoints;
    byId("p-nighton").value = params.nightOnHourRate ? "hour" : "plain";
    byId("p-nightstart").value = params.nightStart;
    byId("p-nightend").value = params.nightEnd;
    byId("p-currency").value = params.currency;
    byId("p-retention").value = params.retentionYears;
    byId("p-headcount").value = params.headcount;
  }

  /* One line and one button per saved figure that is out of date. The figure
     stays as it is until the owner presses the button. */
  function drawOutdated() {
    var box = byId("outdated");
    clear(box);
    state.outOfDate.forEach(function (item) {
      var card = el("div", "flash");
      card.setAttribute("data-level", "warn");
      card.appendChild(el("p", null, item.text));
      var buttons = el("div", "btnrow");
      var button = el("button", "btn ghost", item.action);
      button.type = "button";
      button.addEventListener("click", function () {
        api("POST", "api/params/take", { key: item.key }).then(function (fresh) {
          state = fresh;
          byId("p-rest-beyond").value = state.params.restDayBeyondBasisPoints;
          byId("p-nighton").value = state.params.nightOnHourRate ? "hour" : "plain";
          byId("p-retention").value = state.params.retentionYears;
          clear(byId("sheet-body"));
          flash("Saved. " + item.action + ". Work out any month again to see the new amounts.", "ok");
          return refresh();
        }).catch(fail);
      });
      buttons.appendChild(button);
      card.appendChild(buttons);
      box.appendChild(card);
    });
  }

  byId("params-save").addEventListener("click", function () {
    api("PUT", "api/params", readParams()).then(function (fresh) {
      state = fresh;
      writeParams(state.params);
      flash("Saved.", "ok");
      return refresh();
    }).catch(fail);
  });

  byId("params-reset").addEventListener("click", function () {
    if (!state) return;
    var defaults = state.defaults;
    var keep = { market: byId("p-market").value, business: byId("p-business").value };
    writeParams({
      market: keep.market,
      business: keep.business,
      normalMinutes: defaults.normalMinutes,
      weeklyMinutes: defaults.weeklyMinutes,
      graceMinutes: defaults.graceMinutes,
      overtimeBasisPoints: defaults.overtimeBasisPoints,
      restDayOvertimeBasisPoints: defaults.restDayOvertimeBasisPoints,
      restDayBeyondBasisPoints: defaults.restDayBeyondBasisPoints,
      nightBasisPoints: defaults.nightBasisPoints,
      nightOnHourRate: defaults.nightOnHourRate,
      nightStart: defaults.nightStart,
      nightEnd: defaults.nightEnd,
      currency: defaults.currency,
      retentionYears: defaults.retentionYears,
      headcount: Number(byId("p-headcount").value)
    });
    flash("Back to the defaults for this market. Press save to keep them.", "warn");
  });

  byId("import-run").addEventListener("click", function () {
    var file = byId("import-file").files[0];
    if (!file) {
      flash("Choose a CSV first.", "warn");
      return;
    }
    file.text().then(function (body) {
      return api("POST", "api/roster.csv" + query({ mode: byId("import-mode").value }), body, true);
    }).then(function (report) {
      var box = byId("import-report");
      clear(box);
      box.appendChild(el("p", "flash", report.people + " people on the roster after the " + report.mode + "."));
      if (report.warnings.length) {
        var list = el("ul", "warn-list");
        report.warnings.forEach(function (warning) { list.appendChild(el("li", null, warning)); });
        box.appendChild(list);
      }
      return refresh();
    }).catch(fail);
  });

  /* ---------- wiring ---------- */

  function refresh() {
    return api("GET", "api/state").then(function (fresh) {
      var firstLoad = state === null;
      state = fresh;

      byId("data-file").textContent = shortPath(state.dataFile);
      byId("data-file-full").textContent = state.dataFile;
      byId("data-file-note").textContent =
        "Everything is in one file. Back it up by copying it; move it by pointing -data somewhere else.";

      drawOutdated();

      var bar = byId("chainbar");
      if (state.chain.intact) {
        bar.hidden = true;
      } else {
        bar.textContent = "This register has been changed outside this tool: " + state.chain.problem +
          " Every sheet built from it now says so. Nothing has been undone — the entries are as the file holds them.";
        bar.hidden = false;
      }

      var sites = state.sites.map(function (site) {
        return { code: site, label: site === "" ? "Main premises" : site };
      });
      sites.unshift({ code: ALL_SITES, label: "Everybody" });
      var siteSelect = byId("site");
      var keepSite = siteSelect.value;
      clear(siteSelect);
      sites.forEach(function (site) { siteSelect.appendChild(option(site.code, site.label)); });
      siteSelect.value = keepSite || ALL_SITES;
      if (siteSelect.selectedIndex < 0) siteSelect.selectedIndex = 0;

      var people = staffOptions();
      ["q-staff", "e-staff", "msg-staff", "bal-staff"].forEach(function (id) { fill(byId(id), people); });
      fill(byId("log-staff"), [{ code: "", label: "Everybody" }].concat(people));

      fill(byId("e-kind"), kindItems());
      fill(byId("e-source"), state.sources);
      fill(byId("e-leave-type"), state.leaveTypes);
      fill(byId("e-decision-status"), state.leaveStatuses.map(function (status) {
        return { code: status, label: status };
      }));
      fill(byId("s-market"), state.markets);
      fill(byId("p-market"), state.markets, state.params.market);
      fill(byId("s-off"), state.weekdays.map(function (name, index) {
        return { code: String(index), label: name };
      }), "0");
      fill(byId("s-off2"), [{ code: "-1", label: "None — a six-day week" }].concat(
        state.weekdays.map(function (name, index) { return { code: String(index), label: name }; })), "-1");

      var kinds = [{ code: "", label: "Everything today needs" }].concat(state.messageKinds);
      fill(byId("msg-kind"), kinds, byId("msg-kind").value);

      if (firstLoad) {
        byId("on").value = state.today;
        byId("e-on").value = state.today;
        byId("bal-year").value = state.today.slice(0, 4);
        byId("m-year").value = state.today.slice(0, 4);
        fill(byId("m-month"), MONTHS.map(function (name, index) {
          return { code: String(index + 1), label: name };
        }), String(Number(state.today.slice(5, 7))));
        writeParams(state.params);
        drawEntitlements({});
        kindChanged();
      }

      byId("sil-note").textContent = state.serviceIncentiveLeave.why;
      drawRoster();
      // The decision dropdown is filled here as well as on the leave screen,
      // so picking "answered a leave request" straight away is not a dead end.
      fillDecisionRequests(byId("e-decision-seq").value || undefined);
      return drawDay();
    }).catch(fail);
  }

  function kindItems() {
    return [
      { code: "in", label: "Checked in" },
      { code: "out", label: "Checked out" },
      { code: "leave-request", label: "Asked for leave" },
      { code: "leave-decision", label: "Answered a leave request" },
      { code: "correction", label: "A correction to an earlier entry" },
      { code: "note", label: "A note against a day" }
    ];
  }

  function shortPath(path) {
    var parts = path.split(/[\\/]/);
    return parts[parts.length - 1];
  }

  byId("site").addEventListener("change", function () { drawDay().catch(fail); });
  byId("on").addEventListener("change", function () {
    byId("e-on").value = byId("on").value;
    backdateChanged();
    drawDay().catch(fail);
  });

  refresh();
})();
