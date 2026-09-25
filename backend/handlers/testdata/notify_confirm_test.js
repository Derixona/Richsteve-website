// Behavioural test for frontend/static/js/notify.js.
//
// Runs the REAL shipped file under a minimal DOM shim and asserts that
// window.confirmAction and window.showModal settle when their footer buttons
// are clicked. Regression guard: these promises previously never resolved on a
// button click, which made every confirm-gated action in the dashboard (every
// Delete button) silently do nothing -- the await never returned, so the fetch
// that follows it never ran, and no error was shown.
//
// usage: node notify_confirm_test.js <path-to-notify.js>
"use strict";

const fs = require("fs");
const vm = require("vm");

const SRC = process.argv[2];
if (!SRC) {
  console.error("usage: node notify_confirm_test.js <path-to-notify.js>");
  process.exit(2);
}

// Buttons parsed from the most recent innerHTML assignment. createModal builds
// its footer from an HTML string, so these are the objects the real
// footer.querySelectorAll("button[data-value]") hands back and binds listeners to.
let lastParsedButtons = [];

function stubEl(tag) {
  const el = {
    tagName: tag,
    children: [],
    _listeners: {},
    _attrs: {},
    dataset: {},
    style: {},
    classList: { add() {}, remove() {}, contains: () => false },
    parentNode: null,
    textContent: "",
    setAttribute(k, v) { this._attrs[k] = v; },
    getAttribute(k) { return this._attrs[k]; },
    removeAttribute(k) { delete this._attrs[k]; },
    appendChild(c) { c.parentNode = this; this.children.push(c); return c; },
    removeChild(c) { this.children = this.children.filter((x) => x !== c); return c; },
    addEventListener(type, fn) { (this._listeners[type] ||= []).push(fn); },
    removeEventListener(type, fn) {
      this._listeners[type] = (this._listeners[type] || []).filter((f) => f !== fn);
    },
    dispatch(type, ev) { (this._listeners[type] || []).forEach((f) => f(ev || {})); },
    contains() { return true; },
    focus() {},
    remove() {},
    querySelector() { return stubEl("div"); },
    querySelectorAll(sel) {
      return sel && sel.includes("data-value") ? lastParsedButtons : [];
    },
  };
  Object.defineProperty(el, "innerHTML", {
    get() { return this._html || ""; },
    set(html) {
      this._html = html;
      const btns = [];
      const re = /<button[^>]*data-value="([^"]+)"[^>]*>/g;
      let m;
      while ((m = re.exec(html))) {
        const b = stubEl("button");
        b.setAttribute("data-value", m[1]);
        btns.push(b);
      }
      if (btns.length) lastParsedButtons = btns;
    },
  });
  return el;
}

const body = stubEl("body");
const documentShim = {
  body,
  _byId: {},
  getElementById(id) { return this._byId[id] || null; },
  createElement: stubEl,
  addEventListener() {},
  removeEventListener() {},
  activeElement: null,
};

const windowShim = {};
vm.runInContext(
  fs.readFileSync(SRC, "utf8"),
  vm.createContext({
    window: windowShim,
    document: documentShim,
    requestAnimationFrame: (fn) => fn(),
    setTimeout: (fn) => fn(),
    clearTimeout: () => {},
    console,
  }),
  { filename: SRC },
);

const failures = [];
const tick = () => new Promise((r) => setImmediate(() => setImmediate(r)));
const NEVER = Symbol("never");

// Creates a modal via `make`, clicks the footer button with `buttonValue`,
// and checks the returned promise settles to `expected`.
async function expectClick(label, make, buttonValue, expected) {
  let outcome = NEVER;
  make().then((v) => { outcome = v; });

  const btn = lastParsedButtons.find((b) => b.getAttribute("data-value") === buttonValue);
  if (!btn) {
    failures.push(`${label}: no footer button data-value="${buttonValue}" (saw ${lastParsedButtons.map((b) => b.getAttribute("data-value"))})`);
    console.log(`FAIL  ${label} -> no "${buttonValue}" button`);
    return;
  }
  btn.dispatch("click");
  await tick();

  if (outcome === NEVER) {
    failures.push(`${label}: promise NEVER resolved (expected ${JSON.stringify(expected)})`);
    console.log(`FAIL  ${label} -> never resolved`);
  } else if (outcome !== expected) {
    failures.push(`${label}: resolved ${JSON.stringify(outcome)}, expected ${JSON.stringify(expected)}`);
    console.log(`FAIL  ${label} -> ${JSON.stringify(outcome)} (expected ${JSON.stringify(expected)})`);
  } else {
    console.log(`ok    ${label} -> ${JSON.stringify(outcome)}`);
  }
}

(async () => {
  await expectClick(
    "confirmAction: click 'Delete teacher'",
    () => windowShim.confirmAction({ title: "Delete this teacher?", message: "m", confirmText: "Delete teacher", danger: true }),
    "ok",
    true,
  );

  await expectClick(
    "confirmAction: click 'Cancel'",
    () => windowShim.confirmAction({ title: "t", message: "m" }),
    "cancel",
    false,
  );

  await expectClick(
    "showModal: click 'Proceed'",
    () => windowShim.showModal({
      title: "Details",
      bodyHTML: "<p>x</p>",
      footerHTML:
        '<button type="button" data-value="close">Close</button>' +
        '<button type="button" data-value="ok">Proceed</button>',
    }),
    "ok",
    "ok",
  );

  if (failures.length) {
    console.log(`\n${failures.length} failure(s)`);
    for (const f of failures) console.log("  - " + f);
    process.exit(1);
  }
  console.log("\nall notify.js promise checks passed");
})();
