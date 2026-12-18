/* Jotty (小记) — boot, home timeline pagination, pjax lifecycle handlers and init().
 * Split from app.js (v0.21.0 behaviour-equivalent refactor); loaded as a
 * deferred classic script in order and shares the app global scope.
 */
'use strict';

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
