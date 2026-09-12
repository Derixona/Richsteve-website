// notify.js - shared, small UI helpers used by every dashboard page.
// They replace the old browser alert()/confirm() popups with friendly,
// styled feedback (a toast message) and a proper confirmation modal. The
// styling lives in dashboard.css (.toast-*, .confirm-modal).
(function () {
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

  // confirmAction asks the user to approve a (usually destructive) action.
  // It returns a Promise that resolves to true when the user clicks
  // "Confirm" and false when they cancel. Usage:
  //   const yes = await window.confirmAction({ title, message, confirmText });
  //   if (!yes) return;
  window.confirmAction = function (options) {
    options = options || {};
    const title = options.title || "Please confirm";
    const message = options.message || "Are you sure you want to continue?";
    const confirmText = options.confirmText || "Confirm";

    return new Promise(function (resolve) {
      const modal = document.createElement("div");
      modal.className = "confirm-modal";
      modal.setAttribute("role", "dialog");
      modal.setAttribute("aria-modal", "true");
      modal.innerHTML =
        '<div class="confirm-backdrop"></div>' +
        '<div class="confirm-card">' +
        '<div class="confirm-icon">!</div>' +
        '<h3 class="confirm-title"></h3>' +
        '<p class="confirm-message"></p>' +
        '<div class="form-actions">' +
        '<button type="button" class="small-btn secondary" data-confirm-cancel>Cancel</button>' +
        '<button type="button" class="login-btn" data-confirm-ok></button>' +
        "</div>" +
        "</div>";
      document.body.appendChild(modal);

      modal.querySelector(".confirm-title").textContent = title;
      modal.querySelector(".confirm-message").textContent = message;
      const okButton = modal.querySelector("[data-confirm-ok]");
      okButton.textContent = confirmText;
      if (options.danger) okButton.classList.add("danger");

      function finish(choice) {
        okButton.removeEventListener("click", onOk);
        modal
          .querySelector("[data-confirm-cancel]")
          .removeEventListener("click", onCancel);
        modal.remove();
        resolve(choice);
      }
      function onOk() {
        finish(true);
      }
      function onCancel() {
        finish(false);
      }
      okButton.addEventListener("click", onOk);
      modal
        .querySelector("[data-confirm-cancel]")
        .addEventListener("click", onCancel);
    });
  };
})();