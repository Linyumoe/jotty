/* Jotty (小记) — avatar menu, card menu, sidebar drawer and topbar scroll helpers.
 * Split from app.js (v0.21.0 behaviour-equivalent refactor); loaded as a
 * deferred classic script in order and shares the app global scope.
 */
'use strict';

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
    // v3.38: an earlier iteration may have removed this panel as the stale copy
    // (same id as the freshly morphed card menu); skip detached nodes.
    if (!panel.isConnected) return;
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
    const parent = panel.parentElement;
    const trigger = parent ? $('[data-note-more]', parent) : null;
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

