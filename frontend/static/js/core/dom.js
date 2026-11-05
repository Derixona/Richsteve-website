/**
 * Small DOM helpers. Text always goes through text nodes and attributes through
 * setAttribute, so a value from the server can never become markup. There is no
 * innerHTML here on purpose; icons() below parses only constants written in this repo.
 */
const SVG_NS = 'http://www.w3.org/2000/svg';
const BOOLEAN_ATTRS = new Set(['disabled', 'checked', 'selected', 'required', 'hidden', 'readOnly', 'multiple', 'open', 'inert', 'autofocus', 'defaultChecked']);

function applyProps(node, props) {
    for (const [key, value] of Object.entries(props || {})) {
        if (value === undefined || value === null || value === false && !key.startsWith('aria-')) continue;
        if (key === 'class') node.setAttribute('class', value);
        else if (key === 'style' && typeof value === 'object') {
            for (const [name, styleValue] of Object.entries(value)) {
                if (styleValue === undefined || styleValue === null) continue;
                if (name.startsWith('--')) node.style.setProperty(name, styleValue);
                else node.style[name] = styleValue;
            }
        } else if (key === 'dataset') Object.assign(node.dataset, value);
        else if (key === 'ref') value(node);
        else if (key.startsWith('on') && typeof value === 'function') node.addEventListener(key.slice(2).toLowerCase(), value);
        else if (key === 'value' && 'value' in node) node.value = value;
        else if (BOOLEAN_ATTRS.has(key)) {
            if (key === 'defaultChecked') node.defaultChecked = node.checked = true;
            else if (key in node) node[key] = true;
            else node.setAttribute(key, '');
        } else node.setAttribute(key, value === true ? 'true' : String(value));
    }
}

/**
 * A place in the DOM whose contents can be replaced, with no wrapper element. Stylesheet
 * rules like `.stack > .notice` therefore see the same parents they always did.
 */
class Place {
    constructor() {
        this.anchor = document.createComment('');
        this.nodes = [];
    }
}
export const place = () => new Place();

export function appendChildren(node, children) {
    for (const child of children) {
        if (child === undefined || child === null || child === false || child === true) continue;
        if (Array.isArray(child)) appendChildren(node, child);
        else if (child instanceof Place) node.append(...child.nodes, child.anchor);
        else node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    }
    return node;
}

/** el('div', {class: 'card'}, 'text', el('b', null, 'child')) */
export function el(tag, props, ...children) {
    const node = document.createElement(tag);
    applyProps(node, props);
    // A <select>'s value can only be set once its options exist.
    appendChildren(node, children);
    if (tag === 'select' && props && props.value !== undefined) node.value = props.value;
    return node;
}

export function svgEl(tag, props, ...children) {
    const node = document.createElementNS(SVG_NS, tag);
    for (const [key, value] of Object.entries(props || {})) if (value !== undefined) node.setAttribute(key, String(value));
    appendChildren(node, children);
    return node;
}

/** A fragment from a list of nodes. */
export function frag(...children) {
    return appendChildren(document.createDocumentFragment(), children);
}

export function clear(node) { node.replaceChildren(); return node; }

/** Replace a node's contents. */
export function show(node, ...children) {
    if (node instanceof Place) {
        node.nodes.forEach(item => item.remove());
        const fragment = appendChildren(document.createDocumentFragment(), children);
        node.nodes = Array.from(fragment.childNodes);
        if (node.anchor.parentNode) node.anchor.parentNode.insertBefore(fragment, node.anchor);
        return node;
    }
    node.replaceChildren();
    appendChildren(node, children);
    return node;
}

/**
 * A re-rendering region: view(render) gives a node whose contents are rebuilt from
 * render() on update(). Keep text inputs outside (or restore their values in state),
 * since rebuilt inputs lose focus.
 */
export function region(render, tag = 'div', props) {
    const node = tag === null ? place() : el(tag, props);
    const update = () => show(node, render());
    update();
    return { node, update };
}

export const $ = (selector, root = document) => root.querySelector(selector);
export const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

/** Same-page data the server placed in the JSON island. */
export function readPageData() {
    try {
        return JSON.parse(document.getElementById('rccu-page')?.textContent || '{}') || {};
    } catch {
        return {};
    }
}

export const asset = name => `/static/assets/img/${name}`;

export function prefersReducedMotion() {
    return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
}
