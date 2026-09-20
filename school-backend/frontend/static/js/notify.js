// notify.js - shared UI helpers used by every dashboard page.
// They replace browser alert()/confirm() popups with styled feedback: a
// toast message, a reusable modal system (openModal), a confirmation modal
// (confirmAction, built on openModal), and a button loading-state helper
// (setButtonLoading). The styling lives in dashboard.css.
(function () {
  "use strict";

  // ensureToastRegion lazily creates the container that holds toast bubbles.
  function ensureToastRegion() {
    let region = document.getElementById("toastRegion");
    if (!region) {
      region = document.createElement("div");
      region.id = "toastRegion";
      region.className = "toast-region";
      region.setAttribute("aria-live", "polite");
      document.body.appendChild(region);
    }
    return region;
  }

  // showToast shows a small message that fades out on its own.
  // kind is one of "info" (default), "success", or "error".
  window.showToast = function (message, kind) {
    kind = kind || "info";
    const region = ensureToastRegion();
    const toast = document.createElement("div");
    toast.className = "toast toast-" + kind;
    toast.setAttribute("role", "status");
    toast.textContent = message;
    region.appendChild(toast);

    // Remove the toast after a few seconds; animate the fade-out first.
    setTimeout(function () {
      toast.classList.add("toast-hide");
      setTimeout(function () {
        if (toast.parentNode) toast.parentNode.removeChild(toast);
      }, 300);
    }, 4000);
  };

  // setButtonLoading toggles a button between its idle state and a disabled
  // "busy" state with an inline spinner. loadingText replaces the label while
  // busy (e.g. "Saving..." / "Processing..."). The idle label is preserved so
  // restoring the button brings its original text back. usage:
  //   window.setButtonLoading(button, true, "Saving...");
  //   window.setButtonLoading(button, false);
  window.setButtonLoading = function (button, isLoading, loadingText) {
    if (!button) return;
    if (isLoading) {
      if (button.dataset.idleLabel === undefined) {
        button.dataset.idleLabel = button.innerHTML;
      }
      button.disabled = true;
      button.classList.add("is-loading");
      button.setAttribute("aria-busy", "true");
      const spinner = document.createElement("span");
      spinner.className = "btn-spinner";
      spinner.setAttribute("aria-hidden", "true");
      // Keep the spinner and the label side by side.
      button.textContent = "";
      button.appendChild(spinner);
      button.appendChild(document.createTextNode(" " + (loadingText || "Processing...")));
    } else {
      button.disabled = false;
      button.classList.remove("is-loading");
      button.removeAttribute("aria-busy");
      const spinner = button.querySelector(".btn-spinner");
      if (spinner) spinner.remove();
      if (button.dataset.idleLabel !== undefined) {
        button.innerHTML = button.dataset.idleLabel;
        delete button.dataset.idleLabel;
      }
    }
  };

  // Builds the shared modal markup and wires close behaviour. Returns a
  // handle with:
  //   el        - the top-level modal element
  //   card      - the modal card element
  //   body      - the scrollable body element
  //   footer    - the footer element (buttons live here)
  //   close(v)  - close the modal, resolving/ignoring the value
  //   setEsc(v) - enable/disable the Escape-to-close behaviour
  function createModal(options) {
    const size = options.size || "medium"; // small | medium | large
    const title = options.title || "";
    const icon = options.icon || null;
    const headerHTML = options.headerHTML !== undefined ? options.headerHTML : null;
    const bodyHTML = options.bodyHTML || "";
    const footerHTML = options.footerHTML || "";
    const closeOnBackdrop = options.closeOnBackdrop !== false;
    const showCloseButton = options.showCloseButton !== false;

    const modal = document.createElement("div");
    modal.className = "modal";
    modal.setAttribute("role", "dialog");
    modal.setAttribute("aria-modal", "true");
    if (title) modal.setAttribute("aria-label", title);
    modal.innerHTML =
      '<div class="modal-backdrop"></div>' +
      '<div class="modal-card modal-' + size + '">' +
      (showCloseButton
        ? '<button type="button" class="modal-close" aria-label="Close dialog">&times;</button>'
        : "") +
      (headerHTML !== null
        ? headerHTML
        : '<div class="modal-header">' +
          (icon ? '<div class="modal-icon" aria-hidden="true">' + icon + "</div>" : "") +
          "<h3 class='modal-title'>" + title + "</h3>" +
          "</div>") +
      '<div class="modal-body">' + bodyHTML + "</div>" +
      (footerHTML ? '<div class="modal-footer">' + footerHTML + "</div>" : "") +
      "</div>";

    document.body.appendChild(modal);

    const card = modal.querySelector(".modal-card");
    const body = modal.querySelector(".modal-body");
    const footer = modal.querySelector(".modal-footer");
    const closeBtn = modal.querySelector(".modal-close");
    const previouslyFocused =
      document.activeElement && document.activeElement.focus
        ? document.activeElement
        : null;

    // Animate in on the next frame so the CSS transition applies.
    requestAnimationFrame(function () {
      modal.classList.add("modal-open");
    });

    let resolving = false;
    let escEnabled = true;
    function close(value) {
      if (resolving) return;
      resolving = true;
      modal.classList.remove("modal-open");
      if (escEnabled) document.removeEventListener("keydown", onKeydown);
      document.removeEventListener("focusin", onFocusTrap);
      setTimeout(function () {
        if (modal.parentNode) modal.parentNode.removeChild(modal);
      }, 180);
      if (previouslyFocused && previouslyFocused.focus) previouslyFocused.focus();
      if (options.onClose) options.onClose(value);
    }

    function onBackdropClick(event) {
      if (closeOnBackdrop && event.target === modal.querySelector(".modal-backdrop")) {
        close();
      }
    }
    function onKeydown(event) {
      if (event.key === "Escape" && escEnabled) {
        event.preventDefault();
        close();
      }
    }
    function onFocusTrap(event) {
      // Keep Tab focus inside the dialog while it is open.
      if (!modal.contains(event.target)) {
        const focusable = modal.querySelectorAll(
          'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])',
        );
        if (focusable.length) focusable[0].focus();
      }
    }

    modal.addEventListener("click", onBackdropClick);
    document.addEventListener("keydown", onKeydown);
    document.addEventListener("focusin", onFocusTrap);
    if (closeBtn) closeBtn.addEventListener("click", function () { close(); });

    // Move focus into the dialog.
    const firstFocusable = modal.querySelector(
      'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])',
    );
    if (firstFocusable) firstFocusable.focus();

    return {
      el: modal,
      card: card,
      body: body,
      footer: footer,
      close: close,
      setEsc: function (enabled) { escEnabled = enabled; },
    };
  }

  // openModal renders a fully customisable modal. options:
  //   title        - header title text
  //   icon         - optional short icon/emoji shown in the header
  //   size         - "small" | "medium" | "large" (default "medium")
  //   bodyHTML     - HTML for the modal body (forms, details, tables...)
  //   footerHTML   - HTML for the footer (buttons)
  //   showCloseButton, closeOnBackdrop - booleans (default true)
  // Returns the createModal handle so callers can read fields and call
  // setButtonLoading/handle.close. Example:
  //   const modal = window.openModal({ title, size: "large", bodyHTML });
  //   window.setButtonLoading(modal.footer.querySelector("button"), true, "Saving...");
  window.openModal = function (options) {
    return createModal(options);
  };

  // showModal is a promise-based convenience on top of openModal. It runs
  // bodyHTML and footerHTML in a modal and resolves with the clicked button's
  // data-value ("close" if dismissed without choosing). Load the primary
  // button through the returned handle's footer node / setButtonLoading.
  // usage:
  //   const choice = await window.showModal({
  //     title: "Student details",
  //     size: "medium",
  //     bodyHTML: "<p>...</p>",
  //     footerHTML:
  //       '<button type="button" class="small-btn secondary" data-value="cancel">Close</button>' +
  //       '<button type="button" class="login-btn" data-value="ok">Proceed</button>',
  //   });
  //   if (choice !== "ok") return;
  window.showModal = function (options) {
    options = options || {};
    return new Promise(function (resolve) {
      let settled = false;
      const modal = createModal({
        size: options.size,
        title: options.title,
        icon: options.icon,
        headerHTML: options.headerHTML,
        bodyHTML: options.bodyHTML,
        footerHTML: options.footerHTML,
        showCloseButton: options.showCloseButton,
        closeOnBackdrop: options.closeOnBackdrop,
        onClose: function (value) {
          if (!settled) {
            settled = true;
            resolve(value || "close");
          }
        },
      });
      if (modal.footer) {
        modal.footer.querySelectorAll("button[data-value]").forEach(function (btn) {
          btn.addEventListener("click", function () {
            const value = btn.getAttribute("data-value");
            // The click handler must NOT set `settled` itself. `settled` means
            // "this promise has already been resolved", and onClose is the only
            // place that resolves it: setting the flag here made onClose's
            // `if (!settled)` test fail, so the promise never settled at all and
            // every `await window.showModal(...)` hung forever. close() already
            // guarantees onClose runs at most once, via its own `resolving` flag.
            modal.close(value);
          });
        });
      }
    });
  };

  // confirmAction asks the user to approve a (usually destructive) action.
  // It returns a Promise that resolves to true when the user clicks the
  // confirm button and false when they cancel (close/X/backdrop/Escape).
  // usage:
  //   const yes = await window.confirmAction({ title, message, confirmText });
  //   if (!yes) return;
  window.confirmAction = function (options) {
    options = options || {};
    const title = options.title || "Please confirm";
    const message = options.message || "Are you sure you want to continue?";
    const confirmText = options.confirmText || "Confirm";
    const danger = options.danger;
    const icon = options.icon || (danger ? "!" : "?");

    return new Promise(function (resolve) {
      let settled = false;
      const modal = createModal({
        size: "small",
        title: title,
        icon: icon,
        bodyHTML: '<p class="confirm-message">' + message + "</p>",
        footerHTML:
          '<button type="button" class="small-btn secondary" data-value="cancel">Cancel</button>' +
          '<button type="button" class="login-btn' + (danger ? " danger" : "") + '" data-value="ok">' +
          confirmText +
          "</button>",
        onClose: function (value) {
          if (!settled) {
            settled = true;
            resolve(value === "ok");
          }
        },
      });
      modal.footer.querySelectorAll("button[data-value]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          // As in showModal above: onClose is the single resolver, so the
          // handler only closes the modal. Setting `settled` here is what made
          // every confirm-gated action -- every Delete button in the dashboard
          // -- silently do nothing: the promise never resolved, the `await`
          // never returned, and the fetch that follows it never ran.
          modal.close(btn.getAttribute("data-value"));
        });
      });
    });
  };

  // ---------------------------------------------------------------------
  // Result sheet printing
  // ---------------------------------------------------------------------
  // Printing a dashboard page prints the dashboard. A result must instead
  // print as the school's own result sheet, so buildResultSheet renders that
  // sheet and printResultSheet puts it on paper. The paper styling lives in
  // print.css, keyed to the .report-* classes produced here.

  // The school's own details, kept in one place so every printed sheet
  // carries the same letterhead.
  const SCHOOL = {
    name: "Richsteve Academy Nur/Pri & Comprehensive College",
    address: "Utonkon, Ado L.G.A, Benue State",
    motto: "Enhancing Human Dignity",
    logo: "/static/assets/img/Rcculogo.png",
  };

  const DEFAULT_AVATAR = "/static/assets/img/default-avatar.svg";

  function esc(value) {
    if (value === null || value === undefined) return "";
    return String(value)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }
  window.escapeHTML = esc;

  function num(value) {
    const parsed = Number(value);
    if (!isFinite(parsed)) return "0";
    // Whole numbers print as "72", halves as "72.5" -- never "72.00".
    return String(Math.round(parsed * 100) / 100);
  }

  function ordinal(position) {
    const n = Number(position);
    if (!n || n < 1) return "";
    const rem100 = n % 100;
    if (rem100 >= 11 && rem100 <= 13) return n + "th";
    const suffix = { 1: "st", 2: "nd", 3: "rd" }[n % 10] || "th";
    return n + suffix;
  }
  window.ordinalPosition = ordinal;

  // buildResultSheet returns the HTML for one term's result sheet.
  // data:
  //   studentName, regNumber, className, session, term, avatar
  //   rows      - [{ subject, ca_score, exam_score, total_score, grade, remark }]
  //   position  - class position for the term (optional)
  //   teacher   - class teacher name (optional; left blank when unknown)
  //   note      - optional line printed above the signatures
  window.buildResultSheet = function (data) {
    data = data || {};
    const rows = data.rows || [];
    const obtained = rows.reduce(function (sum, r) {
      return sum + Number(r.total_score || 0);
    }, 0);
    const obtainable = rows.length * 100;
    const average = rows.length ? obtained / rows.length : 0;

    const rowsHTML = rows.length
      ? rows
          .map(function (r) {
            return (
              "<tr>" +
              "<td>" + esc(r.subject) + "</td>" +
              "<td>" + num(r.ca_score) + "</td>" +
              "<td>" + num(r.exam_score) + "</td>" +
              "<td><strong>" + num(r.total_score) + "</strong></td>" +
              "<td>" + esc(r.grade) + "</td>" +
              "<td>" + esc(r.remark) + "</td>" +
              "</tr>"
            );
          })
          .join("")
      : '<tr><td colspan="6">No published results for this term.</td></tr>';

    const positionText = ordinal(data.position);

    return (
      '<div class="report-sheet" id="reportSheet">' +
      // Letterhead
      '<div class="report-school">' +
      '<div class="report-school-main">' +
      '<img class="report-school-logo" src="' + esc(SCHOOL.logo) + '" alt="" />' +
      "<div>" +
      '<div class="report-school-name">' + esc(SCHOOL.name) + "</div>" +
      '<div class="report-school-sub">' + esc(SCHOOL.address) + "</div>" +
      "</div>" +
      "</div>" +
      '<div class="report-school-motto">' + esc(SCHOOL.motto) + "</div>" +
      "</div>" +
      "<h2>Student Terminal Result Sheet</h2>" +
      // Identity block with passport
      '<div class="report-student">' +
      "<div>" +
      '<div class="report-student-name">' + esc(data.studentName || "-") + "</div>" +
      '<dl class="report-student-meta">' +
      "<dt>Registration No</dt><dd>" + esc(data.regNumber || "-") + "</dd>" +
      "<dt>Class</dt><dd>" + esc(data.className || "-") + "</dd>" +
      "<dt>Session</dt><dd>" + esc(data.session || "-") + "</dd>" +
      "<dt>Term</dt><dd>" + esc(data.term || "-") + "</dd>" +
      "</dl>" +
      "</div>" +
      '<div class="report-photo">' +
      '<img src="' + esc(data.avatar || DEFAULT_AVATAR) + '" alt="Student passport" ' +
      "onerror=\"this.onerror=null;this.src='" + DEFAULT_AVATAR + "';\" />" +
      "</div>" +
      "</div>" +
      // Scores
      '<table class="data-table">' +
      "<thead><tr>" +
      "<th>Subject</th><th>CA (30)</th><th>Exam (70)</th><th>Total (100)</th><th>Grade</th><th>Remark</th>" +
      "</tr></thead>" +
      "<tbody>" + rowsHTML + "</tbody>" +
      "</table>" +
      // Summary
      '<div class="report-summary">' +
      '<div class="report-summary-box">Subjects offered<strong>' + rows.length + "</strong></div>" +
      '<div class="report-summary-box">Total score<strong>' +
      num(obtained) + " / " + obtainable + "</strong></div>" +
      '<div class="report-summary-box">Average<strong>' + average.toFixed(1) + "%</strong></div>" +
      '<div class="report-summary-box">Position in class<strong>' +
      (positionText || "&mdash;") + "</strong></div>" +
      "</div>" +
      (data.note ? '<p class="report-note">' + esc(data.note) + "</p>" : "") +
      // Signatures
      '<div class="report-footer">' +
      '<div class="report-signature">' +
      '<div class="report-signature-line">Class Teacher' +
      (data.teacher ? " &mdash; " + esc(data.teacher) : "") +
      "</div></div>" +
      '<div class="report-signature">' +
      '<div class="report-signature-line">Principal</div></div>' +
      "</div>" +
      '<div class="report-footer-note">' +
      "Grading: A 75&ndash;100 (Excellent) &middot; B 65&ndash;74 (Very Good) &middot; " +
      "C 55&ndash;64 (Good) &middot; D 40&ndash;54 (Pass) &middot; E below 40 (Fail). " +
      "Issued by " + esc(SCHOOL.name) + " on " +
      esc(new Date().toLocaleDateString()) +
      ". This result is invalid without the school stamp." +
      "</div>" +
      "</div>"
    );
  };

  // printResultSheet renders the sheet, prints it, and takes it back out of
  // the page. The sheet is attached directly to <body> and body.printing
  // removes every sibling from the printed layout, so the output is the
  // result sheet alone -- no dashboard, no trailing blank pages.
  window.printResultSheet = function (data) {
    const holder = document.createElement("div");
    holder.className = "report-sheet-host";
    holder.innerHTML = window.buildResultSheet(data);
    const sheet = holder.firstChild;
    document.body.appendChild(sheet);
    document.body.classList.add("printing");

    function cleanup() {
      document.body.classList.remove("printing");
      if (sheet.parentNode) sheet.parentNode.removeChild(sheet);
      window.removeEventListener("afterprint", cleanup);
    }
    window.addEventListener("afterprint", cleanup);

    // Give the browser a frame to lay the sheet out (and the logo/passport a
    // chance to come from cache) before opening the print dialog.
    requestAnimationFrame(function () {
      setTimeout(function () {
        window.print();
        // Safari/older browsers may not fire afterprint; clean up anyway.
        setTimeout(cleanup, 1000);
      }, 60);
    });
  };
})();