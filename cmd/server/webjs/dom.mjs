// A minimal fake document and window: just enough DOM for web/js/readings.js,
// web/js/rail.js and web/js/curve.js to build and update their nodes under
// `node --test`. Call
// installDom() first, then load those modules with a dynamic import(), because
// they reach for `window` as they are imported.
//
// It is not a browser. There is no layout and no parsing, events fire only when a
// test calls the listener, and querySelector understands only tag, #id, .class
// and [attr], [attr="v"], [attr^="v"] joined by descendant or child combinators.
// Anything else throws rather than quietly matching nothing.

const SIMPLE = /^(?:([a-zA-Z][\w-]*)|#([\w-]+)|\.([\w-]+)|\[([\w-]+)(?:(\^?=)"([^"]*)")?\]|(:scope))/;

/** 'a > .b c' as [{match, combinator}], left to right. */
function parseSelector(selector) {
  const steps = [];
  let combinator = ' ';
  for (const token of selector.trim().split(/\s+/)) {
    if (token === '>') { combinator = '>'; continue; }
    const tests = [];
    let rest = token;
    while (rest) {
      const m = SIMPLE.exec(rest);
      if (!m) throw new Error(`fake DOM: unsupported selector ${JSON.stringify(selector)}`);
      const [all, tag, id, cls, attr, op, value, scope] = m;
      if (tag) tests.push((n) => n.tagName === tag.toUpperCase());
      else if (id) tests.push((n) => n.getAttribute('id') === id);
      else if (cls) tests.push((n) => n.classList.contains(cls));
      else if (scope) tests.push((n, root) => n === root);
      else if (!op) tests.push((n) => n.getAttribute(attr) !== null);
      else if (op === '=') tests.push((n) => n.getAttribute(attr) === value);
      else tests.push((n) => String(n.getAttribute(attr) ?? '').startsWith(value));
      rest = rest.slice(all.length);
    }
    steps.push({ combinator, match: (n, root) => tests.every((t) => t(n, root)) });
    combinator = ' ';
  }
  return steps;
}

function matchesSteps(node, steps, i, root) {
  if (!steps[i].match(node, root)) return false;
  if (i === 0) return true;
  for (let up = node.parentNode; up; up = up.parentNode) {
    if (matchesSteps(up, steps, i - 1, root)) return true;
    if (steps[i].combinator === '>') break;
  }
  return false;
}

class Element {
  constructor(tagName, document) {
    this.tagName = tagName.toUpperCase();
    this.ownerDocument = document;
    this.parentNode = null;
    this.children = [];
    this.attributes = new Map();
    this.listeners = {};
    this.className = '';
    this.hidden = false;
    this.text = '';
    this.liveValue = null;
    this.liveDisabled = null;
  }

  setAttribute(name, value) {
    if (name === 'class') this.className = String(value);
    else this.attributes.set(name, String(value));
  }

  getAttribute(name) {
    if (name === 'class') return this.className || null;
    return this.attributes.get(name) ?? null;
  }

  // As in a browser, the attribute is only the initial value of the property.
  get value() { return this.liveValue ?? this.getAttribute('value') ?? ''; }
  set value(v) { this.liveValue = String(v); }
  get disabled() { return this.liveDisabled ?? this.getAttribute('disabled') !== null; }
  set disabled(v) { this.liveDisabled = !!v; }
  get id() { return this.getAttribute('id') ?? ''; }

  get dataset() {
    const out = {};
    for (const [k, v] of this.attributes) if (k.startsWith('data-')) out[k.slice(5)] = v;
    return out;
  }

  get classList() {
    const names = () => this.className.split(/\s+/).filter(Boolean);
    const toggle = (name, force) => {
      const set = new Set(names());
      const on = force ?? !set.has(name);
      if (on) set.add(name); else set.delete(name);
      this.className = [...set].join(' ');
      return on;
    };
    return {
      contains: (name) => names().includes(name),
      add: (name) => { toggle(name, true); },
      remove: (name) => { toggle(name, false); },
      toggle,
    };
  }

  get textContent() {
    return this.text + this.children.map((c) => c.textContent).join('');
  }

  set textContent(value) {
    this.replaceChildren();
    this.text = String(value);
  }

  appendChild(child) {
    child.remove();
    child.parentNode = this;
    this.children.push(child);
    return child;
  }

  append(...children) {
    for (const c of children) this.appendChild(c);
  }

  after(node) {
    node.remove();
    const siblings = this.parentNode.children;
    node.parentNode = this.parentNode;
    siblings.splice(siblings.indexOf(this) + 1, 0, node);
  }

  get nextElementSibling() {
    const siblings = this.parentNode ? this.parentNode.children : [];
    return siblings[siblings.indexOf(this) + 1] ?? null;
  }

  /** Detaching the focused node, or an ancestor of it, loses focus. */
  remove() {
    if (!this.parentNode) return;
    for (let n = this.ownerDocument.activeElement; n; n = n.parentNode) {
      if (n === this) { this.ownerDocument.activeElement = this.ownerDocument.body; break; }
    }
    this.parentNode.children.splice(this.parentNode.children.indexOf(this), 1);
    this.parentNode = null;
  }

  replaceChildren(...children) {
    for (const c of [...this.children]) c.remove();
    this.text = '';
    this.append(...children);
  }

  addEventListener(type, listener) {
    (this.listeners[type] ??= []).push(listener);
  }

  focus() { this.ownerDocument.activeElement = this; }
  scrollIntoView() {}

  querySelectorAll(selector) {
    const steps = parseSelector(selector);
    const out = [];
    const walk = (node) => {
      for (const c of node.children) {
        if (matchesSteps(c, steps, steps.length - 1, this)) out.push(c);
        walk(c);
      }
    };
    walk(this);
    return out;
  }

  querySelector(selector) {
    return this.querySelectorAll(selector)[0] ?? null;
  }
}

/** Put a fresh `document` and `window` on the global object. */
export function installDom() {
  const document = {
    createElement: (tag) => new Element(tag, document),
    // Namespaces make no difference to anything here, so SVG nodes are the same.
    createElementNS: (_, tag) => new Element(tag, document),
    body: null,
    activeElement: null,
  };
  document.body = document.createElement('body');
  document.activeElement = document.body;
  globalThis.document = document;
  globalThis.window = {
    addEventListener() {},
    matchMedia: () => ({ matches: false, addEventListener() {} }),
  };
  return document;
}

/**
 * The `dom` bag main.js hands to a module: one detached element per name, made
 * on first use.
 */
export function domBag() {
  const nodes = {};
  return new Proxy(nodes, {
    get: (_, name) => (nodes[name] ??= globalThis.document.createElement('div')),
  });
}
