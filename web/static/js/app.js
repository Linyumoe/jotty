/* Jotty (小记) — front-end interactions.
 * Vanilla ES module, no framework, no external requests.
 * M1: full UI behaviour with built-in demo data + real theme/seed engine,
 * preview API, login/session flows handled by server-rendered forms.
 * v0.21.0: split into ordered deferred classic scripts (app.js, app-theme.js,
 * app-shell.js, app-editor*.js, app-notes.js, app-reactions.js, app-dialogs.js,
 * app-lightbox.js, app-pages*.js, app-boot.js) that share one global lexical
 * scope; behaviour is unchanged.
 */
'use strict';
const boot = (() => {
  try {
    return JSON.parse(document.getElementById('jotty-boot')?.textContent || '{}');
  } catch (e) {
    return {};
  }
})();

// Pure helpers live in core.js (classic script loaded before this module) so
// they can be unit-tested with node:test without a browser.
const JottyCore = window.JottyCore || {};

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));
const reduceMotion = () =>
  !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
const isMobile = () => window.matchMedia('(max-width: 599px)').matches;
const hasHover = () =>
  !!(window.matchMedia && window.matchMedia('(hover: hover) and (min-width: 600px)').matches);

// SPEC v3.12 #39: never emit an <svg> whose sprite symbol does not exist — a
// dangling <use> still occupies an .icon box and pushes the label off-centre.
const symbolExists = (name) => !!document.getElementById(`i-${name}`);
const svgIcon = (name, cls = 'icon') =>
  symbolExists(name)
    ? `<svg class="${cls}" aria-hidden="true" focusable="false"><use href="#i-${name}"></use></svg>`
    : '';

// Defensive sweep for markup that was rendered before a symbol existed.
function hideMissingIcons(root = document) {
  root.querySelectorAll?.('svg use').forEach((use) => {
    const href = use.getAttribute('href') || use.getAttribute('xlink:href') || '';
    if (!href.startsWith('#i-')) return;
    if (!document.getElementById(href.slice(1))) use.closest('svg')?.classList.add('is-missing');
  });
}

// SPEC v3.11 #37: a button holds at most one icon plus a single text node —
// update that text node instead of wrapping the label in a <span>.
function setBtnText(btn, text) {
  if (!btn) return;
  // Ripple spans are appended as the last child after the first click, so
  // looking only at lastChild would append a second label ("发布发布").
  for (let i = btn.childNodes.length - 1; i >= 0; i--) {
    const n = btn.childNodes[i];
    if (n.nodeType === 3 && n.nodeValue.trim() !== '') { n.nodeValue = text; return; }
  }
  const node = document.createTextNode(text);
  const ripple = btn.querySelector(':scope > .ripple');
  if (ripple) btn.insertBefore(node, ripple);
  else btn.appendChild(node);
}

// Idempotent binding helper: pjax now morphs nodes in place (v3.10), so page
// modules must not attach a second set of listeners to a node that survived.
const bindOnce = (node, key) => {
  if (!node) return false;
  const k = `jotty${key}`;
  if (node.dataset[k] === '1') return false;
  node.dataset[k] = '1';
  return true;
};

let uidCounter = 0;
const uid = (p = 'j') => `${p}-${Date.now().toString(36)}-${(uidCounter++).toString(36)}`;

function el(tag, attrs = {}, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k === 'class') node.className = v;
    else if (k === 'text') node.textContent = v;
    else if (k === 'html') node.innerHTML = v;
    else if (k === 'dataset') Object.assign(node.dataset, v);
    else if (k.startsWith('on') && typeof v === 'function') node.addEventListener(k.slice(2), v);
    else if (v === true) node.setAttribute(k, '');
    else node.setAttribute(k, String(v));
  }
  for (const c of children.flat()) {
    if (c === null || c === undefined || c === false) continue;
    node.append(c.nodeType ? c : document.createTextNode(String(c)));
  }
  return node;
}

/* ==========================================================================
   Toasts
   ========================================================================== */
const TOAST_ICON = { success: 'check_circle', error: 'error', info: 'info', warning: 'warning' };

function toast(message, type = 'info', timeout = 3200) {
  const region = document.getElementById('toast-region');
  if (!region) return;
  while (region.children.length >= 3) region.firstElementChild?.remove();
  const icon = TOAST_ICON[type] || TOAST_ICON.info;
  const node = el('div', { class: `toast toast--${type}`, role: 'status' },
    el('span', { class: 'toast__icon', html: svgIcon(icon, 'icon icon--sm') }),
    el('span', { class: 'toast__text', text: message })
  );
  region.appendChild(node);
  const remove = () => {
    if (!node.isConnected) return;
    node.classList.add('is-leaving');
    const done = () => node.remove();
    node.addEventListener('animationend', done, { once: true });
    setTimeout(done, 320);
  };
  setTimeout(remove, timeout);
}

/* ==========================================================================
   Ripple effect
   ========================================================================== */
// Reaction pills animate themselves (pill-pop + emoji bounce) and are too
// small to contain an expanding ripple — on phones it spilled out as a big
// pale blob around the pill, so they are intentionally excluded here.
const RIPPLE_SELECTOR = '.btn, .fab, .rail__item, .segmented__item, .seed-swatch, .title-option, .tool-btn, .choice-card, .menu__item';
document.addEventListener('pointerdown', (e) => {
  if (reduceMotion() || e.button !== 0) return;
  const host = e.target.closest?.(RIPPLE_SELECTOR);
  if (!host || host.disabled || host.matches('[disabled]')) return;
  const rect = host.getBoundingClientRect();
  const size = Math.max(rect.width, rect.height) * 1.15;
  const r = el('span', { class: 'ripple' });
  r.style.width = r.style.height = `${size}px`;
  r.style.left = `${e.clientX - rect.left - size / 2}px`;
  r.style.top = `${e.clientY - rect.top - size / 2}px`;
  if (getComputedStyle(host).position === 'static') host.style.position = 'relative';
  host.appendChild(r);
  r.addEventListener('animationend', () => r.remove(), { once: true });
  setTimeout(() => r.remove(), 700);
});

