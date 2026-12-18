/* Jotty (小记) — dynamic color, theme engine and theme dialog.
 * Split from app.js (v0.21.0 behaviour-equivalent refactor); loaded as a
 * deferred classic script in order and shares the app global scope.
 */
'use strict';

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

