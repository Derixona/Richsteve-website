/*
 * The public student application form.
 *
 * ONE SUBMISSION PATH FOR TWO PAGES. This script drives the application form
 * wherever it is rendered -- the whole of /register, and the application panel
 * in the home page's hero. Both pages carry the same fields (see
 * templates/public/partials/register-fields.html) and both post to /register,
 * so the code that submits them must be the same code, or the two copies will
 * disagree about validation, about what a missing photo means, or about what
 * the applicant is told afterwards.
 *
 * It was an inline <script> in register.html until the form gained a second
 * home; moving it here is what stopped the hero panel needing its own copy.
 *
 * What the endpoint expects (see handlers.StudentRegistrationHandler.
 * PublicRegisterStudent): multipart/form-data carrying ONLY the named fields
 * below. It ignores everything else, derives the academic session itself from
 * the database, and always creates the account as 'pending'. The browser is
 * not trusted for any of that, and neither is this file.
 */
(function () {
  "use strict";

  const form = document.getElementById("registerForm");
  const errorBox = document.getElementById("registerError");
  const successBox = document.getElementById("registerSuccess");
  const submitButton = document.getElementById("registerButton");

  // Absent on any page that does not render the form (a closed registration
  // window renders no fields at all, on purpose -- see register.html).
  if (!form || !submitButton || !errorBox || !successBox) {
    return;
  }

  function showError(message) {
    errorBox.textContent = message;
    errorBox.style.display = "block";
    successBox.style.display = "none";
  }

  // Local preview of the chosen photograph. The object URL is revoked when
  // it is replaced or cleared, because the browser holds the blob alive
  // until it is released.
  const avatarInput = document.getElementById("avatar");
  const previewWrap = document.getElementById("avatarPreviewWrap");
  const previewImage = document.getElementById("avatarPreview");
  const avatarClear = document.getElementById("avatarClear");
  let previewURL = "";

  function clearPreview() {
    if (previewURL) {
      URL.revokeObjectURL(previewURL);
      previewURL = "";
    }
    if (previewImage) previewImage.removeAttribute("src");
    if (previewWrap) previewWrap.hidden = true;
    if (avatarInput) avatarInput.value = "";
  }

  if (avatarInput && previewWrap && previewImage) {
    avatarInput.addEventListener("change", function () {
      const file = avatarInput.files[0];
      if (!file) {
        clearPreview();
        return;
      }
      if (previewURL) URL.revokeObjectURL(previewURL);
      previewURL = URL.createObjectURL(file);
      previewImage.src = previewURL;
      previewWrap.hidden = false;
    });
  }

  if (avatarClear) {
    avatarClear.addEventListener("click", clearPreview);
  }

  form.addEventListener("submit", async function (event) {
    event.preventDefault();
    errorBox.style.display = "none";
    successBox.style.display = "none";

    const payload = new FormData();
    payload.append(
      "full_name",
      document.getElementById("full_name").value.trim(),
    );
    payload.append("email", document.getElementById("email").value.trim());
    payload.append(
      "phone_number",
      document.getElementById("phone_number").value.trim(),
    );
    payload.append("class", document.getElementById("class").value);
    payload.append("gender", document.getElementById("gender").value);
    payload.append(
      "date_of_birth",
      document.getElementById("date_of_birth").value,
    );

    // The payload is built field by field rather than from the form, so
    // this has to be appended explicitly. Only a TICKED box is sent: an
    // unticked one leaves the field out entirely, and the endpoint reads a
    // missing field as a refusal. The box also carries name="sms_consent",
    // so the same form still works if JavaScript is ever bypassed.
    const smsConsent = document.getElementById("sms_consent");
    if (smsConsent && smsConsent.checked) {
      payload.append("sms_consent", "true");
    }

    const photo = document.getElementById("avatar").files[0];
    if (photo) {
      // The accept attribute is only a hint: a user can switch the picker
      // to "All files", and a phone can hand over a format the picker
      // claims to exclude. The server rejects anything that is not
      // JPG/PNG/GIF, and because the photo is optional it does so
      // silently -- so catch it here, where it can still be explained,
      // rather than letting the application succeed with no picture.
      if (!/\.(jpe?g|png|gif)$/i.test(photo.name)) {
        showError(
          "Please attach your photograph as a JPG, PNG or GIF file. " +
            "Other formats are not accepted.",
        );
        return;
      }
      if (photo.size > 5 * 1024 * 1024) {
        showError("Your photograph must be 5 MB or smaller.");
        return;
      }
      payload.append("avatar", photo);
    }

    submitButton.disabled = true;
    submitButton.classList.add("is-loading");
    submitButton.innerHTML =
      '<span class="btn-spinner" aria-hidden="true"></span> Submitting...';
    submitButton.setAttribute("aria-busy", "true");

    try {
      const response = await fetch("/register", {
        method: "POST",
        body: payload,
      });
      const responseText = await response.text();
      let data = {};
      try {
        data = responseText ? JSON.parse(responseText) : {};
      } catch (parseError) {
        data = {};
      }

      if (!response.ok) {
        throw new Error(
          data.error ||
            responseText ||
            "We could not submit your registration. Please try again.",
        );
      }

      // Built with textContent rather than innerHTML, so the registration
      // number is inserted as text. The number is server-generated today
      // and so not attacker-controlled, but an innerHTML sink fed from a
      // response body is exactly the shape that becomes an XSS the moment
      // anything upstream starts echoing a field back.
      form.reset();
      clearPreview();
      successBox.textContent = "";
      successBox.append("Thank you. Your application was received.");
      successBox.append(document.createElement("br"));
      successBox.append("Your registration number is ");
      const regNumber = document.createElement("strong");
      regNumber.textContent = data.reg_number || "";
      successBox.append(regNumber);
      successBox.append(".");
      successBox.append(document.createElement("br"));
      successBox.append(
        "You will be able to log in once the school office approves it.",
      );
      successBox.style.display = "block";
      submitButton.textContent = "Registration submitted";
      return;
    } catch (error) {
      showError(
        error.message ||
          "Unable to reach the server. Please try again shortly.",
      );
    }

    submitButton.disabled = false;
    submitButton.classList.remove("is-loading");
    submitButton.removeAttribute("aria-busy");
    submitButton.textContent = "Submit registration";
  });
})();
