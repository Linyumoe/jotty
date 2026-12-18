/* Jotty (小记) — front-end interactions.
 * Vanilla ES module, no framework, no external requests.
 * M1: full UI behaviour with built-in demo data + real theme/seed engine,
 * preview API, login/session flows handled by server-rendered forms.
 */

const boot = (() => {
  try {
    return JSON.parse(document.getElementById('jotty-boot')?.textContent || '{}');
  } catch (e) {
    return {};
  }
})();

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
  const last = btn.lastChild;
  if (last && last.nodeType === 3) last.nodeValue = text;
  else btn.appendChild(document.createTextNode(text));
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
const RIPPLE_SELECTOR = '.btn, .fab, .rail__item, .reaction-pill, .tag-filter, .segmented__item, .seed-swatch, .title-option, .tool-btn, .choice-card, .menu__item';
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

/* ==========================================================================
   Dynamic color & theme
   ========================================================================== */
const THEME_KEY = 'jotty_theme';
const SEED_KEY = 'jotty_seed';
const CACHE_KEY = 'jotty_theme_cache';
const HEX_RE = /^#[0-9a-fA-F]{6}$/;

const themeState = {
  pref: boot.defaultTheme || 'system',
  seed: boot.defaultSeed || '#6750A4',
  allow: boot.allowThemeSwitch !== false,
};

const mqlDark = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;
const kebab = (s) => s.replace(/[A-Z]/g, (m) => '-' + m.toLowerCase());

function readStored(key) {
  try {
    return localStorage.getItem(key) || '';
  } catch (e) {
    return '';
  }
}
function writeStored(key, value) {
  try {
    if (value === null || value === '') localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch (e) { /* storage may be unavailable */ }
}

function normalizeSeed(hex) {
  const v = String(hex || '').trim();
  if (HEX_RE.test(v)) return v.toLowerCase();
  try {
    if (window.JottyMCU && window.JottyMCU.normalizeHex) return String(window.JottyMCU.normalizeHex(v)).toLowerCase();
  } catch (e) { /* ignore */ }
  return '#6750a4';
}

function resolvedTheme(pref) {
  if (pref === 'dark') return 'dark';
  if (pref === 'light') return 'light';
  return mqlDark && mqlDark.matches ? 'dark' : 'light';
}

function varsFromTheme(t) {
  const lines = [];
  for (const [k, v] of Object.entries(t.scheme || {})) lines.push(`--md-${kebab(k)}:${v};`);
  for (const [name, pair] of Object.entries(t.titles || {})) {
    lines.push(`--title-${name}-bg:${pair.bg};--title-${name}-fg:${pair.fg};`);
  }
  if (t.themeColor) lines.push(`--md-theme-color:${t.themeColor};`);
  return lines.join('');
}

let computedCache = { seed: null, light: null, dark: null };

function computeBoth(seed) {
  if (computedCache.seed === seed && computedCache.light && computedCache.dark) return computedCache;
  const mcu = window.JottyMCU;
  if (!mcu || !mcu.compute) return null;
  try {
    const light = mcu.compute(seed, false);
    const dark = mcu.compute(seed, true);
    computedCache = { seed, light, dark };
    return computedCache;
  } catch (e) {
    return null;
  }
}

/**
 * Apply theme preference + seed to the document.
 * persist=true saves to localStorage; otherwise it is a live preview only.
 */
function applyTheme(pref, seed, { persist = false } = {}) {
  const root = document.documentElement;
  const normSeed = normalizeSeed(seed);
  const resolved = resolvedTheme(pref);
  root.setAttribute('data-theme', resolved);
  root.setAttribute('data-theme-pref', pref);
  root.setAttribute('data-seed', normSeed);

  const both = computeBoth(normSeed);
  if (both) {
    const active = resolved === 'dark' ? both.dark : both.light;
    let styleEl = document.getElementById('jotty-dynamic-theme');
    if (!styleEl) {
      styleEl = document.createElement('style');
      styleEl.id = 'jotty-dynamic-theme';
      document.head.appendChild(styleEl);
    }
    // :root[data-theme] (0,2,0) is required: tokens.css defines the dark
    // palette under :root[data-theme="dark"] (also 0,2,0). A plain :root
    // (0,1,0) loses that tie to the stylesheet and the new seed colour is
    // silently masked in dark mode while light mode still works.
    styleEl.textContent = `:root[data-theme]{${varsFromTheme(active)}}`;
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta && active.themeColor) meta.setAttribute('content', active.themeColor);
    if (persist) {
      try {
        localStorage.setItem(CACHE_KEY, JSON.stringify({
          seed: normSeed,
          themeColor: active.themeColor,
          varsByMode: {
            light: varsFromTheme(both.light),
            dark: varsFromTheme(both.dark),
          },
        }));
      } catch (e) { /* ignore quota errors */ }
    }
  }

  if (persist) {
    themeState.pref = pref;
    themeState.seed = normSeed;
    if (themeState.allow) {
      writeStored(THEME_KEY, pref === (boot.defaultTheme || 'system') ? '' : pref);
      writeStored(SEED_KEY, normSeed === normalizeSeed(boot.defaultSeed || '#6750A4') ? '' : normSeed);
    }
  }
}

function initTheme() {
  let pref = boot.defaultTheme || 'system';
  let seed = boot.defaultSeed || '#6750A4';
  if (themeState.allow) {
    const storedPref = readStored(THEME_KEY);
    const storedSeed = readStored(SEED_KEY);
    if (storedPref === 'light' || storedPref === 'dark' || storedPref === 'system') pref = storedPref;
    if (storedSeed && HEX_RE.test(storedSeed)) seed = storedSeed;
  }
  applyTheme(pref, seed, { persist: false });
  // Make sure localStorage only holds explicit user choices.
  if (themeState.allow) {
    themeState.pref = pref;
    themeState.seed = normalizeSeed(seed);
  }
  if (mqlDark) {
    const onChange = () => {
      if ((themeState.pref || 'system') === 'system') applyTheme('system', themeState.seed, { persist: false });
    };
    if (mqlDark.addEventListener) mqlDark.addEventListener('change', onChange);
    else if (mqlDark.addListener) mqlDark.addListener(onChange);
  }
}

/**
 * v0.16.3-m1: the appearance-settings page saves via pjax, which swaps only
 * [data-pjax] — the <head> inline theme script and initTheme() never re-run, so
 * a saved default-theme / seed change stayed invisible until a full reload.
 * Worse, a seed previously picked in the theme dialog lives in localStorage and
 * outranks the new site default. Re-apply the freshly saved boot defaults now:
 * sync in-memory state, drop the per-browser override, and apply immediately.
 * Called only when boot's appearance fields change, so ordinary pjax navigation
 * never wipes a visitor's manual theme choice.
 */
function applySiteDefaultTheme() {
  const pref = boot.defaultTheme || 'system';
  const seed = normalizeSeed(boot.defaultSeed || '#6750A4');
  themeState.allow = boot.allowThemeSwitch !== false;
  themeState.pref = pref;
  themeState.seed = seed;
  if (themeState.allow) {
    // The admin just redefined the site default; let it win over a stale local pick.
    writeStored(THEME_KEY, '');
    writeStored(SEED_KEY, '');
  }
  applyTheme(pref, seed, { persist: false });
}

/**
 * v0.17.0-m1: saving the admin site page goes through pjax, which swaps only
 * [data-pjax]. The sidebar brand, the shared footer and <title>/meta sit in
 * the shell (outside the pjax region), so a renamed site or edited footer
 * stayed stale until a full reload. Re-apply just the fields that changed —
 * ordinary pjax navigation never touches the shell chrome.
 */
function applySiteChrome(prev) {
  const old = prev || {};
  const title = boot.siteTitle || '';
  const oldTitle = old.siteTitle || '';
  if (title !== oldTitle) {
    $$('.sidebar-brand__name').forEach((n) => { n.textContent = title; });
    $$('.sidebar-brand, .rail__logo').forEach((a) => { a.setAttribute('aria-label', `${title} 首页`); });
    const feed = document.querySelector('link[rel="alternate"][type="application/atom+xml"]');
    if (feed) feed.setAttribute('title', title);
    const cur = document.title || '';
    if (cur === oldTitle) document.title = title;
    else if (oldTitle && cur.endsWith(' · ' + oldTitle)) {
      document.title = cur.slice(0, cur.length - oldTitle.length) + title;
    }
  }
  if ((boot.siteSubtitle || '') !== (old.siteSubtitle || '')) {
    const desc = document.querySelector('meta[name="description"]');
    if (desc) desc.setAttribute('content', boot.siteSubtitle || '');
  }
  const footer = $('.site-footer__inner');
  if (footer) {
    if (title !== oldTitle) {
      const copy = $('[data-site-footer-copy]', footer);
      if (copy) {
        const year = copy.getAttribute('data-site-footer-year') || '';
        copy.textContent = year ? `© ${year} ${title}` : `© ${title}`;
      }
    }
    [['icp', boot.icp, old.icp], ['police', boot.police, old.police], ['note', boot.footerNote, old.footerNote]].forEach(([key, next, was]) => {
      const value = next || '';
      if (value === (was || '')) return;
      const item = $(`[data-site-footer-${key}]`, footer);
      const sep = $(`[data-site-footer-sep="${key}"]`, footer);
      if (item) { item.textContent = value; item.hidden = !value; }
      if (sep) sep.hidden = !value;
    });
  }
}

function withThemeTransition(origin, fn) {
  if (!document.startViewTransition || reduceMotion()) {
    fn();
    return;
  }
  const rect = origin && origin.getBoundingClientRect ? origin.getBoundingClientRect() : null;
  const x = rect ? rect.left + rect.width / 2 : window.innerWidth / 2;
  const y = rect ? rect.top + rect.height / 2 : window.innerHeight / 2;
  const r = Math.hypot(Math.max(x, window.innerWidth - x), Math.max(y, window.innerHeight - y));
  const root = document.documentElement;
  root.style.setProperty('--vt-x', `${x}px`);
  root.style.setProperty('--vt-y', `${y}px`);
  root.style.setProperty('--vt-r', `${Math.ceil(r)}px`);
  root.classList.add('theme-vt');
  try {
    const vt = document.startViewTransition(() => fn());
    const clean = () => root.classList.remove('theme-vt');
    if (vt && vt.finished && vt.finished.finally) vt.finished.finally(clean);
    else setTimeout(clean, 700);
  } catch (e) {
    root.classList.remove('theme-vt');
    fn();
  }
}

/* ----- Theme dialog ----- */
let themeDialog = null;

function buildThemeDialog() {
  const dialog = el('dialog', { class: 'dialog theme-dialog', 'aria-labelledby': 'theme-dialog-title' });
  const title = el('h2', { class: 'dialog__title', id: 'theme-dialog-title' },
    el('span', { html: svgIcon('palette', 'icon icon--sm') }),
    el('span', { text: '外观与主题' })
  );
  const closeBtn = el('button', { type: 'button', class: 'icon-btn icon-btn--sm', 'aria-label': '关闭', html: svgIcon('close') });
  closeBtn.addEventListener('click', () => dialog.close());

  const modeButtons = [
    { key: 'light', label: '亮色', icon: 'light_mode' },
    { key: 'dark', label: '暗色', icon: 'dark_mode' },
    { key: 'system', label: '跟随系统', icon: 'brightness_auto' },
  ].map((m) => el('button', {
    type: 'button', class: 'segmented__item', role: 'tab', 'aria-selected': 'false', dataset: { themeMode: m.key },
    html: `${svgIcon(m.icon, 'icon icon--sm')}<span>${m.label}</span>`,
  }));
  const seg = el('div', { class: 'segmented segmented--wide', role: 'tablist', 'aria-label': '主题模式', style: '--seg-count:3' },
    el('span', { class: 'segmented__thumb', 'aria-hidden': 'true' }), ...modeButtons);

  const seedGrid = el('div', { class: 'theme-seed-grid' });
  for (const p of boot.presets || []) {
    const b = el('button', {
      type: 'button', class: 'theme-seed', dataset: { themeSeed: p.hex }, style: `--swatch:${p.hex}`,
      'aria-label': `种子色 ${p.name} ${p.hex}`,
    },
      el('span', { class: 'theme-seed__dot' }),
      el('span', { class: 'theme-seed__name', text: p.name })
    );
    seedGrid.appendChild(b);
  }

  const picker = el('input', { type: 'color', class: 'color-picker', 'aria-label': '自定义种子色' });
  const hexInput = el('input', { type: 'text', class: 'text-input text-input--sm', maxlength: '7', placeholder: '#6750A4', 'aria-label': '种子色 HEX', spellcheck: 'false' });
  const applyBtn = el('button', { type: 'button', class: 'btn btn--tonal btn--sm', text: '应用自定义色' });
  const resetBtn = el('button', { type: 'button', class: 'btn btn--text', text: '恢复站点默认' });
  const doneBtn = el('button', { type: 'button', class: 'btn btn--filled', text: '完成' });
  doneBtn.addEventListener('click', () => dialog.close());

  const surface = el('div', { class: 'dialog__surface theme-sheet' },
    el('header', { class: 'dialog__head' }, title, closeBtn),
    el('p', { class: 'muted-text dialog__sub', text: '选择亮暗模式与种子色。设置保存在此浏览器中；清除站点数据即可恢复默认。' }),
    el('div', { class: 'theme-section' },
      el('span', { class: 'field__label', text: '主题模式' }), seg),
    el('div', { class: 'theme-section' },
      el('span', { class: 'field__label', text: '种子色' }), seedGrid),
    el('div', { class: 'theme-custom' }, picker, hexInput, applyBtn),
    el('footer', { class: 'dialog__foot' }, resetBtn, doneBtn)
  );
  dialog.appendChild(surface);

  const syncDialog = () => {
    const pref = themeState.pref || 'system';
    const seed = normalizeSeed(themeState.seed);
    const idx = Math.max(0, modeButtons.findIndex((b) => b.dataset.themeMode === pref));
    seg.style.setProperty('--seg-index', String(idx));
    modeButtons.forEach((b) => {
      const on = b.dataset.themeMode === pref;
      b.classList.toggle('is-active', on);
      b.setAttribute('aria-selected', on ? 'true' : 'false');
    });
    $$('.theme-seed', seedGrid).forEach((b) => b.classList.toggle('is-active', b.dataset.themeSeed.toLowerCase() === seed));
    picker.value = seed;
    hexInput.value = seed;
  };

  modeButtons.forEach((b) => b.addEventListener('click', () => {
    withThemeTransition(b, () => {
      applyTheme(b.dataset.themeMode, themeState.seed, { persist: true });
      syncDialog();
    });
  }));

  seedGrid.addEventListener('click', (e) => {
    const b = e.target.closest('[data-theme-seed]');
    if (!b) return;
    const seed = b.dataset.themeSeed;
    withThemeTransition(b, () => {
      applyTheme(themeState.pref, seed, { persist: true });
      syncDialog();
    });
  });

  picker.addEventListener('input', () => {
    const seed = normalizeSeed(picker.value);
    applyTheme(themeState.pref, seed, { persist: true });
    hexInput.value = seed;
    $$('.theme-seed', seedGrid).forEach((b) => b.classList.toggle('is-active', b.dataset.themeSeed.toLowerCase() === seed));
  });
  const applyHex = () => {
    const raw = hexInput.value.trim();
    if (!HEX_RE.test(raw.startsWith('#') ? raw : `#${raw}`)) {
      hexInput.classList.add('is-invalid');
      toast('请输入 #RRGGBB 格式的颜色', 'error');
      return;
    }
    hexInput.classList.remove('is-invalid');
    const seed = normalizeSeed(raw);
    applyTheme(themeState.pref, seed, { persist: true });
    syncDialog();
  };
  applyBtn.addEventListener('click', applyHex);
  hexInput.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); applyHex(); } });
  resetBtn.addEventListener('click', () => {
    withThemeTransition(resetBtn, () => {
      writeStored(THEME_KEY, '');
      writeStored(SEED_KEY, '');
      themeState.pref = boot.defaultTheme || 'system';
      themeState.seed = normalizeSeed(boot.defaultSeed || '#6750A4');
      applyTheme(themeState.pref, themeState.seed, { persist: false });
      syncDialog();
    });
    toast('已恢复站点默认外观', 'success');
  });

  dialog.addEventListener('click', (e) => { if (e.target === dialog) dialog.close(); });
  dialog.addEventListener('close', () => { if (dialog._opener) { try { dialog._opener.focus(); } catch (e) {} dialog._opener = null; } });
  // v3.16 #47 — a <dialog> must be connected before showModal(), otherwise the
  // browser throws InvalidStateError and the palette button silently does
  // nothing. This was the "dead button" root cause.
  if (!dialog.isConnected) document.body.appendChild(dialog);
  syncDialog();
  return { dialog, syncDialog };
}

function openThemeDialog(origin) {
  if (!themeDialog) themeDialog = buildThemeDialog();
  themeDialog.syncDialog();
  if (!themeDialog.dialog.open) {
    themeDialog.dialog._opener = origin || null;
    try {
      themeDialog.dialog.showModal();
    } catch (e) {
      // Never leave a dead button: fall back to a non-modal open.
      themeDialog.dialog.setAttribute('open', '');
    }
    const active = $('.segmented__item.is-active', themeDialog.dialog);
    if (active) active.focus();
  }
  if (origin) origin.setAttribute('aria-expanded', 'true');
  if (!themeDialog.dialog._jottyBound) {
    themeDialog.dialog._jottyBound = true;
    themeDialog.dialog.addEventListener('close', () => {
      if (themeDialog.dialog._opener) themeDialog.dialog._opener.setAttribute('aria-expanded', 'false');
    });
  }
}

/* ==========================================================================
   Avatar menu
   ========================================================================== */
function initAvatarMenu() {
  const root = $('[data-avatar-menu]');
  const toggle = $('[data-avatar-toggle]');
  const panel = $('[data-avatar-panel]');
  if (!root || !toggle || !panel) return;
  let openTimer = null;
  let closeTimer = null;

  // SPEC v3.13 #42 / v3.22 #42 — the menu is anchored at the sidebar identity
  // area (bottom of the sidebar), so one placement rule for every breakpoint:
  // open UPWARDS by default, and only flip downwards when the space above the
  // anchor cannot fit the panel. Never a per-device hard-coded direction.
  // SPEC v3.16 #45 — the panel is clamped inside the viewport on both axes and
  // keeps ≥12px to every edge, so it is never clipped and never creates a
  // document-level horizontal scrollbar.
  const place = () => {
    const a = toggle.getBoundingClientRect();
    const gap = 8;
    const M = 12;
    const vw = window.innerWidth || document.documentElement.clientWidth;
    const vh = window.innerHeight || document.documentElement.clientHeight;
    const pw = panel.offsetWidth;
    const ph = panel.offsetHeight;
    const spaceBelow = vh - a.bottom - gap;
    const spaceAbove = a.top - gap;
    // v3.22: default up (anchored at sidebar bottom); flip down only when the
    // space above cannot fit and the space below is larger.
    let dir = 'up';
    let top = a.top - gap - ph;
    if (ph > spaceAbove && spaceBelow > spaceAbove) {
      dir = 'down';
      top = a.bottom + gap;
    }
    top = Math.min(Math.max(M, top), Math.max(M, vh - ph - M));
    // The identity row sits at the sidebar's left edge; align the panel to the
    // anchor's left (not its right) and clamp inside the viewport.
    const left = Math.min(Math.max(M, a.left), Math.max(M, vw - pw - M));
    panel.dataset.dir = dir;
    panel.style.top = `${Math.round(top)}px`;
    panel.style.left = `${Math.round(left)}px`;
    panel.style.right = 'auto';
    panel.style.transformOrigin = dir === 'up' ? 'bottom left' : 'top left';
  };
  const onReflow = () => { if (!panel.hidden) place(); };

  const open = () => {
    if (!panel.hidden) return;
    panel.hidden = false;
    toggle.setAttribute('aria-expanded', 'true');
    $$('.menu__item', panel).forEach((item, i) => item.style.setProperty('--mi', String(i)));
    place();
    window.addEventListener('resize', onReflow);
    window.addEventListener('scroll', onReflow, { passive: true });
    if (openTimer) { clearTimeout(openTimer); openTimer = null; }
  };
  const close = (returnFocus = false) => {
    if (panel.hidden) return;
    panel.hidden = true;
    toggle.setAttribute('aria-expanded', 'false');
    window.removeEventListener('resize', onReflow);
    window.removeEventListener('scroll', onReflow);
    if (closeTimer) { clearTimeout(closeTimer); closeTimer = null; }
    if (returnFocus) toggle.focus();
  };

  toggle.addEventListener('click', (e) => {
    e.stopPropagation();
    if (panel.hidden) open(); else close();
  });

  // No hover-to-open: SPEC §3.2 opens the identity menu on click / keyboard
  // focus only. Hovering the sidebar-bottom identity row must not pop it up.
  root.addEventListener('focusout', (e) => {
    if (!root.contains(e.relatedTarget)) close(false);
  });
  document.addEventListener('pointerdown', (e) => {
    if (!panel.hidden && !root.contains(e.target)) close(false);
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !panel.hidden) { e.preventDefault(); close(true); }
  });
  panel.addEventListener('keydown', (e) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    const items = $$('.menu__item', panel);
    const idx = items.indexOf(document.activeElement);
    if (idx === -1) return;
    e.preventDefault();
    const next = (idx + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length;
    items[next].focus();
  });
}

/* ==========================================================================
   v3.26 #17/#42 — card ⋮ menu. One trigger per card, menu items are real
   SSR buttons already handled by the [data-action] delegate below. This
   module only owns open/close + placement. Default DOWN (anchor is the card
   top-right); flip UP only when the space below cannot fit — the opposite
   default from the sidebar-bottom identity menu because the anchor differs.
   Both clamp to the viewport and degrade under reduced motion.
   ========================================================================== */
let openNoteMenu = null;

/* v3.28 #58 — PORTAL the ⋮ menu to <body>. A card carries `contain: layout
   style` and a hover `transform`; both make a descendant `position:fixed`
   resolve against the CARD instead of the viewport (menu lands in the card
   body) and trap its z-index in the card's stacking context (later cards
   paint over it). Moving the panel out of the card to <body> removes both
   problems at once. The trigger/panel association is by aria-controls, since
   the DOM parent/child link no longer holds after the move. */
const noteTriggerForPanel = (panel) =>
  panel && panel.id ? $(`[data-note-more][aria-controls="${panel.id}"]`) : null;

function portalNoteMenus(root = document) {
  $$('[data-note-menu]', root).forEach((panel) => {
    if (panel.parentElement === document.body) return;
    // pjax DOM morph can re-insert a card's menu from the new document while a
    // previously portaled copy with the same id still sits under <body>. Drop
    // the stale one so getElementById() never resolves the wrong panel.
    if (panel.id) {
      const stale = document.querySelector(`body > [data-note-menu][id="${panel.id}"]`);
      if (stale && stale !== panel) stale.remove();
    }
    // Remember the owning card BEFORE moving: once under <body>, a menu item's
    // closest('.note-card') is null, and edit/pin/delete need that card.
    const card = panel.closest('.note-card');
    if (card && card.dataset.noteId) panel.dataset.cardId = card.dataset.noteId;
    // Keep the trigger→panel link intact via aria-controls after the move.
    const trigger = $('[data-note-more]', panel.parentElement);
    if (trigger && panel.id) trigger.setAttribute('aria-controls', panel.id);
    document.body.appendChild(panel);
  });
}
// Resolve the card a (possibly portaled) menu item belongs to.
function cardForActionEl(el) {
  const direct = el.closest('.note-card');
  if (direct) return direct;
  const panel = el.closest('[data-note-menu]');
  const id = panel && panel.dataset.cardId;
  return id ? document.querySelector(`[data-note-id="${id}"]`) : null;
}

function closeNoteMenus(except) {
  $$('[data-note-menu]').forEach((m) => {
    if (m === except || m.hidden) return;
    m.hidden = true;
    const trigger = noteTriggerForPanel(m);
    if (trigger) trigger.setAttribute('aria-expanded', 'false');
  });
  if (openNoteMenu && openNoteMenu !== except) openNoteMenu = null;
}
function placeNoteMenu(panel, trigger) {
  const a = trigger.getBoundingClientRect();
  const gap = 6, M = 12;
  const vw = window.innerWidth || document.documentElement.clientWidth;
  const vh = window.innerHeight || document.documentElement.clientHeight;
  const pw = panel.offsetWidth, ph = panel.offsetHeight;
  const below = vh - a.bottom - gap, above = a.top - gap;
  let dir = 'down', top = a.bottom + gap;
  if (ph > below && above > below) { dir = 'up'; top = a.top - gap - ph; }
  top = Math.min(Math.max(M, top), Math.max(M, vh - ph - M));
  // Right-align the panel to the ⋮ trigger, clamped ≥12px to either edge.
  const left = Math.min(Math.max(M, a.right - pw), Math.max(M, vw - pw - M));
  panel.dataset.dir = dir;
  panel.style.top = `${Math.round(top)}px`;
  panel.style.left = `${Math.round(left)}px`;
}
function openNoteMenuFrom(trigger) {
  const panel = trigger.getAttribute('aria-controls')
    ? document.getElementById(trigger.getAttribute('aria-controls'))
    : $('[data-note-menu]', trigger.parentElement);
  if (!panel || !panel.hasAttribute('data-note-menu')) return;
  const willOpen = panel.hidden;
  closeNoteMenus(panel);
  panel.hidden = !willOpen;
  trigger.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
  if (willOpen) {
    $$('.menu__item', panel).forEach((it, i) => it.style.setProperty('--mi', String(i)));
    placeNoteMenu(panel, trigger);
    openNoteMenu = panel;
  } else {
    openNoteMenu = null;
  }
}
function initNoteMenus() {
  // Portal once for SSR cards; new cards from the editor and pjax swaps re-run
  // this via their own hooks below.
  portalNoteMenus();
  document.addEventListener('click', (e) => {
    if (!(e.target instanceof Element)) return;
    const trigger = e.target.closest('[data-note-more]');
    if (trigger) {
      e.preventDefault();
      e.stopPropagation();
      openNoteMenuFrom(trigger);
      return;
    }
    // A menu item click closes the menu after the [data-action] delegate runs.
    const item = e.target.closest('[data-note-menu] .menu__item');
    if (item) { closeNoteMenus(item.closest('[data-note-menu]')); return; }
    if (openNoteMenu && !e.target.closest('[data-note-menu]')) closeNoteMenus();
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && openNoteMenu && !openNoteMenu.hidden) {
      e.preventDefault();
      const t = noteTriggerForPanel(openNoteMenu);
      closeNoteMenus();
      if (t) t.focus();
    }
    if (openNoteMenu && !openNoteMenu.hidden && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
      const items = $$('.menu__item', openNoteMenu);
      const idx = items.indexOf(document.activeElement);
      if (idx === -1 && items.length) { e.preventDefault(); items[0].focus(); return; }
      if (idx !== -1) {
        e.preventDefault();
        const next = (idx + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length;
        items[next].focus();
      }
    }
  });
  window.addEventListener('resize', () => { if (openNoteMenu && !openNoteMenu.hidden) closeNoteMenus(); });
  // Menu is fixed to the viewport: keep it glued to its trigger on scroll.
  window.addEventListener('scroll', () => {
    if (openNoteMenu && !openNoteMenu.hidden) {
      const t = noteTriggerForPanel(openNoteMenu);
      if (t) placeNoteMenu(openNoteMenu, t);
    }
  }, { passive: true });
}

/* ==========================================================================
   Left navigation sidebar (SPEC v3.18–v3.21)
   Shell-level search box / mini calendar / tag chips. On desktop the sidebar
   is persistent; on tablet/mobile it is a drawer. Only the search box needs
   live JS (clear button, Esc); chips and calendar are real links so they work
   with pjax and with JS disabled.
   ========================================================================== */
function initSidebarSearch() {
  const form = $('[data-sidebar-search]');
  if (!form || !bindOnce(form, 'SidebarSearch')) return;
  const input = $('[data-sidebar-input]', form);
  const clear = $('[data-sidebar-clear]', form);
  if (!input || !clear) return;
  const syncClear = () => { clear.hidden = input.value.length === 0; };
  syncClear();
  input.addEventListener('input', syncClear);
  input.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      e.preventDefault();
      if (input.value) { input.value = ''; syncClear(); }
      input.blur();
    }
  });
  clear.addEventListener('click', () => {
    input.value = '';
    syncClear();
    input.focus();
  });
}

/* Sidebar drawer: opened from the topbar menu button (mobile) or the rail
   "筛选" entry (tablet). Closes on scrim click / Esc / after a chip or day
   is chosen. Focus is moved into the drawer and restored to the opener. */
let closeSidebarDrawer = () => {};

function initSidebarDrawer() {
  const sidebar = $('[data-sidebar]');
  if (!sidebar || !bindOnce(sidebar, 'SidebarDrawer')) return;
  const scrim = $('[data-sidebar-scrim]');
  const openers = $$('[data-sidebar-open]');
  let lastFocus = null;

  const isDrawer = () => window.matchMedia('(max-width: 1023px)').matches;
  // SPEC v3.25/3.26 #55 — open/close are pure class toggles so the CSS
  // transform/opacity transitions (220ms decel) run in BOTH directions and
  // stay interruptible. The scrim is no longer display-toggled with `hidden`;
  // CSS drives visibility+opacity, so it fades out instead of snapping away.
  const open = () => {
    if (!isDrawer()) return;
    lastFocus = document.activeElement;
    sidebar.classList.add('is-open');
    if (scrim) scrim.setAttribute('aria-hidden', 'false');
    openers.forEach((b) => b.setAttribute('aria-expanded', 'true'));
    document.body.classList.add('sidebar-open');
    // Focus INTO the drawer (SPEC #55) but never on the search input: focusing
    // a text field on mobile pops the IME keyboard every time the drawer opens.
    // The dedicated search shortcut still focuses the input when asked.
    if (!sidebar.hasAttribute('tabindex')) sidebar.setAttribute('tabindex', '-1');
    if (sidebar.focus) setTimeout(() => { if (sidebar.classList.contains('is-open')) sidebar.focus({ preventScroll: true }); }, reduceMotion() ? 0 : 60);
  };
  const close = () => {
    if (!sidebar.classList.contains('is-open')) return;
    sidebar.classList.remove('is-open');
    if (scrim) scrim.setAttribute('aria-hidden', 'true');
    openers.forEach((b) => b.setAttribute('aria-expanded', 'false'));
    document.body.classList.remove('sidebar-open');
    // Focus-in/focus-out: restore focus to the opener that launched the
    // drawer, but only if it is still in the document (pjax may have moved it).
    if (lastFocus && lastFocus.isConnected && lastFocus.focus) lastFocus.focus();
  };
  closeSidebarDrawer = close;

  openers.forEach((b) => {
    if (bindOnce(b, 'SidebarOpen')) b.addEventListener('click', () => {
      if (sidebar.classList.contains('is-open')) close(); else open();
    });
  });
  if (scrim) scrim.addEventListener('click', close);
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && sidebar.classList.contains('is-open')) close();
  });
  // Any navigation chosen from the drawer closes it so the user sees the
  // result — filters/days plus account links (settings / admin / appearance)
  // in the identity menu, which lives inside the drawer on mobile.
  sidebar.addEventListener('click', (e) => {
    if (!isDrawer()) return;
    if (e.target.closest('a[href]')) setTimeout(close, 60);
  });
  // Leaving drawer breakpoint resets any stale open state.
  window.addEventListener('resize', () => { if (!isDrawer()) close(); });
}


/* ==========================================================================
   Topbar scroll + back to top
   ========================================================================== */
function initTopbar() {
  const topbar = $('[data-topbar]');
  const fabTop = $('[data-back-to-top]');
  let ticking = false;
  const update = () => {
    ticking = false;
    const y = window.scrollY || window.pageYOffset || 0;
    if (topbar) topbar.classList.toggle('is-scrolled', y > 8);
    if (fabTop) fabTop.classList.toggle('is-visible', y > 480);
  };
  const onScroll = () => {
    if (!ticking) { ticking = true; window.requestAnimationFrame(update); }
  };
  window.addEventListener('scroll', onScroll, { passive: true });
  update();
  if (fabTop) fabTop.addEventListener('click', () => {
    window.scrollTo({ top: 0, behavior: reduceMotion() ? 'auto' : 'smooth' });
  });
}

/* ==========================================================================
   Editor
   ========================================================================== */
const visMeta = {
  public: { label: '公开', icon: 'public' },
  login: { label: '仅登录', icon: 'group' },
  private: { label: '仅自己', icon: 'lock' },
};
const rawVis = {};
($$('[data-vis]').length ? [] : []).forEach(() => {});
// Read visibility metadata from server-rendered menu items (keeps labels in one place).
function readVisibilityOptions() {
  const opts = {};
  $$('.vis-menu [data-vis]').forEach((b) => {
    opts[b.dataset.vis] = { label: b.dataset.label || visMeta[b.dataset.vis]?.label || b.dataset.vis, icon: b.dataset.icon || visMeta[b.dataset.vis]?.icon || 'public' };
  });
  return opts;
}

function editorState(editor) {
  if (!editor._jotty) {
    editor._jotty = { mode: editor.dataset.mode || 'home', editingCard: null, vis: 'public', visOptions: readVisibilityOptions() };
  }
  return editor._jotty;
}

/* M5 offline drafts (PWA): the editor keeps its text + visibility in
   localStorage so a draft survives reloads and offline editing. Keyed per
   signed-in user for new notes (per guest otherwise) and per memo id when
   editing an existing card. Nothing is ever sent to the service worker. */
const DRAFT_PREFIX = 'jotty_draft_v2:';
function draftKeyFor(editor) {
  if (!editor) return '';
  if (editor.dataset.mode === 'inline') {
    const card = editor.closest('.note-card');
    const id = card && card.dataset.noteId;
    return id ? `${DRAFT_PREFIX}edit:${id}` : '';
  }
  const who = boot.viewer && boot.viewer.id ? `u${boot.viewer.id}` : 'guest';
  return `${DRAFT_PREFIX}new:${who}`;
}
function readDraft(editor) {
  const key = draftKeyFor(editor);
  if (!key) return null;
  try {
    const raw = localStorage.getItem(key);
    if (!raw) return null;
    const d = JSON.parse(raw);
    return d && typeof d.content === 'string' ? d : null;
  } catch (e) { return null; }
}
function writeDraft(editor) {
  const key = draftKeyFor(editor);
  const ta = $('[data-editor-input]', editor);
  if (!key || !ta) return;
  try {
    if (!ta.value.trim()) { localStorage.removeItem(key); return; }
    const st = editorState(editor);
    localStorage.setItem(key, JSON.stringify({ content: ta.value, vis: st.vis || 'public', at: Date.now() }));
  } catch (e) { /* storage may be unavailable (private mode / quota) */ }
}
function clearDraft(editor) {
  const key = draftKeyFor(editor);
  if (!key) return;
  try { localStorage.removeItem(key); } catch (e) { /* ignore */ }
}
function draftLabel(editor) {
  const label = $('[data-draft-state]', editor);
  const ta = $('[data-editor-input]', editor);
  if (!label || !ta) return;
  if (!ta.value.trim()) { label.textContent = ''; return; }
  const offline = typeof navigator !== 'undefined' && navigator.onLine === false;
  label.textContent = offline ? '离线：草稿已保存在本机' : '草稿已保存在本机';
}

function updateCharCount(editor) {
  const ta = $('[data-editor-input]', editor);
  const count = $('[data-char-count]', editor);
  if (!ta || !count) return;
  const len = Array.from(ta.value).length;
  count.textContent = String(len);
  count.style.color = len > 9800 ? 'var(--md-error)' : '';
}

function autosizeTextarea(ta) {
  if (!ta) return;
  ta.style.height = 'auto';
  const next = Math.min(380, Math.max(76, ta.scrollHeight));
  ta.style.height = `${next}px`;
}

function hideTagSuggest(editor) {
  const box = $('[data-tag-suggest]', editor);
  if (box) { box.hidden = true; box.innerHTML = ''; }
}

function updateTagSuggest(editor) {
  const ta = $('[data-editor-input]', editor);
  const box = $('[data-tag-suggest]', editor);
  if (!ta || !box) return;
  if (ta.selectionStart !== ta.selectionEnd) { hideTagSuggest(editor); return; }
  const before = ta.value.slice(0, ta.selectionStart);
  const m = before.match(/(?:^|\s)#([^\s#]{0,20})$/);
  if (!m) { hideTagSuggest(editor); return; }
  const q = m[1].toLowerCase();
  const tags = (boot.tags || []).filter((t) => {
    const lt = String(t).toLowerCase();
    return lt !== q && lt.startsWith(q);
  }).slice(0, 6);
  if (!tags.length) { hideTagSuggest(editor); return; }
  box.innerHTML = '';
  box.appendChild(el('span', { class: 'tag-suggest__label', html: `${svgIcon('tag', 'icon icon--xs')}<span>标签建议</span>` }));
  tags.forEach((t, i) => {
    const b = el('button', {
      type: 'button', class: 'tag-suggest__item', dataset: { tagInsert: t }, style: `--i:${i}`, role: 'option',
      html: `${svgIcon('tag', 'icon icon--xs')}<span></span>`,
    });
    b.querySelector('span').textContent = `#${t}`;
    box.appendChild(b);
  });
  box.hidden = false;
}

function insertTag(editor, tag) {
  const ta = $('[data-editor-input]', editor);
  if (!ta) return;
  const caret = ta.selectionStart;
  const before = ta.value.slice(0, caret);
  const m = before.match(/(?:^|\s)#([^\s#]{0,20})$/);
  const start = m ? caret - m[1].length - 1 : caret;
  const text = `#${tag} `;
  ta.setRangeText(text, start, caret, 'end');
  ta.focus();
  ta.dispatchEvent(new Event('input', { bubbles: true }));
}

function dispatchInput(ta) {
  ta.dispatchEvent(new Event('input', { bubbles: true }));
}

function setEditorVisibility(editor, value) {
  const st = editorState(editor);
  const meta = st.visOptions[value] || visMeta[value] || visMeta.public;
  st.vis = value;
  const hidden = $('[data-editor-visibility]', editor);
  if (hidden) hidden.value = value;
  const label = $('[data-vis-label]', editor);
  if (label) label.textContent = meta.label;
  const iconWrap = $('[data-vis-icon]', editor);
  if (iconWrap) {
    iconWrap.innerHTML = svgIcon(meta.icon);
    iconWrap.classList.remove('is-switching');
    void iconWrap.offsetWidth;
    iconWrap.classList.add('is-switching');
  }
  const btn = $('[data-vis-btn]', editor);
  if (btn) btn.setAttribute('aria-label', `可见范围：${meta.label}`);
  $$('[data-vis]', editor).forEach((item) => {
    const on = item.dataset.vis === value;
    item.classList.toggle('is-selected', on);
    item.setAttribute('aria-checked', on ? 'true' : 'false');
  });
}

function wrapInline(ta, before, after, placeholder) {
  const s = ta.selectionStart;
  const e = ta.selectionEnd;
  const v = ta.value;
  const selected = v.slice(s, e);
  const inner = selected || placeholder;
  const wrappedBefore = v.slice(Math.max(0, s - before.length), s) === before && v.slice(e, e + after.length) === after;
  if (wrappedBefore && v.slice(s - before.length, s) === before) {
    const start = s - before.length;
    ta.setRangeText(inner, start, e + after.length, 'end');
    ta.setSelectionRange(start, start + inner.length);
  } else {
    ta.setRangeText(before + inner + after, s, e, 'end');
    ta.setSelectionRange(s + before.length, s + before.length + inner.length);
  }
  ta.focus();
  dispatchInput(ta);
}

function prefixLines(ta, kind) {
  const s = ta.selectionStart;
  const e = ta.selectionEnd;
  const v = ta.value;
  let lineStart = v.lastIndexOf('\n', s - 1) + 1;
  let lineEnd = v.indexOf('\n', e);
  if (lineEnd === -1) lineEnd = v.length;
  if (e > s && v[e - 1] === '\n') {
    // Selection ends at the start of the next line; don't include that line.
    lineEnd = e - 1;
  }
  const block = v.slice(lineStart, lineEnd);
  const lines = block.split('\n');
  let out;
  if (kind === 'heading') {
    out = lines.map((l) => {
      if (l.startsWith('### ')) return l.slice(4);
      if (l.startsWith('## ')) return `### ${l.slice(3)}`;
      return `## ${l.replace(/^#{1,6}\s+/, '')}`;
    });
  } else if (kind === 'ol') {
    const all = lines.every((l) => /^\d+\.\s/.test(l));
    out = lines.map((l, i) => {
      const stripped = l.replace(/^\d+\.\s/, '');
      return all ? stripped : `${i + 1}. ${stripped}`;
    });
  } else {
    const prefixes = { quote: '> ', ul: '- ', task: '- [ ] ' };
    const prefix = prefixes[kind] || '';
    const test = (l) => l.startsWith(prefix);
    const strip = (l) => l.slice(prefix.length);
    const all = lines.every(test);
    out = lines.map((l) => (all ? strip(l) : prefix + l));
  }
  const next = out.join('\n');
  ta.setRangeText(next, lineStart, lineEnd, 'end');
  ta.setSelectionRange(lineStart, lineStart + next.length);
  ta.focus();
  dispatchInput(ta);
}

function formatCode(ta) {
  const s = ta.selectionStart;
  const e = ta.selectionEnd;
  const selected = ta.value.slice(s, e);
  if (selected.includes('\n') || (selected === '' && ta.value.slice(0, s).endsWith('```\n'))) {
    const inner = selected || '代码';
    const text = '```\n' + inner + '\n```';
    ta.setRangeText(text, s, e, 'end');
    ta.setSelectionRange(s + 4, s + 4 + inner.length);
  } else {
    wrapInline(ta, '`', '`', 'code');
  }
  ta.focus();
  dispatchInput(ta);
}

function applyFormat(editor, fmt) {
  const ta = $('[data-editor-input]', editor);
  if (!ta) return;
  ta.focus();
  switch (fmt) {
    case 'bold': wrapInline(ta, '**', '**', '加粗文字'); break;
    case 'italic': wrapInline(ta, '*', '*', '斜体文字'); break;
    case 'strike': wrapInline(ta, '~~', '~~', '删除线文字'); break;
    case 'sup': wrapInline(ta, '^', '^', '上标'); break;
    case 'sub': wrapInline(ta, '~', '~', '下标'); break;
    case 'code': formatCode(ta); break;
    case 'link': wrapInline(ta, '[', '](https://)', '链接文字'); break;
    case 'heading': case 'quote': case 'ul': case 'ol': case 'task': prefixLines(ta, fmt); break;
    case 'hr': {
      const p = ta.selectionStart;
      ta.setRangeText('\n\n---\n\n', p, ta.selectionEnd, 'end');
      ta.setSelectionRange(p + 7, p + 7);
      dispatchInput(ta);
      break;
    }
    case 'table': {
      const table = '| 列 1 | 列 2 |\n| --- | --- |\n| 内容 | 内容 |\n';
      const p = ta.selectionStart;
      const pre = p > 0 && ta.value[p - 1] !== '\n' ? '\n' : '';
      ta.setRangeText(pre + table, p, ta.selectionEnd, 'end');
      ta.setSelectionRange(p + pre.length + 2, p + pre.length + 5);
      dispatchInput(ta);
      break;
    }
    default: break;
  }
  autosizeTextarea(ta);
  updateFormatState(editor);
}

function updateFormatState(editor) {
  const ta = $('[data-editor-input]', editor);
  if (!ta) return;
  const s = ta.selectionStart;
  const e = ta.selectionEnd;
  if (s === null || e === null) return;
  const v = ta.value;
  const around = (b, a) => v.slice(Math.max(0, s - b.length), s) === b && v.slice(e, e + a.length) === a;
  const ls = v.lastIndexOf('\n', s - 1) + 1;
  let le = v.indexOf('\n', s);
  if (le === -1) le = v.length;
  const line = v.slice(ls, le);
  const task = /^\s*-\s\[[ xX]\]\s/.test(line);
  const ul = /^\s*[-*]\s/.test(line) && !task;
  const ol = /^\s*\d+\.\s/.test(line);
  const states = {
    bold: around('**', '**'),
    italic: around('*', '*') && !around('**', '**'),
    strike: around('~~', '~~'),
    sup: around('^', '^'),
    sub: around('~', '~') && !around('~~', '~~'),
    code: around('`', '`'),
    link: v.slice(Math.max(0, s - 1), s) === '[' && (v.slice(e, e + 2) === '](' || (e > s && v.slice(e, e + 1) === ']')),
    quote: /^\s*>\s/.test(line),
    ul, ol, task,
    heading: /^#{1,6}\s/.test(line),
  };
  $$('[data-fmt]', editor).forEach((btn) => {
    btn.classList.toggle('is-active', !!states[btn.dataset.fmt]);
  });
}

function switchEditorTab(editor, tab) {
  const st = editorState(editor);
  st.tab = tab;
  const segmented = $('[data-segmented]', editor);
  if (segmented) segmented.style.setProperty('--seg-index', tab === 'preview' ? '1' : '0');
  $$('[data-editor-tab]', editor).forEach((b) => {
    const on = b.dataset.editorTab === tab;
    b.classList.toggle('is-active', on);
    b.setAttribute('aria-selected', on ? 'true' : 'false');
  });
  const write = $('[data-editor-write]', editor);
  const preview = $('[data-editor-preview]', editor);
  if (write) write.hidden = tab === 'preview';
  if (preview) preview.hidden = tab !== 'preview';
  if (tab === 'preview') loadPreview(editor);
  else {
    const ta = $('[data-editor-input]', editor);
    if (ta) { ta.focus(); autosizeTextarea(ta); }
  }
}

async function fetchPreview(content) {
  const res = await fetch(boot.previewUrl || '/api/preview', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': boot.csrf || '' },
    body: JSON.stringify({ content }),
  });
  let data = null;
  try { data = await res.json(); } catch (e) { /* ignore */ }
  if (!res.ok) throw new Error((data && data.error) || `预览生成失败（${res.status}）`);
  return (data && typeof data.html === 'string') ? data.html : '';
}

// M2: persist memo mutations to the real backend while keeping the M1 optimistic
// animation. Non-fatal: a failure shows an error toast but never breaks the UI.
async function memoPOST(url, payload) {
  const res = await fetch(url, {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': boot.csrf || '' },
    body: JSON.stringify(payload || {}),
  });
  let data = null;
  try { data = await res.json(); } catch (e) { /* ignore */ }
  if (!res.ok) throw new Error((data && data.message) || `操作失败（${res.status}）`);
  return data || {};
}

// Single source of truth for the "real persisted note vs preview-only demo
// card" branch: a card is real only when it is not flagged as demo/local and
// carries a numeric server note id. Every optimistic mutation, toast and
// persistence decision must go through this predicate.
function isRealNote(card) {
  if (!card) return false;
  if (card.dataset.demo === '1' || card.dataset.localNote) return false;
  return !!(card.dataset.noteId && /^\d+$/.test(card.dataset.noteId));
}

async function loadPreview(editor) {
  const ta = $('[data-editor-input]', editor);
  const pane = $('[data-editor-preview]', editor);
  if (!ta || !pane) return;
  const seq = (editor._previewSeq = (editor._previewSeq || 0) + 1);
  const content = ta.value;
  if (!content.trim()) {
    pane.innerHTML = '';
    pane.appendChild(el('p', { class: 'muted-text', text: '还没有内容，切回「写」开始记录吧。' }));
    return;
  }
  pane.classList.add('is-loading');
  pane.setAttribute('aria-busy', 'true');
  try {
    const html = await fetchPreview(content);
    if (seq !== editor._previewSeq) return;
    pane.innerHTML = html || '';
    if (!html.trim()) pane.appendChild(el('p', { class: 'muted-text', text: '还没有内容，切回「写」开始记录吧。' }));
  } catch (err) {
    if (seq !== editor._previewSeq) return;
    pane.innerHTML = '';
    pane.appendChild(el('p', { class: 'field__error', text: err.message || '预览生成失败' }));
  } finally {
    if (seq === editor._previewSeq) {
      pane.classList.remove('is-loading');
      pane.removeAttribute('aria-busy');
    }
  }
}

function resetEditorAfterPublish(editor) {
  const ta = $('[data-editor-input]', editor);
  if (!ta) return;
  ta.value = '';
  ta.style.height = '';
  updateCharCount(editor);
  hideTagSuggest(editor);
  clearEditorImages(editor);
  clearDraft(editor);
  editor.querySelector('[data-draft-state]') && (editor.querySelector('[data-draft-state]').textContent = '');
  if (editor.dataset.mode !== 'inline') {
    setEditorVisibility(editor, 'public');
    if (isMobile()) editor.classList.add('is-collapsed');
    switchEditorTab(editor, 'write');
  }
  updateFormatState(editor);
}

function setPublishState(btn, state) {
  if (!btn) return;
  btn.classList.remove('is-loading', 'is-success');
  btn.disabled = false;
  const use = $('use', btn);
  if (state === 'loading') {
    btn.classList.add('is-loading');
    btn.disabled = true;
    setBtnText(btn, '发布中');
  } else if (state === 'success') {
    btn.classList.add('is-success');
    btn.disabled = true;
    if (use) use.setAttribute('href', '#i-check');
    setBtnText(btn, '已发布');
  } else {
    if (use) use.setAttribute('href', '#i-send');
    setBtnText(btn, '发布');
  }
}

let demoReactionToastShown = false;

function extractTags(text) {
  const out = [];
  const re = /(?:^|\s)#([^\s#]{1,30})/g;
  let m;
  while ((m = re.exec(text))) {
    if (!out.includes(m[1])) out.push(m[1]);
  }
  return out.slice(0, 8);
}

// M3: render the uploaded images into a locally-built card with the SAME
// structure/data attributes as the SSR partial, so a just-published note shows
// its thumbnails immediately and the lightbox works without a page refresh.
function buildCardMedia(images) {
  const box = el('div', { class: `note-card__media note-card__media--n${images.length}`, dataset: { media: '' } });
  images.forEach((im, i) => {
    const tile = el('button', {
      type: 'button', class: 'media-tile',
      style: `--tile-color: ${im.color || '#6750A4'}; aspect-ratio: ${im.width || 4} / ${im.height || 3};`,
      dataset: {
        lightbox: '', src: im.mediumUrl || im.url || '', medium: im.mediumUrl || im.url || '',
        full: im.fullUrl || im.url || '', gif: im.isGif ? '1' : '0', alt: '图片', index: String(i),
      },
      'aria-label': '查看大图：图片',
    },
      el('img', {
        src: im.url || im.preview || '', alt: '图片', loading: 'lazy', decoding: 'async',
        width: String(im.width || 4), height: String(im.height || 3),
      }),
      el('span', { class: 'media-tile__zoom', 'aria-hidden': 'true', html: svgIcon('zoom_in', 'icon icon--sm') })
    );
    if (im.isGif) tile.appendChild(el('span', { class: 'media-tile__gif', 'aria-hidden': 'true', text: 'GIF' }));
    box.appendChild(tile);
  });
  return box;
}

function buildLocalCard(html, raw, visibility, images) {
  const v = boot.viewer || {};
  const vis = visMeta[visibility] || visMeta.public;
  const now = new Date();
  const timeISO = now.toISOString().replace(/\.\d{3}Z$/, 'Z');
  const card = el('article', {
    class: 'note-card is-entering is-pinned-false', id: uid('note'), dataset: {
      noteId: uid('local'), visibility, pinned: '0', owned: '1', raw, actionCount: '4', detailUrl: '',
    },
  });
  card.style.setProperty('--i', '0');

  // Mirror the SSR avatar partial exactly, including the custom avatar image:
  // a freshly published card must not fall back to the initial until reload.
  const avatar = el('span', {
    class: 'avatar avatar--sm' + (v.avatarUrl ? ' avatar--img' : ''),
    style: `--avatar-color: ${v.color || '#6750A4'}`, 'aria-hidden': 'true',
  },
    v.avatarUrl ? el('img', {
      class: 'avatar__img', src: v.avatarUrl, alt: '', width: '48', height: '48', loading: 'lazy', decoding: 'async',
    }) : null,
    el('span', { class: 'avatar__initial', text: v.initial || '?' })
  );

  // v3.27 #57: TWO-LINE head (same shape as SSR cards). Line 1 = name +
  // title/owner badge + @handle; line 2 = time + visibility + pin. Right = one ⋮.
  const titleChip = v.titleName ? titleChipNode({ name: v.titleName, color: v.titleColor }) : null;
  const nameLine = el('div', { class: 'note-card__meta-line note-card__meta-line--name' },
    el('a', { class: 'note-card__name', href: '/u/' + encodeURIComponent(v.username || ''), text: v.displayName || v.username || '' }),
    titleChip,
    v.isOwner ? el('span', { class: 'owner-badge', title: '站长', 'aria-label': '站长', html: `${svgIcon('admin_panel_settings', 'icon icon--xs')}<span>站长</span>` }) : null,
    el('span', { class: 'note-card__handle', text: '@' + (v.username || '') })
  );
  const subLine = el('div', { class: 'note-card__meta-line note-card__meta-line--sub' },
    el('a', { class: 'note-card__time', href: '#', title: now.toLocaleString() }, el('time', { datetime: timeISO, text: '刚刚' })),
    el('span', { class: `vis-tag vis-tag--${visibility}`, html: `${svgIcon(vis.icon, 'icon icon--xs')}<span>${vis.label}</span>` }),
    el('a', { class: 'pin-tag pin-tag--marker', href: '#', title: '已置顶', 'aria-label': '已置顶，打开笔记', hidden: true, html: `${svgIcon('pin_fill', 'icon icon--xs')}<span>置顶</span>` })
  );
  const moreId = 'note-menu-' + card.id;
  const menu = el('div', { class: 'menu note-card__menu', id: moreId, dataset: { noteMenu: '' }, role: 'menu', hidden: true },
    el('button', { type: 'button', class: 'menu__item', role: 'menuitem', dataset: { action: 'copy', url: '#' }, html: `${svgIcon('link', 'icon icon--sm')}<span>复制链接</span>` }),
    el('button', { type: 'button', class: 'menu__item', role: 'menuitem', dataset: { action: 'edit' }, html: `${svgIcon('edit', 'icon icon--sm')}<span>编辑</span>` }),
    el('button', { type: 'button', class: 'menu__item', role: 'menuitem', dataset: { action: 'pin' }, 'aria-pressed': 'false', html: `<span class="pin-ico">${svgIcon('pin', 'icon icon--sm')}</span><span class="menu__label">置顶</span>` }),
    el('button', { type: 'button', class: 'menu__item menu__item--danger', role: 'menuitem', dataset: { action: 'delete' }, html: `${svgIcon('delete', 'icon icon--sm')}<span>删除</span>` })
  );
  const head = el('header', { class: 'note-card__head' },
    el('div', { class: 'note-card__author' },
      el('a', { class: 'note-card__avatar-link', href: '/u/' + encodeURIComponent(v.username || ''), 'aria-label': `查看 ${v.displayName || v.username || ''} 的主页` }, avatar),
      el('div', { class: 'note-card__meta' }, nameLine, subLine)
    ),
    el('div', { class: 'note-card__actions' },
      el('div', { class: 'note-card__more-wrap' },
        el('button', { type: 'button', class: 'icon-btn icon-btn--sm note-card__more', dataset: { noteMore: '' }, 'aria-label': '更多操作', 'aria-haspopup': 'menu', 'aria-expanded': 'false', 'aria-controls': moreId, html: svgIcon('more_vert') }),
        menu
      )
    )
  );

  const content = el('div', { class: 'note-card__content markdown-body', dataset: { noteContent: '' } });
  content.innerHTML = html;
  const bodyWrap = el('div', { class: 'note-card__body', dataset: { noteBody: '' } }, content);
  card.append(head, bodyWrap);
  // M3: media sits between the body and tags, matching the SSR card order.
  if (images && images.length) card.appendChild(buildCardMedia(images));

  syncCardTags(card, raw);
  const reactions = el('div', { class: 'reactions', dataset: { reactions: '' } },
    el('button', { type: 'button', class: 'reaction-add', dataset: { action: 'add-reaction' }, 'aria-label': '添加表情反应', title: '添加表情反应', html: svgIcon('add_reaction') })
  );
  card.appendChild(el('footer', { class: 'note-card__foot' }, reactions));
  return card;
}

function makeFoldable(card) {
  const body = $('[data-note-body]', card);
  const raw = card.dataset.raw || '';
  if (!body) return;
  const lines = raw.split('\n').filter((l) => l.trim() !== '').length;
  const chars = Array.from(raw).length;
  const oldBtn = $('.note-card__fold-btn', body);
  if (oldBtn) oldBtn.remove();
  body.classList.remove('is-foldable', 'is-expanded');
  if (lines > 12 || chars > 600) {
    body.classList.add('is-foldable');
    const btn = el('button', { type: 'button', class: 'note-card__fold-btn', dataset: { action: 'fold' }, 'aria-expanded': 'false', html: `${svgIcon('expand_more', 'icon icon--sm')}展开全文` });
    body.appendChild(btn);
  }
}

function syncCardTags(card, raw) {
  if (!card) return;
  const tags = extractTags(raw);
  let box = $('.note-card__tags', card);
  if (!tags.length) {
    if (box) box.remove();
    return;
  }
  if (!box) {
    box = el('div', { class: 'note-card__tags' });
    const foot = $('.note-card__foot', card);
    if (foot) card.insertBefore(box, foot);
    else card.appendChild(box);
  }
  box.textContent = '';
  tags.forEach((t) => {
    const link = el('a', { class: 'tag-chip', href: '/search?tag=' + encodeURIComponent(t), html: `${svgIcon('tag', 'icon icon--xs')}<span></span>` });
    link.querySelector('span').textContent = t;
    box.appendChild(link);
  });
}

function setCardVisibility(card, visibility) {
  if (!card) return;
  const vis = visMeta[visibility] || visMeta.public;
  card.dataset.visibility = visibility;
  const tag = $('.vis-tag', card);
  if (tag) {
    tag.className = `vis-tag vis-tag--${visibility}`;
    tag.title = vis.label;
    tag.innerHTML = `${svgIcon(vis.icon, 'icon icon--xs')}<span>${vis.label}</span>`;
  }
}

function cancelInlineEditor(card) {
  if (!card) return;
  const ed = $('[data-editor]', card);
  if (ed) clearDraft(ed);
  const slot = $('.editor-slot', card);
  if (slot) slot.remove();
  card.classList.remove('is-editing');
}

function openInlineEditor(card) {
  if (!card || card.classList.contains('is-editing')) return;
  $$('.note-card.is-editing').forEach((c) => { if (c !== card) cancelInlineEditor(c); });
  const tpl = document.getElementById('inline-editor-template');
  if (!tpl) return;
  const frag = tpl.content.cloneNode(true);
  const editor = frag.querySelector('[data-editor]');
  if (!editor) return;
  editor.dataset.mode = 'inline';
  const slot = el('div', { class: 'editor-slot' }, editor);
  card.appendChild(slot);
  card.classList.add('is-editing');
  const st = editorState(editor);
  st.editingCard = card;
  const ta = $('[data-editor-input]', editor);
  ta.value = card.dataset.raw || '';
  const vis = card.dataset.visibility || 'public';
  const cancelBtn = $('[data-editor-cancel]', editor);
  if (cancelBtn) cancelBtn.hidden = false;
  setEditorVisibility(editor, vis);
  // M5 offline draft: a saved per-memo draft wins over the card's server text.
  const savedDraft = readDraft(editor);
  if (savedDraft && savedDraft.content && savedDraft.content.trim()) {
    ta.value = savedDraft.content;
    if (savedDraft.vis) setEditorVisibility(editor, savedDraft.vis);
    const label = $('[data-draft-state]', editor);
    if (label) { label.textContent = '已恢复未保存的草稿'; cancelBtn && (cancelBtn.hidden = false); }
  }
  updateCharCount(editor);
  autosizeTextarea(ta);
  editor.classList.remove('is-collapsed');
  requestAnimationFrame(() => {
    ta.focus();
    try { ta.setSelectionRange(ta.value.length, ta.value.length); } catch (e) { /* ignore */ }
  });
}

function closeInlineEditor(editor) {
  const st = editorState(editor);
  const card = st.editingCard || editor.closest('.note-card');
  if (card) cancelInlineEditor(card);
  st.editingCard = null;
}

async function publishEditor(editor) {
  const ta = $('[data-editor-input]', editor);
  const btn = $('[data-publish]', editor);
  if (!ta || !btn || btn.disabled) return;
  const content = ta.value.trim();
  const st = editorState(editor);
  if (!content) {
    editor.classList.remove('is-shake');
    void editor.offsetWidth;
    editor.classList.add('is-shake');
    toast('写点什么再发布吧', 'warning');
    ta.focus();
    return;
  }
  if (Array.from(content).length > 10000) {
    toast('正文不能超过 10000 个字符', 'error');
    return;
  }
  hideTagSuggest(editor);
  setPublishState(btn, 'loading');
  try {
    const html = await fetchPreview(content);
    await new Promise((resolve) => setTimeout(resolve, reduceMotion() ? 120 : 420));
    const noteId = st.editingCard ? st.editingCard.dataset.noteId : null;
    const isReal = isRealNote(st.editingCard);
    // M3: only successfully uploaded images (with a server key) are bound.
    const imageKeys = editorImages.filter((im) => im.key).map((im) => im.key);
    // M2: real notes persist; locally-created demo cards keep preview-only behaviour.
    if (isReal) {
      try {
        await memoPOST('/memo/' + encodeURIComponent(noteId) + '/edit', { content, visibility: st.vis || 'public', imageKeys });
      } catch (err) {
        setPublishState(btn, 'idle');
        toast(navigator.onLine === false ? '当前离线：草稿已保存在本机，联网后再保存' : (err.message || '保存失败，请稍后重试'), 'error');
        return;
      }
    }
    if (st.editingCard) {
      const card = st.editingCard;
      const contentEl = $('[data-note-content]', card);
      if (contentEl) contentEl.innerHTML = html;
      card.dataset.raw = content;
      const timeEl = $('.note-card__time time', card);
      if (timeEl) { timeEl.textContent = '刚刚'; timeEl.setAttribute('datetime', new Date().toISOString()); }
      // Keep the card's visibility badge and tag chips in sync with the edit
      // immediately (previously only the data attribute changed until reload).
      setCardVisibility(card, st.vis || 'public');
      syncCardTags(card, content);
      makeFoldable(card);
      setPublishState(btn, 'success');
      await new Promise((resolve) => setTimeout(resolve, reduceMotion() ? 80 : 560));
      closeInlineEditor(editor);
      setPublishState(btn, 'idle');
      toast(isReal ? '已保存' : '演示模式：编辑已在页面预览，刷新后不会保存', isReal ? 'success' : 'info');
      return;
    }
    // M2: persist the new note first so the card can carry its real id.
    let saved = null;
    if (boot.viewer) {
      try {
        saved = await memoPOST('/memo/new', { content, visibility: st.vis || 'public', imageKeys });
      } catch (err) {
        setPublishState(btn, 'idle');
        toast(navigator.onLine === false ? '当前离线：草稿已保存在本机，联网后再发布' : (err.message || '发布失败，请稍后重试'), 'error');
        return;
      }
    }
    // New note: insert optimistic preview card at the top of today's group.
    setEditorVisibility(editor, st.vis || 'public');
    const card = buildLocalCard(html, content, st.vis || 'public', editorImages.filter((im) => im.key));
    if (saved && saved.id) {
      card.dataset.noteId = String(saved.id);
      card.id = 'note-' + saved.id;
      card.dataset.detailUrl = '/m/' + saved.id;
      const ta = $('.note-card__time', card);
      if (ta) { ta.href = '/m/' + saved.id; }
      const copyBtn = $('[data-action="copy"]', card);
      if (copyBtn) copyBtn.dataset.url = '/m/' + saved.id;
      const marker = $('.pin-tag--marker', card);
      if (marker) marker.href = '/m/' + saved.id;
    }
    const timeline = document.getElementById('timeline');
    if (timeline) {
      const empty = $('.empty-state', timeline);
      if (empty) empty.remove();
      let group = $$('.tl-group', timeline)[0];
      const todayLabelEl = group ? $('.tl-group__label', group) : null;
      if (!group || !todayLabelEl || todayLabelEl.textContent.trim() !== '今天') {
        const now = new Date();
        const weekday = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'][now.getDay()];
        const newGroup = el('section', { class: 'tl-group', dataset: { dateGroup: 'today' } },
          el('h2', { class: 'tl-group__head' },
            el('span', { class: 'tl-group__label', text: '今天' }),
            el('span', { class: 'tl-group__weekday', text: weekday })
          ),
          el('div', { class: 'tl-group__notes' })
        );
        const firstGroup = $('.tl-group', timeline);
        if (firstGroup) timeline.insertBefore(newGroup, firstGroup);
        else timeline.insertBefore(newGroup, $('.timeline__end', timeline) || null);
        group = newGroup;
      }
      const notesBox = $('.tl-group__notes', group);
      if (notesBox) notesBox.insertBefore(card, notesBox.firstChild);
      // v3.28 #58: park this fresh card's ⋮ menu under <body> too, so it is
      // positioned against the viewport (not the card's contain/transform box).
      portalNoteMenus(card);
      if (reduceMotion()) card.classList.remove('is-entering');
      else {
        card.addEventListener('animationend', () => card.classList.remove('is-entering'), { once: true });
        setTimeout(() => card.classList.remove('is-entering'), 900);
      }
      editor.classList.remove('is-shake');
    }
    setPublishState(btn, 'success');
    await new Promise((resolve) => setTimeout(resolve, reduceMotion() ? 80 : 620));
    resetEditorAfterPublish(editor);
    setPublishState(btn, 'idle');
    const real = isRealNote(card);
    toast(real ? '笔记已发布' : '演示模式：已在新卡片中预览，刷新后不会保存', real ? 'success' : 'info');
  } catch (err) {
    setPublishState(btn, 'idle');
    toast(navigator.onLine === false ? '当前离线：草稿已保存在本机，联网后再发布' : (err.message || '发布失败，请稍后重试'), 'error');
  }
}

let editorsMqBound = false;
function initEditors() {
  $$('[data-editor]').forEach((editor) => {
    if (!bindOnce(editor, 'Editor')) return;
    if (editor.dataset.mode !== 'inline') editor.classList.toggle('is-collapsed', isMobile());
    // M5 offline draft: restore a previously saved local draft into a fresh
    // (empty) editor and reflect the offline state in the title-row label.
    const ta0 = $('[data-editor-input]', editor);
    if (ta0 && !ta0.value.trim()) {
      const d = readDraft(editor);
      if (d && d.content && d.content.trim()) {
        ta0.value = d.content;
        if (d.vis) setEditorVisibility(editor, d.vis);
        const label = $('[data-draft-state]', editor);
        if (label) label.textContent = '已恢复上次草稿';
      } else {
        draftLabel(editor);
      }
    }
    updateCharCount(editor);
    const ta = $('[data-editor-input]', editor);
    if (ta) { autosizeTextarea(ta); updateFormatState(editor); }
  });
  if (window.matchMedia && !editorsMqBound) {
    editorsMqBound = true;
    const mq = window.matchMedia('(max-width: 599px)');
    const onChange = () => {
      if (!mq.matches) $$('[data-editor]').forEach((e) => e.classList.remove('is-collapsed'));
    };
    if (mq.addEventListener) mq.addEventListener('change', onChange);
    else if (mq.addListener) mq.addListener(onChange);
  }
}

/* v3.21 #52 image button + v3.25/3.26 #56 removability + M3 real upload.
   Each entry: { key, preview, url, mediumUrl, fullUrl, isGif, uploading }.
   Guests get local preview only; logged-in users upload immediately so a
   publish can bind the returned keys. */
const MAX_EDITOR_IMAGES = 4;
let editorImages = [];
function renderEditorImages(editor) {
  const box = $('[data-editor-images]', editor);
  if (!box) return;
  box.innerHTML = '';
  editorImages.forEach((im, i) => {
    const remove = el('button', {
      type: 'button', class: 'editor__image-remove', dataset: { editorImageRemove: String(i) },
      'aria-label': `删除第 ${i + 1} 张图片`, title: '删除图片', html: svgIcon('close', 'icon icon--sm'),
    });
    const img = el('img', { src: im.preview, alt: '图片预览', loading: 'lazy', decoding: 'async' });
    const fig = el('figure', {
      class: 'editor__image' + (im.uploading ? ' is-uploading' : ''),
      dataset: { editorImageKey: im.key || '' },
    }, img, remove);
    if (im.uploading) fig.appendChild(el('span', { class: 'editor__image-progress', 'aria-hidden': 'true' }));
    if (im.isGif) fig.appendChild(el('span', { class: 'editor__image-gif', 'aria-hidden': 'true', text: 'GIF' }));
    box.appendChild(fig);
  });
  box.hidden = editorImages.length === 0;
}
function clearEditorImages(editor) {
  // Uploaded images that were never published are left to the server's 24h
  // pending reaper; here we only release local object URLs.
  editorImages.forEach((im) => { if (im.local) { try { URL.revokeObjectURL(im.preview); } catch (e) {} } });
  editorImages = [];
  renderEditorImages(editor);
}
// #56 — 120ms shrink/fade before releasing the slot (instant in reduced motion).
// If an uploaded image is removed before publishing, tell the server so files
// and quota are released immediately.
function removeEditorImage(editor, index, tile) {
  if (index < 0 || index >= editorImages.length) return;
  const finish = async () => {
    const im = editorImages[index];
    editorImages.splice(index, 1);
    renderEditorImages(editor);
    if (im && im.key && boot.viewer) {
      try { await memoPOST('/media/' + encodeURIComponent(im.key) + '/delete', {}); } catch (e) { /* reaper is the backstop */ }
    } else if (im && im.local) {
      try { URL.revokeObjectURL(im.preview); } catch (e) {}
    }
    const box = $('[data-editor-images]', editor);
    if (box) {
      const btn = $('[data-editor-image]', editor);
      const next = box.querySelectorAll('.editor__image-remove')[Math.min(index, editorImages.length - 1)];
      const target = next || btn;
      if (target && target.focus) target.focus();
    }
  };
  if (reduceMotion() || !tile) { finish(); return; }
  tile.classList.add('is-removing');
  let done = false;
  const once = () => { if (done) return; done = true; finish(); };
  tile.addEventListener('transitionend', once, { once: true });
  setTimeout(once, 170);
}

// Front-end pre-compression: long edge ≤2048, WebP target ≤1.5MB (GIF ≤5MB
// kept as-is so animation survives). Falls back to the original blob on any
// browser that cannot encode WebP; the server validates again regardless.
async function compressImageFile(file) {
  if (file.type === 'image/gif') return file;
  try {
    const bitmap = await createImageBitmap(file);
    const long = Math.max(bitmap.width, bitmap.height);
    const scale = long > 2048 ? 2048 / long : 1;
    const w = Math.max(1, Math.round(bitmap.width * scale));
    const h = Math.max(1, Math.round(bitmap.height * scale));
    const canvas = document.createElement('canvas');
    canvas.width = w; canvas.height = h;
    const ctx = canvas.getContext('2d');
    ctx.drawImage(bitmap, 0, 0, w, h);
    if (typeof bitmap.close === 'function') bitmap.close();
    let blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/webp', 0.82));
    if (!blob) return file;
    let q = 0.82;
    while (blob.size > 1.5 * 1024 * 1024 && q > 0.5) {
      q -= 0.12;
      blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/webp', q));
    }
    if (blob.size > 10 * 1024 * 1024) return file;
    return new File([blob], (file.name || 'image').replace(/\.[^.]+$/, '') + '.webp', { type: 'image/webp' });
  } catch (e) {
    return file;
  }
}

async function uploadEditorFiles(editor, files) {
  const room = MAX_EDITOR_IMAGES - editorImages.length;
  const picked = Array.from(files).filter((f) => f && f.type.startsWith('image/')).slice(0, Math.max(0, room));
  if (!picked.length) {
    if (editorImages.length >= MAX_EDITOR_IMAGES) toast(`最多添加 ${MAX_EDITOR_IMAGES} 张图片`, 'warning', 2000);
    return;
  }
  // Local preview with object URLs first (no blank frame), then swap to the
  // server thumb when the upload completes.
  const placeholders = picked.map((file) => ({
    key: '', local: true, file: file, preview: URL.createObjectURL(file), url: '', mediumUrl: '',
    fullUrl: '', isGif: file.type === 'image/gif', uploading: true,
  }));
  editorImages = editorImages.concat(placeholders);
  renderEditorImages(editor);
  if (!boot.viewer) {
    // M1 preview site: local preview only, no persistence (SPEC §7 M1).
    placeholders.forEach((p) => { p.uploading = false; });
    renderEditorImages(editor);
    toast('演示模式：图片仅在本页预览，登录后 M3 会真实上传', 'info');
    return;
  }
  const visibility = $('[data-editor-visibility]', editor)?.value || 'public';
  for (const ph of placeholders) {
    try {
      const file = await compressImageFile(ph.file);
      const form = new FormData();
      form.append('images', file, file.name || 'image.webp');
      if (visibility !== 'public') form.append('visibility', visibility);
      const res = await fetch('/media/upload', {
        method: 'POST', credentials: 'same-origin',
        headers: { 'X-CSRF-Token': boot.csrf || '' }, body: form,
      });
      let data = null;
      try { data = await res.json(); } catch (e) { /* ignore */ }
      if (!res.ok || !data || !data.ok || !data.images || !data.images.length) {
        throw new Error((data && data.message) || `上传失败（${res.status}）`);
      }
      const im = data.images[0];
      if (ph.local) { try { URL.revokeObjectURL(ph.preview); } catch (e) {} }
      ph.local = false; ph.uploading = false; ph.key = im.key;
      ph.preview = im.url; ph.url = im.url; ph.mediumUrl = im.mediumUrl;
      ph.fullUrl = im.fullUrl; ph.isGif = !!im.isGif;
      // Keep the server-reported geometry + placeholder colour so a freshly
      // published card can render the same media grid as SSR (no refresh).
      ph.width = im.width; ph.height = im.height; ph.color = im.color;
      renderEditorImages(editor);
    } catch (err) {
      const idx = editorImages.indexOf(ph);
      if (idx >= 0) editorImages.splice(idx, 1);
      if (ph.local) { try { URL.revokeObjectURL(ph.preview); } catch (e) {} }
      renderEditorImages(editor);
      toast(err.message || '图片上传失败', 'error');
    }
  }
}

document.addEventListener('change', (e) => {
  const file = e.target.closest?.('[data-editor-file]');
  if (!file || !file.files) return;
  const editor = file.closest('[data-editor]');
  if (!editor) return;
  const room = MAX_EDITOR_IMAGES - editorImages.length;
  const picked = Array.from(file.files).filter((f) => f.type.startsWith('image/')).slice(0, Math.max(0, room));
  if (picked.length) {
    uploadEditorFiles(editor, picked);
  } else if (editorImages.length >= MAX_EDITOR_IMAGES) {
    toast(`最多添加 ${MAX_EDITOR_IMAGES} 张图片`, 'warning', 2000);
  }
  file.value = '';
});

// M3: paste & drag-drop into the editor share the same upload path.
document.addEventListener('paste', (e) => {
  const ta = e.target.closest?.('[data-editor-input]');
  if (!ta) return;
  const editor = ta.closest('[data-editor]');
  if (!editor || !e.clipboardData || !e.clipboardData.files) return;
  const files = Array.from(e.clipboardData.files).filter((f) => f.type.startsWith('image/'));
  if (!files.length) return;
  e.preventDefault();
  uploadEditorFiles(editor, files);
});
document.addEventListener('dragover', (e) => {
  const editor = e.target.closest?.('[data-editor]');
  if (editor && e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) e.preventDefault();
});
document.addEventListener('drop', (e) => {
  const editor = e.target.closest?.('[data-editor]');
  if (!editor || !e.dataTransfer || !e.dataTransfer.files) return;
  const files = Array.from(e.dataTransfer.files).filter((f) => f.type.startsWith('image/'));
  if (!files.length) return;
  e.preventDefault();
  uploadEditorFiles(editor, files);
});

// Delegated editor events
document.addEventListener('input', (e) => {
  const ta = e.target.closest?.('[data-editor-input]');
  if (!ta) return;
  const editor = ta.closest('[data-editor]');
  if (!editor) return;
  updateCharCount(editor);
  autosizeTextarea(ta);
  updateTagSuggest(editor);
  updateFormatState(editor);
  writeDraft(editor);
  draftLabel(editor);
});

document.addEventListener('keyup', (e) => {
  const ta = e.target.closest?.('[data-editor-input]');
  if (ta) updateFormatState(ta.closest('[data-editor]'));
});
document.addEventListener('selectionchange', () => {
  const ae = document.activeElement;
  if (ae && ae.matches?.('[data-editor-input]')) {
    const editor = ae.closest('[data-editor]');
    if (editor) {
      updateFormatState(editor);
      updateTagSuggest(editor);
    }
  }
});

document.addEventListener('click', (e) => {
  const target = e.target;
  if (!(target instanceof Element)) return;

  // Tag suggestion insert
  const tagBtn = target.closest('[data-tag-insert]');
  if (tagBtn) {
    const editor = tagBtn.closest('[data-editor]');
    if (editor) insertTag(editor, tagBtn.dataset.tagInsert);
    return;
  }

  const editor = target.closest('[data-editor]');
  if (editor) {
    // #56 — remove a preview image (mouse / keyboard both fire `click`).
    const rmBtn = target.closest('[data-editor-image-remove]');
    if (rmBtn) {
      e.preventDefault();
      const tile = rmBtn.closest('.editor__image');
      removeEditorImage(editor, Number(rmBtn.dataset.editorImageRemove), tile);
      return;
    }
    if (target.closest('[data-editor-expand]')) {
      editor.classList.remove('is-collapsed');
      const ta = $('[data-editor-input]', editor);
      if (ta) requestAnimationFrame(() => ta.focus());
      return;
    }
    if (target.closest('[data-editor-collapse]')) {
      if (editor.dataset.mode === 'inline') { closeInlineEditor(editor); return; }
      editor.classList.add('is-collapsed');
      return;
    }
    const tabBtn = target.closest('[data-editor-tab]');
    if (tabBtn) { switchEditorTab(editor, tabBtn.dataset.editorTab); return; }

    const fmtBtn = target.closest('[data-fmt]');
    if (fmtBtn) { applyFormat(editor, fmtBtn.dataset.fmt); return; }

    // v3.21 #52: image button — local preview + demo toast (M1, max 4).
    if (target.closest('[data-editor-image]')) {
      const file = $('[data-editor-file]', editor);
      if (file) file.click();
      return;
    }

    // Visibility picker
    const visBtn = target.closest('[data-vis-btn]');
    const visMenu = $('[data-vis-menu]', editor);
    if (visBtn && visMenu) {
      const willOpen = visMenu.hidden;
      visMenu.hidden = !willOpen;
      visBtn.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
      closeAllMenus(visMenu);
      return;
    }
    const visItem = target.closest('[data-vis]');
    if (visItem && visMenu && editor.contains(visItem)) {
      setEditorVisibility(editor, visItem.dataset.vis);
      visMenu.hidden = true;
      const vb = $('[data-vis-btn]', editor);
      if (vb) { vb.setAttribute('aria-expanded', 'false'); vb.focus(); }
      return;
    }

    // More menu
    const moreBtn = target.closest('[data-editor-more]');
    const moreMenu = $('[data-more-menu]', editor);
    if (moreBtn && moreMenu) {
      const willOpen = moreMenu.hidden;
      moreMenu.hidden = !willOpen;
      moreBtn.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
      closeAllMenus(moreMenu);
      return;
    }
    if (target.closest('[data-editor-discard]')) {
      const ta = $('[data-editor-input]', editor);
      if (ta) { ta.value = ''; ta.style.height = ''; }
      if (moreMenu) moreMenu.hidden = true;
      const mb = $('[data-editor-more]', editor);
      if (mb) mb.setAttribute('aria-expanded', 'false');
      if (editor.dataset.mode === 'inline') { closeInlineEditor(editor); }
      else {
        resetEditorAfterPublish(editor);
        editor.classList.add('is-collapsed');
      }
      toast('已丢弃草稿', 'info', 1800);
      return;
    }
    if (target.closest('[data-editor-cancel]')) {
      closeInlineEditor(editor);
      return;
    }
    if (target.closest('[data-publish]')) {
      publishEditor(editor);
      return;
    }
    // click inside editor but outside menus closes open menus
    if (!target.closest('.vis-picker') && visMenu && !visMenu.hidden) {
      visMenu.hidden = true;
      const vb = $('[data-vis-btn]', editor);
      if (vb) vb.setAttribute('aria-expanded', 'false');
    }
    if (!target.closest('.more-wrap') && moreMenu && !moreMenu.hidden) {
      moreMenu.hidden = true;
      const mb = $('[data-editor-more]', editor);
      if (mb) mb.setAttribute('aria-expanded', 'false');
    }
    return;
  }

  // Outside click closes editor popovers
  if (!target.closest('.vis-picker')) {
    $$('[data-vis-menu]').forEach((m) => {
      if (!m.hidden) {
        m.hidden = true;
        const b = m.parentElement?.querySelector('[data-vis-btn]');
        if (b) b.setAttribute('aria-expanded', 'false');
      }
    });
  }
  if (!target.closest('.more-wrap')) {
    $$('[data-more-menu]').forEach((m) => {
      if (!m.hidden) {
        m.hidden = true;
        const b = m.closest('[data-editor]')?.querySelector('[data-editor-more]');
        if (b) b.setAttribute('aria-expanded', 'false');
      }
    });
  }
});

function closeAllMenus(except) {
  $$('[data-vis-menu], [data-more-menu]').forEach((m) => {
    if (m === except) return;
    if (!m.hidden) {
      m.hidden = true;
      const editor = m.closest('[data-editor]');
      if (editor) {
        const vb = $('[data-vis-btn]', editor);
        if (vb) vb.setAttribute('aria-expanded', 'false');
        const mb = $('[data-editor-more]', editor);
        if (mb) mb.setAttribute('aria-expanded', 'false');
      }
    }
  });
}

/* ==========================================================================
   Notes: copy / pin / delete / fold / edit / reactions
   ========================================================================== */
async function copyText(text) {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch (e) { /* fall through */ }
  try {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.position = 'fixed';
    ta.style.top = '-1000px';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand('copy');
    ta.remove();
    return ok;
  } catch (e) {
    return false;
  }
}

function absoluteUrl(url) {
  // Absolute links (copy link, share, …) always use the configured app_url (SPEC 3.10),
  // never a request-Host fallback.
  const base = String(boot.appUrl || '').replace(/\/+$/, '');
  if (!base) return url;
  try {
    return new URL(url, base + '/').href;
  } catch (e) {
    return url;
  }
}

function flipReorder(container, mutate) {
  if (reduceMotion()) { mutate(); return; }
  const cards = $$('.note-card, .tl-group', container).filter((n) => n.offsetParent !== null);
  const first = new Map();
  cards.forEach((c) => first.set(c, c.getBoundingClientRect()));
  mutate();
  cards.forEach((c) => {
    if (!c.isConnected) return;
    const prev = first.get(c);
    const next = c.getBoundingClientRect();
    const dx = prev.left - next.left;
    const dy = prev.top - next.top;
    if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5) return;
    c.animate(
      [{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'translate(0, 0)' }],
      { duration: 360, easing: 'cubic-bezier(0.2, 0, 0, 1)' }
    );
  });
}

async function togglePin(card, btn) {
  const pinned = btn.getAttribute('aria-pressed') === 'true';
  const next = !pinned;
  const noteId = card.dataset.noteId;
  if (isRealNote(card)) {
    try {
      await memoPOST('/memo/' + encodeURIComponent(noteId) + '/pin', {});
    } catch (err) {
      toast(err.message || '操作失败', 'error');
      return;
    }
  }
  btn.setAttribute('aria-pressed', next ? 'true' : 'false');
  btn.classList.toggle('is-active', next);
  btn.dataset.tooltip = next ? '取消置顶' : '置顶';
  btn.setAttribute('aria-label', next ? '取消置顶' : '置顶');
  const ico = $('.pin-ico', btn);
  if (ico) {
    ico.innerHTML = next ? svgIcon('pin_fill') : svgIcon('pin');
    if (!reduceMotion()) {
      ico.classList.remove('is-spinning');
      void ico.offsetWidth;
      ico.classList.add('is-spinning');
      setTimeout(() => ico.classList.remove('is-spinning'), 460);
    }
  }
  // v3.26 #17: keep the menu item's label + selected state in sync too.
  const label = $('.menu__label', btn);
  if (label) label.textContent = next ? '取消置顶' : '置顶';
  btn.classList.toggle('is-selected', next);
  // Reflect the always-on pin marker in the card head without a repaint.
  const marker = $('.pin-tag--marker', card);
  if (marker) marker.hidden = !next;
  card.dataset.pinned = next ? '1' : '0';
  card.classList.toggle('is-pinned', next);
  const list = card.closest('.tl-group__notes') || card.parentElement;
  if (list) {
    flipReorder(list, () => {
      if (next) {
        // Move to top of its date group, after already-pinned cards.
        const pinnedCards = $$('.note-card', list).filter((c) => c !== card && c.dataset.pinned === '1');
        const anchor = pinnedCards.length ? pinnedCards[pinnedCards.length - 1].nextSibling : list.firstChild;
        list.insertBefore(card, anchor);
      }
    });
  }
  toast(isRealNote(card) ? (next ? '已置顶' : '已取消置顶') : '演示模式：置顶仅在本页预览，刷新后不会保存', 'info', 2400);
}

function reactionGuestAllowed() {
  if (boot.viewer) return true;
  return boot.allowAnonReactions !== false;
}

function reactionToastOnce(card) {
  // v0.20.2: only uninstalled preview / local demo cards are preview-only;
  // real notes persist through POST /memo/{id}/react and must never be told
  // they reacted in demo mode.
  if (isRealNote(card) || demoReactionToastShown) return;
  demoReactionToastShown = true;
  toast('演示模式：表情反应仅在本页预览，不会写入数据库', 'info', 2600);
}

function animateReactionPill(pill) {
  if (!pill || reduceMotion()) return;
  pill.classList.remove('is-bouncing');
  void pill.offsetWidth;
  pill.classList.add('is-bouncing');
  setTimeout(() => pill.classList.remove('is-bouncing'), 520);
  const countEl = $('.reaction-pill__count', pill);
  if (countEl) {
    countEl.classList.remove('is-rolling');
    void countEl.offsetWidth;
    countEl.classList.add('is-rolling');
    setTimeout(() => countEl.classList.remove('is-rolling'), 320);
  }
}

function clearReactionLeaving(pill) {
  delete pill.dataset.leaving;
  pill.style.transition = '';
  pill.style.transform = '';
  pill.style.opacity = '';
  pill.style.pointerEvents = '';
}

function leaveReactionPill(pill, removeNow) {
  pill.dataset.leaving = '1';
  pill.style.pointerEvents = 'none';
  if (reduceMotion()) {
    pill.style.transition = 'none';
    pill.style.opacity = '0';
    if (removeNow) pill.remove();
    return;
  }
  pill.style.transition = 'transform 180ms ease, opacity 180ms ease';
  pill.style.transform = 'scale(0.6)';
  pill.style.opacity = '0';
  if (removeNow) setTimeout(() => pill.remove(), 180);
}

function restoreReactionPill(pill, prev) {
  clearReactionLeaving(pill);
  if (prev && prev.created) { pill.remove(); return; }
  const state = prev || { active: false, count: 0 };
  setPillState(pill, state.active, state.count);
  pill.classList.remove('is-bouncing');
  const countEl = $('.reaction-pill__count', pill);
  if (countEl) countEl.classList.remove('is-rolling');
}

// M2: persist a reaction toggle for real notes. The pill stays pending until
// the server answers (serialising rapid clicks on the same pill); success
// reconciles aria-pressed/count with the server, failure rolls the optimistic
// UI back and shows an error toast instead of silently diverging.
function persistReaction(pill, active) {
  const card = pill.closest('.note-card');
  const noteId = card && card.dataset.noteId;
  if (!isRealNote(card)) return;
  const prev = pill._reactionPrev || null;
  pill.dataset.pending = '1';
  memoPOST('/memo/' + encodeURIComponent(noteId) + '/react', { emoji: pill.dataset.emoji })
    .then((data) => {
      delete pill.dataset.pending;
      delete pill._reactionPrev;
      if (!pill.isConnected) return;
      const nextActive = data && typeof data.active === 'boolean' ? data.active : active;
      const nextCount = data && typeof data.count === 'number'
        ? data.count
        : (parseInt(pill.dataset.count || '0', 10) || 0);
      if (nextCount <= 0) { pill.remove(); return; }
      clearReactionLeaving(pill);
      setPillState(pill, nextActive, nextCount);
    })
    .catch((err) => {
      delete pill.dataset.pending;
      delete pill._reactionPrev;
      if (!pill.isConnected) return;
      restoreReactionPill(pill, prev);
      const offline = navigator.onLine === false;
      toast(offline ? '当前离线：表情反应未保存，请稍后重试' : ((err && err.message) || '表情反应保存失败，请稍后重试'), 'error');
    });
}

function setPillState(pill, active, count) {
  pill.setAttribute('aria-pressed', active ? 'true' : 'false');
  pill.dataset.count = String(count);
  pill.setAttribute('aria-label', `${pill.dataset.emoji || ''} ${count} 个反应`);
  const countEl = $('.reaction-pill__count', pill);
  if (countEl) countEl.textContent = String(count);
}

function toggleReactionPill(pill) {
  if (!reactionGuestAllowed()) {
    toast('站长已关闭匿名表情反应，登录后即可使用', 'info');
    return;
  }
  if (pill.dataset.pending === '1' || pill.dataset.leaving === '1') return;
  const card = pill.closest('.note-card');
  const active = pill.getAttribute('aria-pressed') === 'true';
  let count = parseInt(pill.dataset.count || '0', 10) || 0;
  pill._reactionPrev = { active, count };
  if (active) {
    count = Math.max(0, count - 1);
    // v0.20.2: persist BEFORE any removal — removing the last pill used to
    // return early without calling the API, so the reaction came back after
    // a reload. persistReaction needs the pill still attached to its card.
    persistReaction(pill, false);
    if (count === 0) {
      // Real notes stay in the DOM (invisible) until the server confirms, so
      // a failed request can restore the pill without losing its place.
      leaveReactionPill(pill, !isRealNote(card));
      reactionToastOnce(card);
      return;
    }
    setPillState(pill, false, count);
  } else {
    count += 1;
    setPillState(pill, true, count);
    persistReaction(pill, true);
  }
  animateReactionPill(pill);
  reactionToastOnce(card);
}

let openReactionPicker = null;

function closeReactionPicker() {
  if (openReactionPicker) {
    const { picker, btn } = openReactionPicker;
    picker.remove();
    if (btn) btn.setAttribute('aria-expanded', 'false');
    openReactionPicker = null;
  }
}

function showReactionPicker(btn) {
  if (!reactionGuestAllowed()) {
    toast('站长已关闭匿名表情反应，登录后即可使用', 'info');
    return;
  }
  const reactions = btn.closest('.reactions');
  if (!reactions) return;
  if (openReactionPicker && openReactionPicker.btn === btn) { closeReactionPicker(); return; }
  closeReactionPicker();
  const emojis = Array.isArray(boot.emojis) ? boot.emojis : [];
  const picker = el('div', { class: 'reaction-picker', role: 'menu', 'aria-label': '选择表情' });
  emojis.slice(0, 24).forEach((emoji, i) => {
    const existing = $$('.reaction-pill', reactions).find((p) => p.dataset.emoji === emoji);
    const item = el('button', {
      type: 'button', class: 'reaction-picker__item' + (existing && existing.getAttribute('aria-pressed') === 'true' ? ' is-selected' : ''),
      role: 'menuitem', 'aria-label': `添加表情 ${emoji}`, dataset: { emoji }, style: `--i:${i}`,
      text: emoji,
    });
    item.addEventListener('click', () => {
      handlePickReaction(reactions, emoji);
      closeReactionPicker();
    });
    picker.appendChild(item);
  });
  reactions.style.position = 'relative';
  reactions.appendChild(picker);
  btn.setAttribute('aria-expanded', 'true');
  // Clamp horizontally within viewport.
  requestAnimationFrame(() => {
    const rect = picker.getBoundingClientRect();
    if (rect.right > window.innerWidth - 10) {
      picker.style.left = 'auto';
      picker.style.right = '0';
    }
    if (rect.left < 10) {
      picker.style.left = '0';
      picker.style.right = 'auto';
    }
  });
  openReactionPicker = { picker, btn };
}

function handlePickReaction(reactions, emoji) {
  const existing = $$('.reaction-pill', reactions).find((p) => p.dataset.emoji === emoji);
  if (existing) {
    toggleReactionPill(existing);
    return;
  }
  const addBtn = $('.reaction-add', reactions);
  const pill = el('button', {
    type: 'button', class: 'reaction-pill is-new', dataset: { emoji, count: '1' }, 'aria-pressed': 'true',
    'aria-label': `${emoji} 1 个反应`,
  },
    el('span', { class: 'reaction-pill__emoji', text: emoji }),
    el('span', { class: 'reaction-pill__count', text: '1' })
  );
  pill._reactionPrev = { active: false, count: 0, created: true };
  if (addBtn) reactions.insertBefore(pill, addBtn);
  else reactions.appendChild(pill);
  animateReactionPill(pill);
  reactionToastOnce(pill.closest('.note-card'));
  persistReaction(pill, true);
}

function initReactions() {
  // The DOM is the source of truth; just backfill data-count from the label.
  $$('.reaction-pill').forEach((p) => {
    if (!p.dataset.count) p.dataset.count = $('.reaction-pill__count', p)?.textContent || '0';
  });
}

function confirmDialog({ title = '确认操作', message = '', confirmText = '确认', cancelText = '取消', danger = false, icon = null }) {
  return new Promise((resolve) => {
    const dialog = el('dialog', { class: 'dialog', 'aria-labelledby': 'jotty-confirm-title' });
    const titleId = 'jotty-confirm-title';
    const iconName = icon || (danger ? 'warning' : 'info');
    const closeBtn = el('button', { type: 'button', class: 'icon-btn icon-btn--sm', 'aria-label': '关闭', html: svgIcon('close') });
    const cancelBtn = el('button', { type: 'button', class: 'btn btn--text', text: cancelText });
    const okBtn = el('button', { type: 'button', class: `btn ${danger ? 'btn--danger' : 'btn--filled'}`, html: `${svgIcon(danger ? 'delete' : 'check', 'icon icon--sm')}${confirmText}` });
    const msg = el('p', { class: 'dialog__msg' });
    msg.textContent = message;
    const surface = el('div', { class: `dialog__surface${danger ? ' dialog__surface--danger' : ''}` },
      el('header', { class: 'dialog__head' },
        el('h2', { class: 'dialog__title', id: titleId }, el('span', { html: svgIcon(iconName, 'icon icon--sm') }), el('span', { text: title })),
        closeBtn
      ),
      msg,
      el('footer', { class: 'dialog__foot' }, cancelBtn, okBtn)
    );
    dialog.appendChild(surface);
    document.body.appendChild(dialog);
    let settled = false;
    const finish = (val) => {
      if (settled) return;
      settled = true;
      resolve(val);
      try { dialog.close(); } catch (e) { /* ignore */ }
      setTimeout(() => dialog.remove(), 60);
    };
    closeBtn.addEventListener('click', () => finish(false));
    cancelBtn.addEventListener('click', () => finish(false));
    okBtn.addEventListener('click', () => finish(true));
    dialog.addEventListener('cancel', (e) => { e.preventDefault(); finish(false); });
    dialog.addEventListener('click', (e) => { if (e.target === dialog) finish(false); });
    dialog.showModal();
    setTimeout(() => okBtn.focus(), 30);
  });
}

function promptDialog({ title = '输入', message = '', label = '', inputType = 'text', placeholder = '', value = '', min = null, max = null, confirmText = '确定' }) {
  return new Promise((resolve) => {
    const dialog = el('dialog', { class: 'dialog', 'aria-labelledby': 'jotty-prompt-title' });
    const closeBtn = el('button', { type: 'button', class: 'icon-btn icon-btn--sm', 'aria-label': '关闭', html: svgIcon('close') });
    const input = el('input', { class: 'text-input', type: inputType, placeholder, value: value || '', autocomplete: 'off' });
    if (min !== null) input.min = String(min);
    if (max !== null) input.max = String(max);
    const msg = el('p', { class: 'muted-text' });
    msg.textContent = message;
    const cancelBtn = el('button', { type: 'button', class: 'btn btn--text', text: '取消' });
    const okBtn = el('button', { type: 'button', class: 'btn btn--filled', html: `${svgIcon('check', 'icon icon--sm')}${confirmText}` });
    const fieldLabel = el('span', { class: 'field__label' });
    fieldLabel.textContent = label;
    const surface = el('div', { class: 'dialog__surface' },
      el('header', { class: 'dialog__head' },
        el('h2', { class: 'dialog__title', id: 'jotty-prompt-title' }, el('span', { html: svgIcon('tune', 'icon icon--sm') }), el('span', { text: title })),
        closeBtn
      ),
      msg,
      el('label', { class: 'field' }, fieldLabel, input),
      el('footer', { class: 'dialog__foot' }, cancelBtn, okBtn)
    );
    dialog.appendChild(surface);
    document.body.appendChild(dialog);
    let settled = false;
    const finish = (val) => {
      if (settled) return;
      settled = true;
      resolve(val);
      try { dialog.close(); } catch (e) { /* ignore */ }
      setTimeout(() => dialog.remove(), 60);
    };
    closeBtn.addEventListener('click', () => finish(null));
    cancelBtn.addEventListener('click', () => finish(null));
    okBtn.addEventListener('click', () => finish(input.value.trim()));
    input.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); finish(input.value.trim()); } });
    dialog.addEventListener('cancel', (e) => { e.preventDefault(); finish(null); });
    dialog.addEventListener('click', (e) => { if (e.target === dialog) finish(null); });
    dialog.showModal();
    setTimeout(() => { input.focus(); input.select?.(); }, 40);
  });
}

function showTempPasswordDialog(username, password) {
  return new Promise((resolve) => {
    const dialog = el('dialog', { class: 'dialog', 'aria-labelledby': 'jotty-temp-title' });
    const closeBtn = el('button', { type: 'button', class: 'icon-btn icon-btn--sm', 'aria-label': '关闭', html: svgIcon('close') });
    const code = el('code', { class: 'temp-password' });
    code.textContent = password;
    const copyBtn = el('button', { type: 'button', class: 'btn btn--tonal btn--sm', html: `${svgIcon('copy', 'icon icon--sm')}复制密码` });
    copyBtn.addEventListener('click', async () => {
      const ok = await copyText(password);
      toast(ok ? '临时密码已复制' : '复制失败，请手动选择复制', ok ? 'success' : 'error');
    });
    const okBtn = el('button', { type: 'button', class: 'btn btn--filled', text: '我已记下' });
    const msg = el('p');
    msg.textContent = `已为 ${username} 生成一次性临时密码，该成员下次登录时必须修改密码。关闭后将无法再次查看此密码。`;
    dialog.appendChild(el('div', { class: 'dialog__surface' },
      el('header', { class: 'dialog__head' },
        el('h2', { class: 'dialog__title', id: 'jotty-temp-title' }, el('span', { html: svgIcon('key', 'icon icon--sm') }), el('span', { text: '重置密码' })),
        closeBtn
      ),
      msg,
      el('div', { class: 'temp-password-row' }, code, copyBtn),
      el('footer', { class: 'dialog__foot' }, okBtn)
    ));
    document.body.appendChild(dialog);
    let settled = false;
    const finish = () => {
      if (settled) return;
      settled = true;
      resolve();
      try { dialog.close(); } catch (e) { /* ignore */ }
      setTimeout(() => dialog.remove(), 60);
    };
    closeBtn.addEventListener('click', finish);
    okBtn.addEventListener('click', finish);
    dialog.addEventListener('cancel', (e) => { e.preventDefault(); finish(); });
    dialog.showModal();
    setTimeout(() => okBtn.focus(), 30);
  });
}

document.addEventListener('click', async (e) => {
  const target = e.target;
  if (!(target instanceof Element)) return;

  // Close reaction picker when clicking outside it.
  if (openReactionPicker && !target.closest('.reaction-picker') && !target.closest('[data-action="add-reaction"]')) {
    closeReactionPicker();
  }

  // Reaction pill click (both server-rendered and optimistic cards)
  const pillEl = target.closest('.reaction-pill');
  if (pillEl) {
    toggleReactionPill(pillEl);
    return;
  }

  const actionEl = target.closest('[data-action]');
  if (!actionEl) return;
  const action = actionEl.dataset.action;

  if (action === 'add-reaction') {
    e.preventDefault();
    showReactionPicker(actionEl);
    return;
  }

  // v3.28 #58: the ⋮ menu is portaled to <body>, so closest('.note-card') is
  // null for its items; resolve via the card id captured at portal time.
  const card = cardForActionEl(actionEl);

  if (action === 'copy') {
    e.preventDefault();
    const url = absoluteUrl(actionEl.dataset.url || window.location.href);
    const ok = await copyText(url);
    if (ok) {
      actionEl.classList.add('is-copied');
      const prevTip = actionEl.dataset.tooltip;
      actionEl.dataset.tooltip = '已复制';
      setTimeout(() => {
        actionEl.classList.remove('is-copied');
        if (prevTip !== undefined) actionEl.dataset.tooltip = prevTip;
      }, 1500);
      toast('链接已复制到剪贴板', 'success', 2000);
    } else {
      toast('复制失败，请手动复制地址栏链接', 'error');
    }
    return;
  }

  if (!card) return;

  if (action === 'fold') {
    const body = $('[data-note-body]', card);
    if (!body) return;
    const expanded = body.classList.toggle('is-expanded');
    actionEl.setAttribute('aria-expanded', expanded ? 'true' : 'false');
    setBtnText(actionEl, expanded ? '收起全文' : '展开全文');
    return;
  }

  if (action === 'edit') {
    e.preventDefault();
    openInlineEditor(card);
    return;
  }

  if (action === 'pin') {
    e.preventDefault();
    togglePin(card, actionEl);
    return;
  }

  if (action === 'delete') {
    e.preventDefault();
    const isAdmin = !!card.closest('[data-admin-notes]');
    const ok = await confirmDialog({
      title: '删除这条笔记？',
      message: isAdmin
        ? '删除后笔记会移入回收站（保留 7 天，可在后台「回收站」恢复或彻底删除）；本次删除会写入操作日志。'
        : '删除后笔记会移入回收站，7 天内可在「账户设置 → 回收站」恢复或彻底删除。',
      confirmText: '移入回收站',
      danger: true,
    });
    if (!ok) return;
    const noteId = card.dataset.noteId;
    if (isRealNote(card)) {
      try {
        await memoPOST('/memo/' + encodeURIComponent(noteId) + '/delete', {});
      } catch (err) {
        toast(err.message || '删除失败，请稍后重试', 'error');
        return;
      }
    }
    const list = card.parentElement;
    const cards = list ? $$('.note-card', list).filter((c) => c !== card) : [];
    const first = new Map();
    cards.forEach((c) => first.set(c, c.getBoundingClientRect()));
    if (reduceMotion()) {
      card.remove();
    } else {
      card.classList.add('is-leaving');
      card.addEventListener('animationend', () => {
        card.remove();
        cards.forEach((c) => {
          if (!c.isConnected) return;
          const prev = first.get(c);
          const next = c.getBoundingClientRect();
          const dy = prev.top - next.top;
          if (Math.abs(dy) < 0.5) return;
          c.animate([{ transform: `translateY(${dy}px)` }, { transform: 'translateY(0)' }], { duration: 320, easing: 'cubic-bezier(0.2, 0, 0, 1)' });
        });
      }, { once: true });
      setTimeout(() => { if (card.isConnected) card.remove(); }, 380);
    }
    toast(isRealNote(card) ? '已移入回收站，7 天内可恢复' : '演示模式：笔记未真正删除（M2 接入真实删除）', 'info');
    return;
  }
});

/* ==========================================================================
   Lightbox
   ========================================================================== */
const lightbox = {
  root: null,
  img: null,
  stage: null,
  caption: null,
  count: null,
  prev: null,
  next: null,
  tiles: [],
  index: 0,
  scrollY: null,
  scale: 1,
  tx: 0,
  ty: 0,
  dragging: false,
  moved: false,
  startX: 0,
  startY: 0,
  baseTx: 0,
  baseTy: 0,
};

// M3: swap medium → full once zoomed; preload offscreen so there is no flash.
function lbEnsureFull() {
  if (lightbox.fullLoaded || !lightbox.img || !lightbox.currentFull) return;
  lightbox.fullLoaded = true;
  const pre = new Image();
  pre.src = lightbox.currentFull;
  const apply = () => { if (lightbox.img) lightbox.img.src = lightbox.currentFull; };
  if (pre.complete) apply();
  else { pre.onload = apply; pre.onerror = () => { lightbox.fullLoaded = false; }; }
}

function lbApplyTransform(animate = false) {
  if (!lightbox.img) return;
  if (lightbox.scale > 1 && !lightbox.currentIsGif) lbEnsureFull();
  // jotty-motion: will-change only while actually zoomed, on the element that
  // really transforms. Never leave it pinned on the stage at rest.
  lightbox.img.style.willChange = lightbox.scale > 1 ? 'transform' : '';
  lightbox.img.style.transition = animate && !reduceMotion() ? 'transform 160ms cubic-bezier(0.2, 0, 0, 1)' : 'none';
  lightbox.img.style.transform = `translate(${lightbox.tx}px, ${lightbox.ty}px) scale(${lightbox.scale})`;
}

function lbResetView() {
  lightbox.scale = 1;
  lightbox.tx = 0;
  lightbox.ty = 0;
  lbApplyTransform(false);
}

function lbShow(index) {
  const { tiles } = lightbox;
  if (!tiles.length) return;
  lightbox.index = (index + tiles.length) % tiles.length;
  const tile = tiles[lightbox.index];
  // M3: open with medium (or the thumb for GIFs), and load full only when the
  // user zooms/plays — never a blank frame between the two.
  const medium = tile.dataset.medium || tile.dataset.src || $('img', tile)?.src || '';
  const full = tile.dataset.full || tile.dataset.src || medium;
  const isGif = tile.dataset.gif === '1';
  const alt = tile.dataset.alt || $('img', tile)?.alt || '';
  lightbox.currentFull = full;
  lightbox.currentMedium = medium;
  lightbox.currentIsGif = isGif;
  lightbox.fullLoaded = false;
  lightbox.img.src = medium;
  lightbox.img.alt = alt;
  const playBtn = $('[data-lightbox-play]', lightbox.root);
  if (playBtn) playBtn.hidden = !isGif;
  lightbox.caption.textContent = alt;
  lightbox.count.textContent = `${lightbox.index + 1} / ${tiles.length}`;
  const multiple = tiles.length > 1;
  lightbox.prev.hidden = !multiple;
  lightbox.next.hidden = !multiple;
  lbResetView();
}

function initLightbox() {
  const root = $('[data-lightbox-root]');
  if (!root) return;
  lightbox.root = root;
  lightbox.img = $('[data-lightbox-img]', root);
  lightbox.stage = $('[data-lightbox-stage]', root);
  lightbox.caption = $('[data-lightbox-caption]', root);
  lightbox.count = $('[data-lightbox-count]', root);
  lightbox.prev = $('[data-lightbox-prev]', root);
  lightbox.next = $('[data-lightbox-next]', root);

  const close = () => closeLightbox();
  root.addEventListener('click', (e) => {
    const t = e.target;
    if (t.closest('[data-lightbox-close]')) close();
    else if (t.closest('[data-lightbox-prev]')) lbShow(lightbox.index - 1);
    else if (t.closest('[data-lightbox-next]')) lbShow(lightbox.index + 1);
    else if (t.closest('[data-lightbox-play]') && lightbox.currentFull) {
      // M3: GIF playback loads the animated original on demand.
      lightbox.img.src = lightbox.currentFull;
      lightbox.fullLoaded = true;
      $('[data-lightbox-play]', lightbox.root)?.setAttribute('disabled', '');
    }
  });
  $('[data-lightbox-zoomin]', root)?.addEventListener('click', () => {
    lightbox.scale = Math.min(4, +(lightbox.scale + 0.5).toFixed(2));
    lbApplyTransform(true);
  });
  $('[data-lightbox-zoomout]', root)?.addEventListener('click', () => {
    lightbox.scale = Math.max(1, +(lightbox.scale - 0.5).toFixed(2));
    if (lightbox.scale === 1) { lightbox.tx = 0; lightbox.ty = 0; }
    lbApplyTransform(true);
  });

  // Wheel zoom
  lightbox.stage.addEventListener('wheel', (e) => {
    e.preventDefault();
    const delta = e.deltaY < 0 ? 0.25 : -0.25;
    lightbox.scale = Math.min(4, Math.max(1, +(lightbox.scale + delta).toFixed(2)));
    if (lightbox.scale === 1) { lightbox.tx = 0; lightbox.ty = 0; }
    lbApplyTransform(false);
  }, { passive: false });

  // Double click toggles zoom
  lightbox.stage.addEventListener('dblclick', (e) => {
    e.preventDefault();
    lightbox.scale = lightbox.scale > 1 ? 1 : 2;
    if (lightbox.scale === 1) { lightbox.tx = 0; lightbox.ty = 0; }
    lbApplyTransform(true);
  });

  // Pointer drag to pan when zoomed
  lightbox.stage.addEventListener('pointerdown', (e) => {
    if (e.button !== 0) return;
    lightbox.dragging = true;
    lightbox.moved = false;
    lightbox.startX = e.clientX;
    lightbox.startY = e.clientY;
    lightbox.baseTx = lightbox.tx;
    lightbox.baseTy = lightbox.ty;
    try { lightbox.stage.setPointerCapture(e.pointerId); } catch (err) { /* ignore */ }
    lightbox.stage.classList.add('is-dragging');
  });
  lightbox.stage.addEventListener('pointermove', (e) => {
    if (!lightbox.dragging) return;
    const dx = e.clientX - lightbox.startX;
    const dy = e.clientY - lightbox.startY;
    if (Math.abs(dx) > 4 || Math.abs(dy) > 4) lightbox.moved = true;
    if (lightbox.scale > 1) {
      lightbox.tx = lightbox.baseTx + dx;
      lightbox.ty = lightbox.baseTy + dy;
      lbApplyTransform(false);
    }
  });
  const endDrag = () => {
    if (!lightbox.dragging) return;
    lightbox.dragging = false;
    lightbox.stage.classList.remove('is-dragging');
  };
  lightbox.stage.addEventListener('pointerup', endDrag);
  lightbox.stage.addEventListener('pointercancel', endDrag);
}

// v0.20.1 — modal scroll lock must target the root scroller (html), never
// <body>. With html{overflow-x:clip} in place, body{overflow:hidden} turns
// <body> into its own scroll container; the desktop sidebar (position:sticky;
// top:0; height:100dvh) then sticks to <body> at document top instead of the
// viewport, so after scrolling down and opening the lightbox its logo/search/
// calendar slid off-screen and the identity row landed mid-screen. Locking
// html keeps the same scroller and offset; scrollbar-gutter:stable prevents a
// width jump, and the saved offset is restored if a browser drops it.
function setLightboxScrollLock(lock) {
  const root = document.documentElement;
  if (lock) {
    lightbox.scrollY = window.scrollY || 0;
    root.classList.add('is-scroll-locked');
    if ((window.scrollY || 0) !== lightbox.scrollY) window.scrollTo(0, lightbox.scrollY);
    return;
  }
  const y = lightbox.scrollY;
  lightbox.scrollY = null;
  root.classList.remove('is-scroll-locked');
  if (y != null && (window.scrollY || 0) !== y) {
    const prev = root.style.scrollBehavior;
    root.style.scrollBehavior = 'auto';
    window.scrollTo(0, y);
    root.style.scrollBehavior = prev;
  }
}

function openLightbox(tile) {
  if (!lightbox.root) return;
  const container = tile.closest('[data-media]') || tile.parentElement;
  const tiles = $$('.media-tile', container);
  lightbox.tiles = tiles;
  const index = Math.max(0, tiles.indexOf(tile));
  // No whole-page View Transition here: it snapshots the document (breaking the
  // sticky 100dvh rail into half height) and composites a full-screen blur while
  // zooming. The backdrop + image fade in locally instead — no page repaint.
  lightbox.root.hidden = false;
  lightbox.root.setAttribute('aria-hidden', 'false');
  setLightboxScrollLock(true);
  lbShow(index);
  closeReactionPicker();
  $('[data-lightbox-close]', lightbox.root)?.focus?.();
}

function closeLightbox() {
  const root = lightbox.root;
  if (!root || root.hidden) return;
  const finish = () => {
    root.hidden = true;
    root.setAttribute('aria-hidden', 'true');
    root.classList.remove('is-closing');
    setLightboxScrollLock(false);
    lightbox.img.removeAttribute('src');
    lightbox.img.style.transform = '';
    lightbox.img.style.willChange = '';
    lightbox.img.style.transition = '';
    lightbox.tiles = [];
    lightbox.scale = 1;
    lightbox.tx = 0;
    lightbox.ty = 0;
  };
  if (reduceMotion()) { finish(); return; }
  root.classList.add('is-closing');
  setTimeout(finish, 190);
}

function initMedia() {
  document.addEventListener('click', (e) => {
    const target = e.target;
    if (!(target instanceof Element)) return;
    const tile = target.closest('.media-tile');
    if (tile && !tile.closest('.lightbox')) {
      e.preventDefault();
      openLightbox(tile);
    }
  });
}

function handleGlobalKeys(e) {
  // Lightbox keys
  if (lightbox.root && !lightbox.root.hidden) {
    if (e.key === 'Escape') { e.preventDefault(); closeLightbox(); return; }
    if (e.key === 'ArrowLeft') { e.preventDefault(); lbShow(lightbox.index - 1); return; }
    if (e.key === 'ArrowRight') { e.preventDefault(); lbShow(lightbox.index + 1); return; }
    if (e.key === '+' || e.key === '=') { e.preventDefault(); lightbox.scale = Math.min(4, lightbox.scale + 0.5); lbApplyTransform(true); return; }
    if (e.key === '-' || e.key === '_') { e.preventDefault(); lightbox.scale = Math.max(1, lightbox.scale - 0.5); if (lightbox.scale === 1) { lightbox.tx = 0; lightbox.ty = 0; } lbApplyTransform(true); return; }
  }
  if (e.key === 'Escape') {
    closeReactionPicker();
    hideAllTagSuggest();
    return;
  }
  const target = e.target;
  const inField = target instanceof Element && (target.closest('input, textarea, select, [contenteditable="true"]') || target.closest('[data-editor-input]'));
  const modalOpen = !!$('dialog[open]');

  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'b' && !modalOpen) {
    const ta = target.closest?.('[data-editor-input]');
    if (ta) { e.preventDefault(); applyFormat(ta.closest('[data-editor]'), 'bold'); return; }
  }
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'i' && !modalOpen) {
    const ta = target.closest?.('[data-editor-input]');
    if (ta) { e.preventDefault(); applyFormat(ta.closest('[data-editor]'), 'italic'); return; }
  }
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter' && !modalOpen) {
    const ta = target.closest?.('[data-editor-input]') || $('[data-editor] [data-editor-input]');
    if (ta) { e.preventDefault(); publishEditor(ta.closest('[data-editor]')); return; }
  }
  if (inField || modalOpen || e.ctrlKey || e.metaKey || e.altKey) return;

  if (e.key === 'n' || e.key === 'N') {
    const editor = $('[data-editor]');
    if (!editor) return;
    e.preventDefault();
    editor.classList.remove('is-collapsed');
    if (editor.scrollIntoView) editor.scrollIntoView({ behavior: reduceMotion() ? 'auto' : 'smooth', block: 'center' });
    const ta = $('[data-editor-input]', editor);
    if (ta) setTimeout(() => ta.focus(), reduceMotion() ? 0 : 180);
    return;
  }
  if (e.key === '/') {
    // v3.20: the only search entry is the sidebar search box. On tablet/mobile
    // it lives in a drawer, so open the drawer first, then focus the input.
    const input = $('[data-sidebar-input]');
    if (!input) return;
    const sidebar = $('[data-sidebar]');
    if (sidebar && window.matchMedia('(max-width: 1023px)').matches) {
      const opener = $('[data-sidebar-open]');
      if (opener && !sidebar.classList.contains('is-open')) opener.click();
    }
    e.preventDefault();
    setTimeout(() => { input.focus(); input.select?.(); }, 40);
  }
}

function hideAllTagSuggest() {
  $$('[data-tag-suggest]').forEach((box) => { box.hidden = true; });
}

/* ==========================================================================
   Rail compose & hash focus
   ========================================================================== */
function initCompose() {
  $$('[data-rail-compose]').forEach((link) => {
    if (!bindOnce(link, 'Compose')) return;
    link.addEventListener('click', (e) => {
      const editor = $('[data-editor]');
      if (!editor) return; // navigate home
      e.preventDefault();
      editor.classList.remove('is-collapsed');
      if (editor.scrollIntoView) editor.scrollIntoView({ behavior: reduceMotion() ? 'auto' : 'smooth', block: 'center' });
      const ta = $('[data-editor-input]', editor);
      if (ta) setTimeout(() => ta.focus(), reduceMotion() ? 0 : 160);
    });
  });
  if (window.location.hash === '#editor') {
    const editor = $('[data-editor]');
    if (editor) {
      editor.classList.remove('is-collapsed');
      setTimeout(() => $('[data-editor-input]', editor)?.focus(), 120);
    }
  }
}

/* ==========================================================================
   Heatmap
   ========================================================================== */
let heatDocBound = false;
function initHeatmaps() {
  $$('[data-heatmap] .heatmap').forEach((grid) => {
    if (!bindOnce(grid, 'Heatmap')) return;
    const cells = $$('.heat-cell', grid);
    cells.forEach((cell, i) => {
      const col = Math.floor(i / 7);
      cell.style.setProperty('--hc', String(col));
    });
    const start = () => grid.setAttribute('data-animate', '');
    if ('IntersectionObserver' in window && !reduceMotion()) {
      const io = new IntersectionObserver((entries) => {
        entries.forEach((entry) => {
          if (entry.isIntersecting) { start(); io.disconnect(); }
        });
      }, { threshold: 0.05 });
      io.observe(grid);
    } else {
      start();
    }
    grid.addEventListener('click', (e) => {
      const cell = e.target.closest?.('.heat-cell[data-heat-date]');
      if (!cell) return;
      if (cell.tagName === 'A') return; // native navigation
      const count = parseInt(cell.dataset.count || '0', 10);
      if (count <= 0) return;
      const date = cell.dataset.heatDate;
      if (date) window.location.href = `${window.location.pathname}?date=${encodeURIComponent(date)}`;
    });
  });

  const scroller = $('[data-heatmap]');
  if (scroller) scroller.addEventListener('scroll', () => { const t = $('[data-heat-tooltip]'); if (t) t.hidden = true; }, { passive: true });
  if (heatDocBound) return;
  heatDocBound = true;
  const tip = () => $('[data-heat-tooltip]');
  const show = (cell) => {
    const t = tip();
    if (!t) return;
    const text = cell.dataset.heatTip;
    if (!text) return;
    t.textContent = text;
    t.hidden = false;
    const rect = cell.getBoundingClientRect();
    const tipRect = t.getBoundingClientRect();
    let left = rect.left + rect.width / 2 - tipRect.width / 2;
    left = Math.max(8, Math.min(window.innerWidth - tipRect.width - 8, left));
    let top = rect.top - tipRect.height - 8;
    if (top < 8) top = rect.bottom + 8;
    t.style.left = `${left}px`;
    t.style.top = `${top}px`;
  };
  const hide = () => { const t = tip(); if (t) t.hidden = true; };
  document.addEventListener('mouseover', (e) => {
    const cell = e.target.closest?.('.heat-cell[data-heat-tip]');
    if (cell) show(cell);
  });
  document.addEventListener('mouseout', (e) => {
    const cell = e.target.closest?.('.heat-cell[data-heat-tip]');
    if (cell) hide();
  });
  document.addEventListener('focusin', (e) => {
    const cell = e.target.closest?.('.heat-cell[data-heat-tip]');
    if (cell) show(cell);
  });
  document.addEventListener('focusout', (e) => {
    const cell = e.target.closest?.('.heat-cell[data-heat-tip]');
    if (cell) hide();
  });
  window.addEventListener('scroll', hide, { passive: true });
}

/* ==========================================================================
   Settings page
   ========================================================================== */
function titleChipNode(title) {
  const chip = document.createElement('span');
  const c = title && title.color && /^[a-z]+$/.test(title.color) ? title.color : 'auto';
  chip.className = 'title-chip title-chip--' + c;
  chip.title = '头衔：' + title.name;
  chip.setAttribute('aria-label', '头衔：' + title.name);
  chip.textContent = title.name;
  return chip;
}

// v0.17.0-m1: refresh the profile preview and the sidebar identity menu chip
// right after a title change, without a full reload.
function renderProfileTitle(title) {
  ['[data-profile-title]', '[data-menu-title]'].forEach((sel) => {
    $$(sel).forEach((slot) => {
      slot.textContent = '';
      if (!title) { slot.hidden = true; return; }
      slot.appendChild(titleChipNode(title));
      slot.hidden = false;
    });
  });
  if (boot.viewer) boot.viewer.title = title ? { id: title.id, name: title.name, color: title.color } : null;
}

function initSettings() {
  const wear = $('[data-title-wear]');
  if (wear && bindOnce(wear, 'TitleWear')) {
    wear.addEventListener('click', async (e) => {
      const btn = e.target.closest('.title-option');
      if (!btn || btn.classList.contains('is-active') || btn.getAttribute('aria-busy') === 'true') return;
      const titleId = btn.dataset.titleId || '0';
      const csrf = wear.dataset.csrf || boot.csrf || '';
      if (!csrf) { toast('页面令牌缺失，请刷新页面后重试', 'error'); return; }
      btn.setAttribute('aria-busy', 'true');
      try {
        const res = await fetch('/settings/title', {
          method: 'POST', credentials: 'same-origin',
          headers: {
            'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8',
            'X-CSRF-Token': csrf,
            'X-Requested-With': 'fetch',
            Accept: 'application/json',
          },
          body: new URLSearchParams({ _csrf: csrf, title_id: titleId }).toString(),
        });
        let data = null;
        try { data = await res.json(); } catch (err) { /* ignore */ }
        if (!res.ok || !data || data.ok !== true) throw new Error((data && data.message) || '保存失败，请稍后重试');
        const applied = String(data.titleId || 0);
        $$('.title-option', wear).forEach((b) => {
          const on = (b.dataset.titleId || '0') === applied;
          b.classList.toggle('is-active', on);
          b.setAttribute('aria-checked', on ? 'true' : 'false');
        });
        const active = $('.title-option.is-active', wear);
        if (active && !reduceMotion()) {
          active.classList.add('is-popping');
          setTimeout(() => active.classList.remove('is-popping'), 480);
        }
        const title = data.title || null;
        const current = $('[data-current-title]');
        if (current) current.textContent = title ? title.name : '不显示';
        renderProfileTitle(title);
        toast(data.message || '头衔已更新', 'success');
      } catch (err) {
        toast(err.message || '保存失败，请稍后重试', 'error');
      } finally {
        btn.removeAttribute('aria-busy');
      }
    });
  }
  const avatarUpload = $('[data-avatar-upload]');
  const avatarInput = $('[data-avatar-input]');
  if (avatarUpload && bindOnce(avatarUpload, 'AvatarUpload')) avatarUpload.addEventListener('click', () => {
    if (avatarInput) avatarInput.click();
  });
  if (avatarInput && bindOnce(avatarInput, 'AvatarInput')) avatarInput.addEventListener('change', async (e) => {
    const file = e.target.files && e.target.files[0];
    e.target.value = '';
    if (!file) return;
    avatarUpload?.setAttribute('disabled', '');
    try {
      const form = new FormData();
      form.append('image', file, file.name || 'avatar');
      const res = await fetch('/avatar/upload', {
        method: 'POST', credentials: 'same-origin',
        headers: { 'X-CSRF-Token': boot.csrf || '' }, body: form,
      });
      let data = null;
      try { data = await res.json(); } catch (err) { /* ignore */ }
      if (!res.ok || !data || !data.ok) throw new Error((data && data.message) || '头像上传失败');
      refreshAllAvatars(data.url);
      toast('头像已更新', 'success');
    } catch (err) {
      toast(err.message || '头像上传失败', 'error');
    } finally {
      avatarUpload?.removeAttribute('disabled');
    }
  });
  const avatarReset = $('[data-avatar-reset]');
  if (avatarReset && bindOnce(avatarReset, 'AvatarReset')) avatarReset.addEventListener('click', async () => {
    avatarReset.setAttribute('disabled', '');
    try {
      const res = await fetch('/avatar/reset', {
        method: 'POST', credentials: 'same-origin',
        headers: { 'X-CSRF-Token': boot.csrf || '' },
      });
      let data = null;
      try { data = await res.json(); } catch (err) { /* ignore */ }
      if (!res.ok || !data || !data.ok) throw new Error((data && data.message) || '恢复默认失败');
      refreshAllAvatars('');
      toast('已恢复默认头像', 'success');
    } catch (err) {
      toast(err.message || '恢复默认失败', 'error');
    } finally {
      avatarReset.removeAttribute('disabled');
    }
  });
}

// M3: after upload/reset, swap every avatar image/initial in the current
// document in place — no full reload, no blank frame. A failed image load
// hides itself so the stable-colour initial is revealed as the fallback.
function refreshAllAvatars(url) {
  $$('.avatar').forEach((wrap) => {
    const img = $('.avatar__img', wrap);
    const initial = $('.avatar__initial', wrap);
    if (url) {
      wrap.classList.add('avatar--img');
      if (img) img.src = url;
      else if (initial) {
        const node = document.createElement('img');
        node.className = 'avatar__img';
        node.src = url; node.alt = ''; node.width = 48; node.height = 48;
        node.loading = 'lazy'; node.decoding = 'async';
        node.addEventListener('error', () => { wrap.classList.remove('avatar--img'); node.remove(); }, { once: true });
        wrap.insertBefore(node, initial);
      }
    } else {
      wrap.classList.remove('avatar--img');
      if (img) img.remove();
    }
  });
  if (boot.viewer) boot.viewer.avatarUrl = url || '';
}

/* ==========================================================================
   Admin pages
   ========================================================================== */
function submitHiddenForm(formId, values) {
  const form = document.getElementById(formId);
  if (!form) return;
  for (const [k, v] of Object.entries(values)) {
    let input = form.querySelector(`input[name="${k}"]`);
    if (!input) {
      input = document.createElement('input');
      input.type = 'hidden';
      input.name = k;
      form.appendChild(input);
    }
    input.value = v === null || v === undefined ? '' : String(v);
  }
  form.submit();
}

function initAdminMembers() {
  const root = $('[data-members-root]');
  if (!root || !bindOnce(root, 'Members')) return;
  const titlesDialog = $('[data-member-titles-dialog]');
  let activeRow = null;

  root.addEventListener('click', async (e) => {
    const btn = e.target.closest('[data-member-action]');
    if (!btn || btn.disabled) return;
    const row = btn.closest('[data-member-row]');
    if (!row) return;
    const action = btn.dataset.memberAction;
    const userId = row.dataset.userId;
    const username = row.dataset.username;
    const display = row.dataset.display || username;
    activeRow = row;

    if (action === 'quota') {
      if (row.dataset.owner === '1') return;
      const current = $('.quota-cell__text', row)?.textContent || '';
      const val = await promptDialog({
        title: '调整图片配额',
        message: `为 ${display}（@${username}）设置图片空间配额（单位 MB）。留空保存表示恢复默认配额。当前：${current}`,
        label: '配额（MB）',
        inputType: 'number', min: 1, max: 102400, placeholder: '留空恢复默认', value: '',
        confirmText: '保存配额',
      });
      if (val === null) return;
      if (val !== '' && (!/^\d+$/.test(val) || Number(val) < 1 || Number(val) > 102400)) {
        toast('配额需为 1–102400 之间的整数', 'error');
        return;
      }
      submitHiddenForm('member-action-form', { action: 'quota', user_id: userId, quota_mb: val, granted: '' });
      return;
    }

    if (action === 'titles') {
      if (!titlesDialog || !activeRow) return;
      const nameEl = $('[data-member-titles-name]', titlesDialog);
      if (nameEl) nameEl.textContent = `${display}（@${username}）`;
      const granted = new Set((row.dataset.granted || '').split(',').filter(Boolean));
      const currentTitle = row.dataset.titleId || '0';
      $$('[data-title-grant]', titlesDialog).forEach((cb) => { cb.checked = granted.has(cb.value); });
      $$('[data-title-wear-pick]', titlesDialog).forEach((r) => { r.checked = r.value === currentTitle; });
      if (!$('[data-title-wear-pick]:checked', titlesDialog)) {
        const noneRadio = $('[data-title-wear-pick][value="0"]', titlesDialog);
        if (noneRadio) noneRadio.checked = true;
      }
      titlesDialog.showModal();
      return;
    }

    let title = '';
    let message = '';
    let confirmText = '确认';
    let formAction = '';
    let extra = {};
    if (action === 'reset-password') {
      title = '重置成员密码？';
      message = `将为 ${display}（@${username}）生成一次性随机临时密码，并立即吊销其全部登录会话；该成员下次登录时必须修改密码。`;
      confirmText = '重置密码';
      formAction = 'reset_password';
    } else if (action === 'toggle-status') {
      const disabled = row.dataset.status !== 'active';
      title = disabled ? '启用该成员？' : '禁用该成员？';
      message = disabled
        ? `启用后 ${display}（@${username}）可以重新登录并恢复使用。`
        : `禁用后 ${display}（@${username}）的全部会话将被吊销且无法登录，数据会保留，可随时重新启用。`;
      confirmText = disabled ? '启用成员' : '禁用成员';
      formAction = disabled ? 'enable' : 'disable';
    } else if (action === 'delete') {
      title = '删除该成员？';
      message = `将永久删除 ${display}（@${username}）及其全部笔记、图片文件、头像、表情反应、头衔授予记录与会话，不可恢复。`;
      confirmText = '删除成员';
      formAction = 'delete';
      extra = { username };
    } else {
      return;
    }
    const ok = await confirmDialog({ title, message, confirmText, danger: action === 'delete' || action === 'toggle-status' && row.dataset.status === 'active' });
    if (!ok) return;
    submitHiddenForm('member-action-form', { action: formAction, user_id: userId, ...extra });
  });

  if (titlesDialog) {
    $$('[data-dialog-close]', titlesDialog).forEach((b) => b.addEventListener('click', () => titlesDialog.close()));
    titlesDialog.addEventListener('click', (e) => { if (e.target === titlesDialog) titlesDialog.close(); });
    const saveBtn = $('[data-member-titles-save]', titlesDialog);
    saveBtn?.addEventListener('click', () => {
      if (!activeRow) return;
      const wear = $('[data-title-wear-pick]:checked', titlesDialog);
      const wearId = wear ? wear.value : '0';
      const granted = $$('[data-title-grant]', titlesDialog).filter((cb) => cb.checked).map((cb) => cb.value);
      if (wearId !== '0' && !granted.includes(wearId)) granted.push(wearId);
      titlesDialog.close();
      submitHiddenForm('member-action-form', {
        action: 'titles', user_id: activeRow.dataset.userId, granted: granted.join(','), title_id: wearId,
      });
    });
  }
}

let titleCtx = null;
let titleDocBound = false;

async function onTitleDocClick(e) {
  if (!titleCtx) return;
  const { editDialog, deleteDialog, nameInput, nameError, preselectColor, setEditingId } = titleCtx;
  const target = e.target;
  if (!(target instanceof Element)) return;
  const openBtn = target.closest('[data-title-open]');
  if (!openBtn) return;
  const mode = openBtn.dataset.titleOpen;
  const card = openBtn.closest('[data-title-card]');
  if (mode === 'create' || mode === 'edit') {
    if (!editDialog) return;
    const id = mode === 'edit' ? (openBtn.dataset.titleId || card?.dataset.titleId || '') : '';
    setEditingId(id);
    const heading = $('[data-title-edit-title]', editDialog);
    if (heading) heading.textContent = mode === 'edit' ? '编辑头衔' : '新建头衔';
    if (nameError) nameError.hidden = true;
    nameInput.classList.remove('is-invalid');
    if (mode === 'edit') {
      nameInput.value = openBtn.dataset.titleName || card?.dataset.titleName || '';
      preselectColor(openBtn.dataset.titleColor || card?.dataset.titleColor || 'auto');
    } else {
      nameInput.value = '';
      preselectColor('auto');
    }
    editDialog.dataset.titleId = id;
    editDialog.showModal();
    setTimeout(() => { nameInput.focus(); nameInput.select?.(); }, 40);
  } else if (mode === 'grant-all') {
    const name = openBtn.dataset.titleName || card?.dataset.titleName || '';
    const id = openBtn.dataset.titleId || card?.dataset.titleId || '';
    const ok = await confirmDialog({
      title: '将头衔授予全体成员？',
      message: `确定要把头衔「${name}」一次性授予当前全部成员吗？已持有该头衔的成员会自动跳过，且不会改变任何人的当前佩戴。`,
      confirmText: '确认授予全体',
    });
    if (!ok) return;
    submitHiddenForm('title-action-form', { action: 'grant_all', id });
  } else if (mode === 'delete') {
    if (!deleteDialog) return;
    const name = openBtn.dataset.titleName || card?.dataset.titleName || '';
    const id = openBtn.dataset.titleId || card?.dataset.titleId || '';
    const nameEl = $('[data-title-delete-name]', deleteDialog);
    if (nameEl) nameEl.textContent = name;
    deleteDialog.dataset.titleId = id;
    deleteDialog.showModal();
  }
}

function initAdminTitles() {
  const editDialog = document.getElementById('title-edit-dialog');
  const deleteDialog = document.getElementById('title-delete-dialog');
  if (!editDialog && !deleteDialog) { titleCtx = null; return; }
  if (!bindOnce(editDialog || deleteDialog, 'Titles')) return;
  const editForm = editDialog ? $('[data-title-edit-form]', editDialog) : null;
  const nameInput = editDialog ? $('[data-title-name-input]', editDialog) : null;
  const nameError = editDialog ? $('[data-title-name-error]', editDialog) : null;
  const preview = editDialog ? $('[data-title-preview]', editDialog) : null;
  const heading = editDialog ? $('[data-title-edit-title]', editDialog) : null;
  let editingId = '';
  const zeroWidthRe = /[\u200B-\u200D\u2060\uFEFF]/;

  const currentColor = () => (editDialog && $('[data-title-color-input]:checked', editDialog)?.value) || 'auto';
  const syncPreview = () => {
    if (!preview) return;
    const name = (nameInput?.value || '').trim() || '头衔';
    preview.textContent = name;
    preview.className = 'title-chip title-chip--' + currentColor();
  };
  const preselectColor = (color) => {
    const c = color && /^[a-z]+$/.test(color) ? color : 'auto';
    const input = $(`[data-title-color-input][value="${c}"]`, editDialog) || $('[data-title-color-input][value="auto"]', editDialog);
    if (input) input.checked = true;
    syncPreview();
  };

  titleCtx = {
    editDialog, deleteDialog, nameInput, nameError, preselectColor,
    setEditingId: (v) => { editingId = v; },
  };
  if (!titleDocBound) { titleDocBound = true; document.addEventListener('click', onTitleDocClick); }

  if (editDialog) {
    $$('[data-dialog-close]', editDialog).forEach((b) => b.addEventListener('click', () => editDialog.close()));
    editDialog.addEventListener('click', (e) => { if (e.target === editDialog) editDialog.close(); });
    nameInput.addEventListener('input', () => {
      nameError.hidden = true;
      nameInput.classList.remove('is-invalid');
      syncPreview();
    });
    $$('[data-title-color-input]', editDialog).forEach((r) => r.addEventListener('change', syncPreview));
    const save = () => {
      const raw = nameInput.value;
      const name = raw.trim();
      const len = Array.from(name).length;
      let err = '';
      if (len < 1 || len > 12) err = '头衔名称需为 1–12 个字符';
      else if (/[<>\u0000-\u001F\u007F]/.test(name) || zeroWidthRe.test(name)) err = '名称不能包含尖括号、控制字符或零宽字符';
      if (err) {
        nameError.textContent = err;
        nameError.hidden = false;
        nameInput.classList.add('is-invalid');
        nameInput.focus();
        return;
      }
      const id = editDialog.dataset.titleId || '';
      editDialog.close();
      submitHiddenForm('title-action-form', {
        action: id ? 'update' : 'create', id: id || '', name, color: currentColor(),
      });
    };
    $('[data-title-edit-save]', editDialog)?.addEventListener('click', save);
    editForm?.addEventListener('submit', (e) => { e.preventDefault(); save(); });
    nameInput.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') { e.preventDefault(); save(); }
    });
  }

  if (deleteDialog) {
    $$('[data-dialog-close]', deleteDialog).forEach((b) => b.addEventListener('click', () => deleteDialog.close()));
    deleteDialog.addEventListener('click', (e) => { if (e.target === deleteDialog) deleteDialog.close(); });
    $('[data-title-delete-confirm]', deleteDialog)?.addEventListener('click', () => {
      const id = deleteDialog.dataset.titleId || '';
      deleteDialog.close();
      submitHiddenForm('title-action-form', { action: 'delete', id });
    });
  }
}

function initAdminAppearance() {
  const form = $('[data-appearance-form]');
  if (!form || !bindOnce(form, 'Appearance')) return;
  const text = $('[data-seed-color-text]', form);
  const picker = $('[data-seed-color-picker]', form);
  const swatches = $$('[data-seed-pick]', form);
  if (!text) return;

  const syncSwatches = (seed) => {
    swatches.forEach((b) => {
      const on = b.dataset.seedPick.toLowerCase() === seed;
      b.classList.toggle('is-active', on);
      b.setAttribute('aria-checked', on ? 'true' : 'false');
    });
  };
  const preview = (seed) => {
    applyTheme(themeState.pref || boot.defaultTheme || 'system', seed, { persist: false });
  };
  const setFromSeed = (raw, { updateText = true, updatePicker = true } = {}) => {
    const seed = normalizeSeed(raw);
    if (updateText) text.value = seed;
    if (updatePicker && picker) picker.value = seed;
    text.classList.remove('is-invalid');
    syncSwatches(seed);
    preview(seed);
  };

  swatches.forEach((b) => b.addEventListener('click', () => setFromSeed(b.dataset.seedPick)));
  picker?.addEventListener('input', () => setFromSeed(picker.value));
  text.addEventListener('input', () => {
    const v = text.value.trim();
    if (HEX_RE.test(v)) setFromSeed(v, { updateText: false, updatePicker: true });
    else { syncSwatches(''); text.classList.add('is-invalid'); }
  });
  $('[data-seed-reset]', form)?.addEventListener('click', () => {
    setFromSeed(boot.defaultSeed || '#6750A4');
    toast('已填回站点默认种子色（保存后生效）', 'info', 2200);
  });
  form.addEventListener('submit', (e) => {
    const v = text.value.trim();
    if (!HEX_RE.test(v)) {
      e.preventDefault();
      text.classList.add('is-invalid');
      toast('种子色必须是 #RRGGBB 格式', 'error');
      text.focus();
    }
  });
}

function initAdminExport() {
  const openBtn = $('[data-export-open]');
  const dialog = document.getElementById('export-confirm-dialog');
  const form = $('[data-export-form]');
  if (!openBtn || !dialog || !form || !bindOnce(form, 'Export')) return;
  const ack = $('[data-export-ack]', dialog);
  const confirmBtn = $('[data-export-confirm]', dialog);
  openBtn.addEventListener('click', () => {
    ack.checked = false;
    confirmBtn.disabled = true;
    dialog.showModal();
  });
  ack.addEventListener('change', () => { confirmBtn.disabled = !ack.checked; });
  $$('[data-dialog-close]', dialog).forEach((b) => b.addEventListener('click', () => dialog.close()));
  dialog.addEventListener('click', (e) => { if (e.target === dialog) dialog.close(); });
  confirmBtn.addEventListener('click', () => {
    confirmBtn.disabled = true;
    dialog.close();
    form.submit();
  });
}

/* ==========================================================================
   M5 — recycle bin actions + API token management
   ========================================================================== */
function initRecycle() {
  const root = $('[data-recycle-list]');
  const form = document.getElementById('recycle-action-form');
  if (!root || !form || !bindOnce(root, 'Recycle')) return;
  root.addEventListener('click', async (e) => {
    const btn = e.target.closest('[data-recycle-action]');
    if (!btn || btn.disabled) return;
    const action = btn.dataset.recycleAction;
    const noteId = btn.dataset.noteId || '';
    if (!noteId) return;
    const ok = await confirmDialog(action === 'purge' ? {
      title: '彻底删除这条笔记？',
      message: '彻底删除后无法恢复：笔记、表情反应与关联的图片文件会立即从服务器清理。',
      confirmText: '彻底删除',
      danger: true,
    } : {
      title: '恢复这条笔记？',
      message: '恢复后笔记会重新出现在时间线与作者主页，原先的置顶与可见性保持不变。',
      confirmText: '恢复笔记',
    });
    if (!ok) return;
    btn.disabled = true;
    submitHiddenForm('recycle-action-form', { action, note_id: noteId });
  });
}

function initSettingsTokens() {
  const form = $('[data-token-form]');
  if (form && bindOnce(form, 'TokenForm')) {
    const input = $('input[name="name"]', form);
    const err = $('[data-token-name-error]', form);
    const setError = (on) => {
      input?.classList.toggle('is-invalid', on);
      if (on) input?.setAttribute('aria-invalid', 'true');
      else input?.removeAttribute('aria-invalid');
      if (err) err.hidden = !on;
    };
    input?.addEventListener('input', () => {
      if (input.value.trim()) setError(false);
    });
    form.addEventListener('submit', (e) => {
      const value = (input?.value || '').trim();
      if (!value) {
        e.preventDefault();
        setError(true);
        input?.focus();
        return;
      }
      setError(false);
    });
  }
  // pjax 从令牌创建/吊销重定向回到设置页后，Flash 提示同样已在服务端渲染；
  // 这里只负责空名称的即时校验，避免只刷新一次没有反馈。
  const list = $('[data-token-list]');
  const revokeForm = document.getElementById('token-revoke-form');
  if (list && bindOnce(list, 'TokenList')) {
    list.addEventListener('click', async (e) => {
      const btn = e.target.closest('[data-token-revoke]');
      if (!btn || !revokeForm) return;
      const name = btn.dataset.tokenName || '';
      const ok = await confirmDialog({
        title: '吊销这个 API 令牌？',
        message: `吊销后使用令牌「${name}」的调用会立即失败（401），且无法恢复。`,
        confirmText: '吊销令牌',
        danger: true,
      });
      if (!ok) return;
      revokeForm.action = '/settings/tokens/' + encodeURIComponent(btn.dataset.tokenRevoke) + '/revoke';
      revokeForm.submit();
    });
  }
  const copyBtn = $('[data-copy-token]');
  if (copyBtn && bindOnce(copyBtn, 'CopyToken')) {
    copyBtn.addEventListener('click', async () => {
      const value = copyBtn.dataset.copyToken || '';
      if (!value) return;
      const ok = await copyText(value);
      toast(ok ? '令牌已复制到剪贴板' : '复制失败，请手动选择令牌文本复制', ok ? 'success' : 'error');
    });
  }
}

function registerServiceWorker() {
  if (!('serviceWorker' in navigator) || !window.isSecureContext) return;
  if (window.__jottySwRegistered) return;
  window.__jottySwRegistered = true;
  try {
    navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(() => { /* PWA is best-effort */ });
  } catch (e) { /* ignore */ }
}

/* ==========================================================================
   Admin tabs indicator pill (slides between active tabs, <=200ms)
   ========================================================================== */
function positionAdminTabPill(options = {}) {
  const nav = $('[data-admin-tabs]');
  const pill = $('[data-admin-tab-pill]');
  if (!nav || !pill) return;
  const active = $('.admin-tab.is-active', nav);
  if (!active) { pill.style.opacity = '0'; nav.classList.remove('is-pill-ready'); return; }
  const navRect = nav.getBoundingClientRect();
  const rect = active.getBoundingClientRect();
  const x = rect.left - navRect.left + nav.scrollLeft;
  const y = rect.top - navRect.top + nav.scrollTop;
  nav.classList.add('is-pill-ready');
  pill.style.opacity = '1';
  pill.style.width = `${rect.width}px`;
  pill.style.height = `${rect.height}px`;
  pill.style.transform = `translate(${x}px, ${y}px)`;
  if (options.scroll) {
    const target = x - (nav.clientWidth - rect.width) / 2;
    const left = Math.max(0, target);
    if (Math.abs(nav.scrollLeft - left) > 2) {
      try { nav.scrollTo({ left, behavior: reduceMotion() ? 'auto' : 'smooth' }); } catch (e) { nav.scrollLeft = left; }
    }
  }
}

/* SPEC v3.9 #32: the one-click "改为 https://当前域名" button must really persist
   the site URL — loading → write → input value + warning bar + toast. */
document.addEventListener('click', async (e) => {
  const btn = e.target instanceof Element ? e.target.closest('[data-app-url-fix]') : null;
  if (!btn) return;
  e.preventDefault();
  if (btn.disabled || btn.dataset.busy === '1') return;
  const target = btn.dataset.appUrlFix || '';
  const form = btn.closest('form') || document.querySelector('form[action="/admin/site"]');
  const input = (form && $('input[name="app_url"]', form)) || $('[data-app-url-input]');
  const csrf = (form && $('input[name="_csrf"]', form)?.value) || boot.csrf || '';
  if (!target) { toast('未检测到可用的建议地址，请手动填写', 'error'); return; }
  if (!csrf) { toast('页面令牌缺失，请刷新页面后重试', 'error'); return; }

  const label = $('span', btn);
  const prevText = label ? label.textContent : '';
  btn.dataset.busy = '1';
  btn.disabled = true;
  btn.classList.add('is-busy');
  btn.setAttribute('aria-busy', 'true');
  if (label) label.textContent = '正在保存…';

  const restore = () => {
    btn.disabled = false;
    btn.classList.remove('is-busy');
    btn.removeAttribute('aria-busy');
    delete btn.dataset.busy;
    if (label) label.textContent = prevText;
  };

  try {
    const res = await fetch('/admin/site/app-url', {
      method: 'POST',
      credentials: 'same-origin',
      headers: {
        'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8',
        'X-CSRF-Token': csrf,
        Accept: 'application/json',
      },
      body: new URLSearchParams({ _csrf: csrf, app_url: target }).toString(),
    });
    const data = await res.json().catch(() => null);
    if (!res.ok || !data || data.ok !== true) {
      throw new Error((data && data.error) || '保存失败，请稍后重试');
    }
    const saved = data.appUrl || target;
    if (input) {
      input.value = saved;
      input.classList.remove('is-invalid');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    }
    const card = btn.closest('.access-card') || document.querySelector('.access-card');
    const warn = (card && $('.access-card__warn', card)) || document.querySelector('.access-card__warn');
    const warnings = Array.isArray(data.warnings) ? data.warnings.filter(Boolean) : [];
    if (warnings.length === 0) {
      if (warn) warn.remove();
      if (card && !$('[data-app-url-ok]', card)) {
        const ok = el('div', { class: 'form-alert form-alert--success', role: 'status' },
          el('span', { class: 'toast__icon', html: svgIcon('check_circle', 'icon icon--sm') }),
          el('span', { text: '站点地址已与当前访问地址一致' })
        );
        ok.setAttribute('data-app-url-ok', '1');
        card.appendChild(ok);
      }
    } else if (warn) {
      // Still not ideal (e.g. the current host is an IP): keep the hint, refreshed.
      const text = $('.access-card__warn-text', warn);
      if (text) {
        text.textContent = '';
        warnings.forEach((w) => text.appendChild(el('span', { text: w })));
      }
    }
    restore();
    toast(data.message || '站点地址已更新', 'success');
  } catch (err) {
    restore();
    toast(err.message || '保存失败，请稍后重试', 'error');
  }
});

let pillResizeTimer = 0;
window.addEventListener('resize', () => {
  clearTimeout(pillResizeTimer);
  pillResizeTimer = setTimeout(() => {
    const nav = $('[data-admin-tabs]');
    if (!nav) return;
    nav.classList.add('is-pill-init');
    positionAdminTabPill();
    requestAnimationFrame(() => nav.classList.remove('is-pill-init'));
  }, 120);
});

/* ==========================================================================
   Boot
   ========================================================================== */
function staggerCards() {
  if (reduceMotion()) return;
  $$('.tl-group__notes').forEach((group) => {
    $$('.note-card', group).slice(0, 8).forEach((card, i) => {
      if (card.dataset.staggered === '1') return; // v3.10: unchanged cards never re-enter
      card.dataset.staggered = '1';
      card.style.setProperty('--i', String(i));
      card.classList.add('is-entering');
      card.addEventListener('animationend', () => card.classList.remove('is-entering'), { once: true });
    });
  });
}

/* ==========================================================================
   Home timeline: scroll-to-bottom load more (SPEC §3.1 / §3.13)
   The first batch is server-rendered; later batches come from GET /timeline as
   an HTML fragment sharing the exact same visibility + filter + cursor logic.
   The "加载更多" anchor is the no-JS fallback (a normal full-page ?before= link).
   New cards animate in place only (transform/opacity, ≤6 staggered, reduced
   motion = no motion); existing cards and groups are never re-rendered.
   ========================================================================== */
const timelineState = { loading: false, gen: 0, ctrl: null, observer: null };

function initTimeline() {
  timelineState.gen += 1;
  if (timelineState.ctrl) {
    try { timelineState.ctrl.abort(); } catch (e) { /* ignore */ }
    timelineState.ctrl = null;
  }
  timelineState.loading = false;
  if (timelineState.observer) {
    timelineState.observer.disconnect();
    timelineState.observer = null;
  }
  const timeline = document.getElementById('timeline');
  if (!timeline) return;
  if (bindOnce(timeline, 'Timeline')) {
    // bindOnce uses data-jotty-timeline, which pjax morph preserves on a reused
    // node; a freshly swapped node binds exactly once here.
    timeline.addEventListener('click', (e) => {
      const more = e.target instanceof Element ? e.target.closest('[data-load-more]') : null;
      if (!more || !timeline.contains(more)) return;
      e.preventDefault();
      loadMoreTimeline(timeline);
    });
  }
  const sentinel = $('[data-timeline-more]', timeline);
  if (sentinel && timeline.dataset.hasMore === '1' && 'IntersectionObserver' in window) {
    timelineState.observer = new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (entry.isIntersecting) { loadMoreTimeline(timeline); break; }
      }
    }, { rootMargin: '400px 0px' });
    timelineState.observer.observe(sentinel);
  }
}

function timelineNeedsMore(timeline) {
  if (!timeline || timeline.dataset.hasMore !== '1') return false;
  const sentinel = $('[data-timeline-more]', timeline);
  if (!sentinel || sentinel.hidden) return false;
  const rect = sentinel.getBoundingClientRect();
  return rect.top <= (window.innerHeight || 0) + 400;
}

function appendTimelineBatch(timeline, batch) {
  const anchor = $('[data-timeline-more]', timeline) || $('.timeline__end', timeline) || null;
  const newCards = [];
  let existingGroups = $$('.tl-group', timeline);
  $$('.tl-group', batch).forEach((group) => {
    const key = group.dataset.dateGroup || '';
    const same = key ? existingGroups.find((g) => g.dataset.dateGroup === key) : null;
    if (same) {
      const box = $('.tl-group__notes', same);
      $$('.note-card', group).forEach((card) => {
        if (box) { box.appendChild(card); newCards.push(card); }
      });
    } else {
      timeline.insertBefore(group, anchor);
      existingGroups.push(group);
      $$('.note-card', group).forEach((card) => newCards.push(card));
    }
  });
  portalNoteMenus(timeline);
  if (reduceMotion()) {
    newCards.forEach((card) => { card.dataset.staggered = '1'; });
    return newCards.length;
  }
  newCards.forEach((card, i) => {
    card.dataset.staggered = '1';
    if (i >= 6) return; // SPEC §3.13: infinite-scroll batches stagger at most 6 cards
    card.style.setProperty('--i', String(i));
    card.classList.add('is-entering', 'is-batch');
    const done = () => card.classList.remove('is-entering', 'is-batch');
    card.addEventListener('animationend', done, { once: true });
    setTimeout(done, 700);
  });
  return newCards.length;
}

async function loadMoreTimeline(timeline) {
  if (!timeline || timelineState.loading) return;
  if (timeline.dataset.hasMore !== '1') return;
  const cursor = timeline.dataset.nextCursor || '';
  if (!cursor) return;
  const gen = timelineState.gen;
  const more = $('[data-timeline-more]', timeline);
  const btn = $('[data-load-more]', timeline);
  const statusEl = $('[data-load-more-status]', timeline);
  const ctrl = typeof AbortController !== 'undefined' ? new AbortController() : null;
  timelineState.loading = true;
  timelineState.ctrl = ctrl;
  timeline.classList.add('is-loading-more');
  if (btn) {
    btn.setAttribute('aria-busy', 'true');
    btn.classList.add('is-loading');
    setBtnText(btn, '加载中…');
  }
  if (statusEl) statusEl.textContent = '正在加载更多…';

  let ok = false;
  let added = 0;
  let keepGoing = false;
  try {
    const u = new URL('/timeline', location.origin);
    const params = new URLSearchParams(location.search);
    ['q', 'tag', 'date'].forEach((k) => { const v = params.get(k); if (v) u.searchParams.set(k, v); });
    u.searchParams.set('before', cursor);
    const res = await fetch(u.toString(), {
      headers: { 'Accept': 'text/html', 'X-Requested-With': 'timeline' },
      credentials: 'same-origin',
      signal: ctrl ? ctrl.signal : undefined,
    });
    if (gen !== timelineState.gen) return;
    if (!res.ok) throw new Error('HTTP ' + res.status);
    const html = await res.text();
    if (gen !== timelineState.gen) return;
    const tpl = document.createElement('template');
    tpl.innerHTML = html.trim();
    const batch = tpl.content.querySelector('[data-timeline-batch]');
    if (!batch) throw new Error('invalid timeline batch');
    const nextCursor = batch.getAttribute('data-next-cursor') || '';
    let hasMore = batch.getAttribute('data-has-more') === '1';
    if (hasMore && (!nextCursor || nextCursor === cursor)) hasMore = false; // never loop on a stuck cursor
    added = appendTimelineBatch(timeline, batch);
    timeline.dataset.nextCursor = nextCursor;
    timeline.dataset.hasMore = hasMore ? '1' : '0';
    const loaded = batch.getAttribute('data-loaded');
    const total = batch.getAttribute('data-total');
    if (loaded) timeline.dataset.loaded = loaded;
    if (total) timeline.dataset.total = total;
    const endEl = $('.timeline__end', timeline);
    const endText = $('[data-timeline-end-text]', timeline);
    if (endText && total) endText.textContent = `已经看完了全部 ${total} 条笔记`;
    if (!hasMore) {
      if (more) more.hidden = true;
      if (endEl) endEl.hidden = false;
    }
    if (statusEl) statusEl.textContent = '';
    ok = true;
    keepGoing = hasMore && added > 0;
  } catch (err) {
    if (gen !== timelineState.gen) return;
    if (err && err.name === 'AbortError') return;
    if (statusEl) statusEl.textContent = '加载失败，请稍后重试';
  } finally {
    if (gen === timelineState.gen) {
      timelineState.loading = false;
      timelineState.ctrl = null;
      timeline.classList.remove('is-loading-more');
      if (btn) {
        btn.removeAttribute('aria-busy');
        btn.classList.remove('is-loading');
        setBtnText(btn, ok ? '加载更多' : '重试');
      }
      if (ok && keepGoing) {
        requestAnimationFrame(() => {
          if (gen === timelineState.gen && timelineNeedsMore(timeline)) loadMoreTimeline(timeline);
        });
      }
    }
  }
}

// Prevent double-submit visual jitter on forms (only when the submit is not cancelled).
function guardForms(onlyRegion = false) {
  const selector = onlyRegion ? '[data-pjax] form' : 'form';
  $$(selector).forEach((form) => {
    if (form.dataset.submitGuarded === '1') return;
    form.dataset.submitGuarded = '1';
    form.addEventListener('submit', (e) => {
      if (e.defaultPrevented) return;
      // pjax-intercepted submissions swap/replace the DOM (or fall back via form.submit()):
      // never leave their submit buttons disabled in place.
      if (form.hasAttribute('data-pjax-form')) return;
      if ((form.getAttribute('method') || 'get').toLowerCase() !== 'post' && window.JottyPjax && window.JottyPjax.enabled) return;
      const btn = form.querySelector('button[type="submit"]');
      if (btn) setTimeout(() => { btn.disabled = true; }, 0);
    });
  });
}

// M3: if a custom avatar URL 404s or fails, reveal the stable-colour initial
// instead of a broken image. Delegated capture so pjax-inserted avatars work.
document.addEventListener('error', (e) => {
  const img = e.target;
  if (!img || img.tagName !== 'IMG' || !img.classList.contains('avatar__img')) return;
  const wrap = img.closest('.avatar');
  if (wrap) wrap.classList.remove('avatar--img');
  img.remove();
}, true);

function init() {
  hideMissingIcons();
  initTheme();
  initSidebarSearch();
  initSidebarDrawer();
  initAvatarMenu();
  initNoteMenus();
  initTopbar();
  initEditors();
  initReactions();
  initLightbox();
  initMedia();
  initCompose();
  initHeatmaps();
  initSettings();
  initAdminMembers();
  initAdminTitles();
  initAdminAppearance();
  initAdminExport();
  initRecycle();
  initSettingsTokens();
  initTimeline();
  registerServiceWorker();
  ['online', 'offline'].forEach((evt) => window.addEventListener(evt, () => {
    $$('[data-editor]').forEach((ed) => draftLabel(ed));
  }));

  $$('[data-theme-toggle]').forEach((btn) => {
    btn.addEventListener('click', () => openThemeDialog(btn));
  });

  // Timeline FAB (mobile, home only): expand editor and scroll it into view.
  const fabEditor = $('[data-fab-editor]');
  if (fabEditor) {
    fabEditor.addEventListener('click', () => {
      const editor = $('[data-editor]');
      if (editor) {
        editor.classList.remove('is-collapsed');
        if (editor.scrollIntoView) editor.scrollIntoView({ behavior: reduceMotion() ? 'auto' : 'smooth', block: 'center' });
        const ta = $('[data-editor-input]', editor);
        if (ta) setTimeout(() => ta.focus(), reduceMotion() ? 0 : 160);
      } else {
        window.location.href = '/#editor';
      }
    });
  }

  document.addEventListener('keydown', handleGlobalKeys);
  staggerCards();
  guardForms();

  // Place the admin tab pill without animating on first paint.
  const adminTabs = $('[data-admin-tabs]');
  if (adminTabs) {
    adminTabs.classList.add('is-pill-init');
    positionAdminTabPill();
    requestAnimationFrame(() => adminTabs.classList.remove('is-pill-init'));
  }
}

/* ---------- pjax integration (SPEC 3.17) ----------
   Shell-level modules above stay bound once; page-level modules re-init after
   each region swap. boot is refreshed from the new #jotty-boot payload. */
document.addEventListener('jotty:pjax-before-swap', () => {
  try { closeLightbox(); } catch (e) { /* ignore */ }
  if (openReactionPicker) closeReactionPicker();
  closeNoteMenus();
  closeAllMenus();
  hideAllTagSuggest();
  // Navigation replaces the timeline: drop any in-flight batch request so a
  // stale response can never append to the next page's timeline.
  timelineState.gen += 1;
  if (timelineState.ctrl) {
    try { timelineState.ctrl.abort(); } catch (e) { /* ignore */ }
    timelineState.ctrl = null;
  }
  timelineState.loading = false;
  if (timelineState.observer) { timelineState.observer.disconnect(); timelineState.observer = null; }
});

document.addEventListener('jotty:pjax-after', () => {
  // A pjax-swapped page must not leave the mobile drawer covering it.
  closeSidebarDrawer();
  try {
    const b = document.getElementById('jotty-boot');
    if (b) {
      const prev = {
        theme: boot.defaultTheme,
        seed: normalizeSeed(boot.defaultSeed || ''),
        allow: boot.allowThemeSwitch,
        siteTitle: boot.siteTitle,
        siteSubtitle: boot.siteSubtitle,
        footerNote: boot.footerNote,
        icp: boot.icp,
        police: boot.police,
      };
      Object.assign(boot, JSON.parse(b.textContent || '{}'));
      // Appearance saved via pjax: re-apply the new site defaults live so the
      // dark/light mode and seed colour change without a full reload (v0.16.3-m1).
      if (prev.theme !== boot.defaultTheme ||
          prev.seed !== normalizeSeed(boot.defaultSeed || '') ||
          prev.allow !== boot.allowThemeSwitch) {
        applySiteDefaultTheme();
      }
      // Site info saved via pjax: sync sidebar brand, footer and title live
      // (v0.17.0-m1). Only fires when a site field actually changed.
      if (prev.siteTitle !== boot.siteTitle ||
          prev.siteSubtitle !== boot.siteSubtitle ||
          prev.footerNote !== boot.footerNote ||
          prev.icp !== boot.icp ||
          prev.police !== boot.police) {
        applySiteChrome(prev);
      }
    }
  } catch (e) { /* ignore */ }
  initEditors();
  initReactions();
  initCompose();
  initHeatmaps();
  initSettings();
  initAdminMembers();
  initAdminTitles();
  initAdminAppearance();
  initAdminExport();
  initRecycle();
  initSettingsTokens();
  initTimeline();
  // v3.28 #58: any ⋮ menus introduced by the swapped-in DOM must be re-portaled
  // to <body> so their fixed positioning resolves against the viewport.
  portalNoteMenus();
  staggerCards();
  guardForms(true);
  positionAdminTabPill({ scroll: true });
  // Refresh topbar scrolled state / back-to-top visibility after scroll reset.
  try { window.dispatchEvent(new Event('scroll')); } catch (e) { /* ignore */ }
});

document.addEventListener('jotty:pjax-flash', (e) => {
  const d = (e && e.detail) || {};
  if (d.message) toast(d.message, d.type || 'success');
});

if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
else init();
