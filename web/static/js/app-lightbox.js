/* Jotty (小记) — image lightbox: zoom, drag, GIF playback and root scroll lock.
 * Split from app.js (v0.21.0 behaviour-equivalent refactor); loaded as a
 * deferred classic script in order and shares the app global scope.
 */
'use strict';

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

