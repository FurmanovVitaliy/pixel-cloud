// Live blocks: a block marked data-live that polls skips its request while the tab is
// hidden or while the owner types in a field inside it, and keeps what it shows when the answer is
// a failure (the block's data-failed). After an action the live blocks refresh at once, so the
// changed row shows without waiting for the next poll. A log that follows stays scrolled to its
// newest line.
//
// Filters sit outside the block that refreshes, and are applied again after each swap. A POST
// paints the top bar and the row until the answer arrives.
//
// A question before an action (hx-confirm) is the panel's own dialog, not the browser's, and the
// live blocks wait while it is open: the form it answers for stays in the page. What an action
// says lands in the corner: a success fades by itself, a failure stays until closed.

// Open account groups survive the live refresh. A filter opens only the groups that match,
// without remembering that as the owner's choice; a group the owner closes or opens under the
// filter stays so through the refreshes, until the filter changes.
var openGroups = {};
var filteredGroups = {};
var restoringFolds = false;

document.addEventListener("toggle", function (e) {
  var fold = e.target;
  if (restoringFolds || !fold.classList || !fold.classList.contains("fold")) return;

  var key = fold.getAttribute("data-group");
  if (!key) return;

  if (fold.closest("[data-filtering]")) {
    filteredGroups[key] = fold.open;
    return;
  }

  if (fold.open) openGroups[key] = true;
  else delete openGroups[key];
}, true);

function restoreFolds(scope, filtering) {
  var folds = scope.querySelectorAll(".fold");
  restoringFolds = true;
  scope.toggleAttribute("data-filtering", filtering);

  for (var i = 0; i < folds.length; i++) {
    var fold = folds[i];
    var visible = fold.querySelectorAll("tr[data-state]:not([hidden])").length;

    var key = fold.getAttribute("data-group");

    if (filtering) fold.open = key in filteredGroups ? filteredGroups[key] && visible > 0 : visible > 0;
    else fold.open = openGroups[key] === true;
  }

  restoringFolds = false;
}

function filterRoot(bar) {
  var sel = bar.getAttribute("data-filter");
  return sel ? document.querySelector(sel) : null;
}

function applyFilter(bar) {
  var scope = filterRoot(bar);
  if (!scope) return;

  var field = bar.querySelector("[data-find]");
  var q = field ? field.value.trim().toLowerCase() : "";
  var pick = bar.getAttribute("data-on") || "";
  var rows = scope.querySelectorAll("tr[data-state]");
  var shown = 0;

  for (var i = 0; i < rows.length; i++) {
    var tr = rows[i];
    var text = (tr.getAttribute("data-q") || "").toLowerCase();
    var ok = !q || text.indexOf(q) !== -1;

    if (pick === "trusted") ok = ok && tr.getAttribute("data-trusted") === "1";
    else if (pick === "admin" || pick === "user") ok = ok && tr.getAttribute("data-role") === pick;
    else if (pick) ok = ok && tr.getAttribute("data-state") === pick;

    tr.hidden = !ok;
    if (ok) shown++;
  }

  var sections = scope.querySelectorAll("[data-section]");
  for (var s = 0; s < sections.length; s++) {
    sections[s].hidden = sections[s].querySelectorAll("tr[data-state]:not([hidden])").length === 0;
  }

  var empty = scope.querySelector("[data-filter-empty]");
  if (empty) empty.hidden = !(rows.length && shown === 0);

  var count = bar.querySelector("[data-shown]");
  if (count) count.textContent = q || pick ? shown + " of " + rows.length : "";

  var filtering = !!(q || pick);
  if (bar.getAttribute("data-applied") !== q + "|" + pick) {
    bar.setAttribute("data-applied", q + "|" + pick);
    filteredGroups = {};
  }

  restoreFolds(scope, filtering);
}

function applyFilters() {
  var bars = document.querySelectorAll("[data-filter]");
  for (var i = 0; i < bars.length; i++) applyFilter(bars[i]);
}

document.addEventListener("input", function (e) {
  var bar = e.target.closest && e.target.closest("[data-filter]");
  if (bar && e.target.hasAttribute("data-find")) applyFilter(bar);
});

document.addEventListener("click", function (e) {
  var btn = e.target.closest && e.target.closest("[data-pick]");
  if (!btn) return;

  var bar = btn.closest("[data-filter]");
  if (!bar) return;

  bar.setAttribute("data-on", btn.getAttribute("data-pick") || "");

  var chips = bar.querySelectorAll("[data-pick]");
  for (var i = 0; i < chips.length; i++) {
    chips[i].setAttribute("aria-pressed", chips[i] === btn ? "true" : "false");
  }

  applyFilter(bar);
});

document.addEventListener("keydown", function (e) {
  var typing = e.target && e.target.matches && e.target.matches("input, textarea, select");

  if (e.key === "/" && !e.metaKey && !e.ctrlKey && !e.altKey && !typing) {
    var field = document.querySelector("[data-find]");
    if (!field) return;

    e.preventDefault();
    field.focus();
    field.select();
    return;
  }

  if (e.key === "Escape" && e.target && e.target.matches && e.target.matches("[data-find]") && e.target.value) {
    e.target.value = "";
    var bar = e.target.closest("[data-filter]");
    if (bar) applyFilter(bar);
  }
});

document.addEventListener("htmx:beforeRequest", function (e) {
  var elt = e.detail.elt;

  if (elt.hasAttribute && elt.hasAttribute("data-live")) {
    var active = document.activeElement;
    var typing = active && elt.contains(active) && active.matches("input, select, textarea");
    var asking = document.getElementById("confirm");
    if (document.hidden || typing || (asking && asking.open)) {
      e.preventDefault();
      return;
    }
  }

  if (!e.detail.requestConfig || e.detail.requestConfig.verb !== "post") return;

  document.body.classList.add("acting");

  if (elt.matches && elt.matches("form")) {
    var btn = elt.querySelector("button");
    if (btn) btn.disabled = true;

    var tr = elt.closest("tr");
    if (tr) tr.classList.add("pending");
  }
});

document.addEventListener("htmx:afterRequest", function (e) {
  if (!e.detail.requestConfig || e.detail.requestConfig.verb !== "post") return;

  document.body.classList.remove("acting");

  var stuck = document.querySelectorAll("form button:disabled");
  for (var i = 0; i < stuck.length; i++) stuck[i].disabled = false;

  var rows = document.querySelectorAll("tr.pending");
  for (var j = 0; j < rows.length; j++) rows[j].classList.remove("pending");

  if (e.detail.successful) htmx.trigger(document.body, "panel:changed");
});

document.addEventListener("htmx:beforeSwap", function (e) {
  var elt = e.detail.elt;
  if (!elt.hasAttribute || !elt.hasAttribute("data-live")) return;

  var failed = e.detail.isError;
  if (!failed && elt.id && !elt.hasAttribute("data-failed")) {
    var doc = new DOMParser().parseFromString(e.detail.serverResponse, "text/html");
    var next = doc.getElementById(elt.id);
    failed = next !== null && next.hasAttribute("data-failed");
  }

  if (failed) {
    e.detail.shouldSwap = false;
    elt.classList.add("stale");
    elt.title = "Not refreshed: the last answer was a failure";
  }
});

document.addEventListener("htmx:afterSettle", function (e) {
  applyFilters();

  var log = document.getElementById("log");
  if (log && e.detail.pathInfo && e.detail.pathInfo.requestPath.indexOf("/logs/lines") === 0) {
    log.scrollTop = log.scrollHeight;
  }
});

function paintNavEnds(nav) {
  var max = nav.scrollWidth - nav.clientWidth;
  var nr = nav.getBoundingClientRect();
  var fadeLeft = 0;
  var fadeRight = 0;
  var links = nav.querySelectorAll("a");
  for (var i = 0; i < links.length; i++) {
    var r = links[i].getBoundingClientRect();
    if (r.left < nr.left - 1 && r.right > nr.left + 1) fadeLeft = Math.min(48, r.right - nr.left);
    if (r.right > nr.right + 1 && r.left < nr.right - 1) fadeRight = Math.min(48, nr.right - r.left);
  }
  var current = nav.querySelector('[aria-current="page"]');
  if (current) {
    var cr = current.getBoundingClientRect();
    // Keep the fade off the current tab. A neighbour that only peeks is dissolved.
    if (fadeLeft) {
      var roomL = cr.left - nr.left - 6;
      fadeLeft = roomL < 8 ? 0 : Math.min(fadeLeft, roomL);
    }
    if (fadeRight) {
      var roomR = nr.right - cr.right - 6;
      fadeRight = roomR < 8 ? 0 : Math.min(fadeRight, roomR);
    }
  }
  nav.classList.toggle("more-left", fadeLeft > 0);
  nav.classList.toggle("more-right", fadeRight > 0);
  nav.style.setProperty("--nav-fade-left", fadeLeft + "px");
  nav.style.setProperty("--nav-fade-right", fadeRight + "px");
}

function showCurrentNav() {
  var current = document.querySelector('.side nav a[aria-current="page"]');
  var nav = current && current.parentElement;
  if (!nav) return;
  var max = nav.scrollWidth - nav.clientWidth;
  if (max > 1) {
    // Start the strip on a tab boundary so a neighbour is not sliced against the
    // wordmark. offsetLeft is relative to the positioned side bar, not the nav.
    var nr = nav.getBoundingClientRect();
    var links = nav.querySelectorAll("a");
    var client = nav.clientWidth;
    var best = null;
    var curStart = 0;
    var curEnd = 0;
    var starts = [];
    for (var i = 0; i < links.length; i++) {
      var r = links[i].getBoundingClientRect();
      var start = r.left - nr.left + nav.scrollLeft;
      starts.push(start);
      if (links[i] === current) {
        curStart = start;
        curEnd = start + r.width;
      }
    }
    for (var j = 0; j < starts.length; j++) {
      var s = starts[j];
      if (s > max + 1 || s > curStart + 1) continue;
      if (curEnd > s + client + 1) continue;
      if (best === null || s < best) best = s;
    }
    nav.scrollLeft = best === null ? Math.min(Math.max(0, curStart), max) : best;
  }
  paintNavEnds(nav);
}

document.addEventListener("DOMContentLoaded", function () {
  applyFilters();
  showCurrentNav();
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(showCurrentNav);
  var nav = document.querySelector(".side nav");
  if (nav) nav.addEventListener("scroll", function () { paintNavEnds(nav); }, { passive: true });
  window.addEventListener("resize", showCurrentNav);

  var log = document.getElementById("log");
  if (log) log.scrollTop = log.scrollHeight;
});


document.addEventListener("htmx:confirm", function (e) {
  var question = e.detail.question;
  var dialog = document.getElementById("confirm");
  if (!question || !dialog || !dialog.showModal) return;

  e.preventDefault();

  var elt = e.detail.elt;
  var source = elt.matches("button") ? elt : elt.querySelector("button");
  var ok = dialog.querySelector("[data-confirm-ok]");

  dialog.querySelector("#confirm-text").textContent = question;
  ok.textContent = source ? source.textContent.trim() : "Confirm";
  ok.classList.toggle("danger", !!(source && source.classList.contains("danger")));

  dialog.returnValue = "";
  dialog.addEventListener("close", function answered() {
    dialog.removeEventListener("close", answered);
    if (dialog.returnValue === "ok") e.detail.issueRequest(true);
  });
  dialog.showModal();
});

// A click on the backdrop, outside the dialog's box, is a cancel.
document.addEventListener("click", function (e) {
  var dialog = document.getElementById("confirm");
  if (!dialog || !dialog.open || e.target !== dialog) return;

  var box = dialog.getBoundingClientRect();
  var inside = e.clientX >= box.left && e.clientX <= box.right && e.clientY >= box.top && e.clientY <= box.bottom;
  if (!inside) dialog.close("cancel");
});

var toastLife = 5000;

function dismiss(toast) {
  if (!toast.parentNode) return;
  toast.classList.add("leaving");
  setTimeout(function () { toast.remove(); }, 200);
}

// A note worth keeping — a code to copy, a link, a form to try again — is never faded.
function keeps(note) {
  return !note.classList.contains("ok") || note.querySelector("form, a, .fingerprint, pre") !== null;
}

function toast(note) {
  var stack = document.getElementById("toasts");
  if (!stack) return;

  note.classList.add("toast");

  var close = document.createElement("button");
  close.type = "button";
  close.className = "toast-close";
  close.setAttribute("aria-label", "Close");
  close.textContent = "×";
  close.addEventListener("click", function () { dismiss(note); });
  note.appendChild(close);

  stack.appendChild(note);

  if (!keeps(note)) {
    var timer = setTimeout(function () { dismiss(note); }, toastLife);
    note.addEventListener("mouseenter", function () { clearTimeout(timer); });
    note.addEventListener("mouseleave", function () { timer = setTimeout(function () { dismiss(note); }, toastLife / 2); });
  }
}

document.addEventListener("htmx:afterSettle", function (e) {
  var result = e.detail.target;
  if (!result || result.id !== "result" || result.classList.contains("result")) return;

  var notes = result.querySelectorAll(":scope > .note");
  for (var i = 0; i < notes.length; i++) toast(notes[i]);
});

document.addEventListener("keydown", function (e) {
  if (!(e.ctrlKey || e.metaKey) || e.key !== "s" || !e.target.matches || !e.target.matches("[data-config]")) return;

  e.preventDefault();
  var save = document.querySelector("[data-save]");
  if (save) save.click();
});
// The configuration editor colours what is typed: under the textarea, whose text is
// transparent, lies a copy of the same text in colour, and a column of line numbers; the three
// scroll together. Keys, strings, numbers and words such as true, comments, ${VARIABLES} and the
// hidden secrets' marks each have a colour. It reads lines only, as a highlighter, not a parser.
var valueToken = /('[^']*'|"[^"]*"|‹hidden:\d+›|\$\{[^}]*\}|\{\$[^}]*\}|\s#.*$|\b(?:true|false|null|yes|no|on|off)\b|-?\b\d[\d.]*(?:[a-z]+)?\b|[{}])/g;

function escapeHTML(text) {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

function span(cls, text) {
  return '<span class="' + cls + '">' + escapeHTML(text) + "</span>";
}

function tokenClass(t) {
  if (t.indexOf("‹hidden:") === 0) return "t-hidden";
  if (t[0] === "'" || t[0] === '"') return "t-str";
  if (t[0] === "$" || t.indexOf("{$") === 0) return "t-var";
  if (/^\s*#/.test(t)) return "t-com";
  if (t === "{" || t === "}") return "t-punct";
  if (/^-?\d/.test(t)) return "t-num";
  return "t-word";
}

function colourValue(text) {
  var out = "";
  var last = 0;

  text.replace(valueToken, function (t, _g, at) {
    out += escapeHTML(text.slice(last, at));
    var cls = tokenClass(t);
    if (/^\s#/.test(t)) out += escapeHTML(t[0]) + span("t-com", t.slice(1));
    else if (cls === "t-str") out += '<span class="t-str">' + escapeHTML(t).replace(/‹hidden:\d+›/g, '<span class="t-hidden">$&</span>') + "</span>";
    else out += span(cls, t);
    last = at + t.length;
    return t;
  });

  return out + escapeHTML(text.slice(last));
}

function colourLine(line, lang) {
  if (/^\s*#/.test(line)) return span("t-com", line);

  var m = lang === "yaml" ? /^(\s*)(- )?([\w.-]+)(:)(\s.*|$)/.exec(line) : /^(\s*)()([\w.-]+)(\s*=\s*|\s+)(.*)$/.exec(line);
  if (m) {
    return escapeHTML(m[1]) + (m[2] ? span("t-punct", m[2]) : "") + span("t-key", m[3]) +
      span("t-punct", m[4]) + colourValue(m[5]);
  }

  var dash = /^(\s*)(- )(.*)$/.exec(line);
  if (dash) return escapeHTML(dash[1]) + span("t-punct", dash[2]) + colourValue(dash[3]);

  return colourValue(line);
}

function paintCode(box) {
  var area = box.querySelector("textarea");
  var lines = area.value.split("\n");
  var lang = box.getAttribute("data-lang") || "conf";

  box.querySelector(".code-hl").innerHTML = lines.map(function (l) { return colourLine(l, lang); }).join("\n") + "\n ";

  var numbers = "";
  for (var i = 1; i <= lines.length; i++) numbers += i + "\n";
  box.querySelector(".code-nums").textContent = numbers;
}

function syncCode(box) {
  var area = box.querySelector("textarea");
  var hl = box.querySelector(".code-hl");
  hl.scrollTop = area.scrollTop;
  hl.scrollLeft = area.scrollLeft;
  box.querySelector(".code-nums").scrollTop = area.scrollTop;
}

function initCode() {
  var boxes = document.querySelectorAll(".code:not([data-ready])");

  for (var i = 0; i < boxes.length; i++) {
    var box = boxes[i];
    box.setAttribute("data-ready", "");

    var nums = document.createElement("pre");
    nums.className = "code-nums";
    nums.setAttribute("aria-hidden", "true");

    var hl = document.createElement("pre");
    hl.className = "code-hl";
    hl.setAttribute("aria-hidden", "true");

    box.insertBefore(hl, box.firstChild);
    box.insertBefore(nums, box.firstChild);

    (function (b) {
      var area = b.querySelector("textarea");
      area.addEventListener("input", function () { paintCode(b); syncCode(b); });
      area.addEventListener("scroll", function () { syncCode(b); });
    })(box);

    paintCode(box);
  }
}

document.addEventListener("DOMContentLoaded", initCode);
document.addEventListener("htmx:afterSettle", initCode);

// Tab indents by two spaces instead of leaving the field.
document.addEventListener("keydown", function (e) {
  if (e.key !== "Tab" || e.shiftKey || e.ctrlKey || e.altKey || e.metaKey || !e.target.matches || !e.target.matches("[data-config]")) return;

  e.preventDefault();
  e.target.setRangeText("  ", e.target.selectionStart, e.target.selectionEnd, "end");
  e.target.dispatchEvent(new Event("input"));
});
