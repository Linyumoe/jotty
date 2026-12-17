/* Jotty pjax — self-written same-origin no-refresh navigation (SPEC 3.17).
   Replaces only [data-pjax] (the page content; the admin tab bar stays put),
   keeps the app shell (topbar, rail, theme, scripts) alive. Every successful
   swap plays a visible transition (Shared Axis X for admin tabs, Fade Through
   for everything else) with a same-parameter fallback, cancellable at any
   moment. Falls back to full navigation on any error, timeout (8s) or when
   JavaScript is disabled. No dependencies. */
(function () {
  'use strict';
  if (window.__jottyPjaxLoaded) return;
  window.__jottyPjaxLoaded = true;

  var TIMEOUT = 8000;
  var PROGRESS_DELAY = 150;
  var PREFETCH_DELAY = 100;
  var CACHE_TTL = 30000;
  var progressTimer = null;
  var progressHideTimer = null;
  var activeCtrl = null;
  var activeSeq = 0;
  var lastPath = location.pathname + location.search;
  var prefetchTimer = null;
  var prefetchAbort = null;
  var cache = new Map();
  var activeVT = null;
  var activeCancel = null;
  var currentIdx = 0;
  var popFromIdx = 0;

  function $(sel, root) { return (root || document).querySelector(sel); }
  function $$(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }
  function reduced() { return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches); }
  function newKey() { return 'p' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6); }
  function pageURL(path) { return new URL(path || (location.pathname + location.search), location.origin); }
  function readIdx() {
    var st = history.state;
    return st && typeof st.__pjaxIdx === 'number' ? st.__pjaxIdx : null;
  }

  function skippedPath(path) {
    return path === '/__health' || path === '/feed.xml' || path === '/install' || path === '/install.php' ||
      path === '/logout' || path.indexOf('/media/') === 0 || path.indexOf('/avatar/') === 0 ||
      path.indexOf('/assets/') === 0 || path.indexOf('/__') === 0;
  }
  function prefetchable(url) {
    if (url.origin !== location.origin || skippedPath(url.pathname)) return false;
    var p = url.pathname;
    if (p === '/admin' || p.indexOf('/admin/') === 0) return false;
    if (p === '/settings' || p.indexOf('/settings/') === 0) return false;
    if (p === '/login' || p === '/register' || p === '/owner/recover') return false;
    if (document.hidden || (navigator.connection && navigator.connection.saveData)) return false;
    return true;
  }

  var TAB_ORDER = ['/admin', '/admin/site', '/admin/appearance', '/admin/storage', '/admin/members',
    '/admin/titles', '/admin/notes', '/admin/export', '/admin/logs', '/admin/system'];
  function tabIndex(path) { return TAB_ORDER.indexOf(path); }

  /* ---------- transition selection (SPEC 3.17 v3.5) ---------- */
  function axisRight(fromPath, toPath) {
    var fc = tabIndex(fromPath), tc = tabIndex(toPath);
    if (fc >= 0 && tc >= 0 && fc !== tc) return tc > fc ? { type: 'axis', dir: 'right' } : { type: 'axis', dir: 'left' };
    return null;
  }
  function transitionForPaths(fromPath, toPath) {
    return axisRight(fromPath, toPath) || { type: 'fade' };
  }
  function popTransition(fromPath, toPath, fromIdx, toIdx) {
    var a = axisRight(fromPath, toPath);
    if (!a) return { type: 'fade' };
    a.dir = (typeof fromIdx === 'number' && typeof toIdx === 'number' && toIdx > fromIdx) ? 'right' : 'left';
    return a;
  }
  function cleanupNavAttrs() {
    var html = document.documentElement;
    html.removeAttribute('data-nav-transition');
    html.removeAttribute('data-nav-dir');
    html.classList.remove('is-pjax-animating');
    html.classList.remove('is-pjax-live-hidden');
    $$('[data-pjax].pjax-leave, [data-pjax].pjax-animating').forEach(function (el) {
      el.classList.remove('pjax-leave', 'pjax-animating');
    });
  }
  function cancelActiveTransition() {
    var vt = activeVT, cancel = activeCancel;
    activeVT = null;
    activeCancel = null;
    if (vt) { try { vt.skipTransition(); } catch (e) { /* ignore */ } }
    if (cancel) { try { cancel(); } catch (e) { /* ignore */ } }
    cleanupNavAttrs();
  }

  /* ---------- progress bar (delayed 150ms) ---------- */
  function beginProgress(seq) {
    clearTimeout(progressTimer);
    clearTimeout(progressHideTimer);
    progressTimer = setTimeout(function () {
      if (seq !== activeSeq) return;
      var p = $('[data-pjax-progress]');
      if (!p) return;
      p.hidden = false;
      requestAnimationFrame(function () { p.classList.add('is-active'); });
    }, PROGRESS_DELAY);
  }
  function endProgress() {
    clearTimeout(progressTimer);
    var p = $('[data-pjax-progress]');
    if (!p) return;
    p.classList.remove('is-active');
    clearTimeout(progressHideTimer);
    progressHideTimer = setTimeout(function () { if (!p.classList.contains('is-active')) p.hidden = true; }, 220);
  }

  /* ---------- history & scroll ---------- */
  function saveScroll() {
    if (!history.replaceState) return;
    try {
      var st = history.state && typeof history.state === 'object' ? history.state : {};
      if (!st.__pjaxKey) st.__pjaxKey = newKey();
      if (typeof st.__pjaxIdx !== 'number') st.__pjaxIdx = currentIdx;
      st.__pjaxScroll = window.scrollY || window.pageYOffset || 0;
      history.replaceState(st, '', location.href);
    } catch (e) { /* ignore */ }
  }
  (function initState() {
    try {
      var st = history.state && typeof history.state === 'object' ? history.state : {};
      if (!st.__pjaxKey) st.__pjaxKey = newKey();
      if (typeof st.__pjaxScroll !== 'number') st.__pjaxScroll = window.scrollY || 0;
      if (typeof st.__pjaxIdx !== 'number') st.__pjaxIdx = 0;
      currentIdx = st.__pjaxIdx;
      history.replaceState(st, '', location.href);
    } catch (e) { currentIdx = 0; }
  })();

  /* ---------- head/shell sync ---------- */
  function syncAdminTabs(newDoc) {
    var oldNav = $('[data-admin-tabs]');
    if (!oldNav) return;
    var activeHref = null;
    $$('.admin-tab.is-active', newDoc).forEach(function (a) { activeHref = a.getAttribute('href'); });
    $$('.admin-tab', oldNav).forEach(function (a) {
      var on = activeHref !== null && a.getAttribute('href') === activeHref;
      a.classList.toggle('is-active', on);
      if (on) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
    });
  }

  function syncShell(newDoc) {
    if (newDoc.body && newDoc.body.className !== document.body.className) {
      document.body.className = newDoc.body.className;
    }
    syncAdminTabs(newDoc);
    var newRail = {};
    $$('.rail__nav .rail__item', newDoc).forEach(function (a) { newRail[a.getAttribute('href')] = a; });
    $$('.rail__nav .rail__item').forEach(function (a) {
      var m = newRail[a.getAttribute('href')];
      a.classList.toggle('is-active', !!(m && m.classList.contains('is-active')));
      if (m && m.hasAttribute('aria-current')) a.setAttribute('aria-current', m.getAttribute('aria-current'));
      else a.removeAttribute('aria-current');
    });
    var newBrand = $('.topbar__brand .brand__name', newDoc);
    var oldBrand = $('.topbar__brand .brand__name');
    if (newBrand && oldBrand) oldBrand.textContent = newBrand.textContent;
    var newBrandLink = $('.topbar__brand .brand', newDoc);
    var oldBrandLink = $('.topbar__brand .brand');
    if (newBrandLink && oldBrandLink) oldBrandLink.setAttribute('aria-label', newBrandLink.getAttribute('aria-label') || '');
    var nf = $('.site-footer__inner', newDoc);
    var of = $('.site-footer__inner');
    if (nf && of) of.innerHTML = nf.innerHTML;
    var ni = $('.topbar__search [data-search-input]', newDoc);
    var oi = $('.topbar__search [data-search-input]');
    if (ni && oi) {
      oi.value = ni.value;
      var oc = $('.topbar__search [data-search-clear]');
      if (oc) oc.hidden = !ni.value;
    }
    var drawer = $('[data-mobile-search]');
    if (drawer) drawer.hidden = true;
    var oldTheme = $('[data-theme-toggle]');
    if (oldTheme) oldTheme.hidden = !$('[data-theme-toggle]', newDoc);
    document.title = newDoc.title;
    var md = $('meta[name="description"]', newDoc);
    var omd = $('meta[name="description"]');
    if (md && omd) omd.setAttribute('content', md.getAttribute('content') || '');
    var bootOld = document.getElementById('jotty-boot');
    var bootNew = newDoc.getElementById('jotty-boot');
    if (bootOld && bootNew) bootOld.textContent = bootNew.textContent;
  }

  function closeOverlays() {
    $$('dialog[open]').forEach(function (d) { try { d.close(); } catch (e) { /* ignore */ } });
    var panel = $('[data-avatar-panel]');
    if (panel) panel.hidden = true;
    var tog = $('[data-avatar-toggle]');
    if (tog) tog.setAttribute('aria-expanded', 'false');
    var drawer = $('[data-mobile-search]');
    if (drawer) drawer.hidden = true;
    document.dispatchEvent(new CustomEvent('jotty:pjax-before-swap', { bubbles: true }));
  }

  function announce() {
    var el = document.getElementById('pjax-announcer');
    if (!el) return;
    el.textContent = '';
    setTimeout(function () { el.textContent = document.title; }, 40);
  }
  function focusMain() {
    if (location.hash === '#editor') return;
    var root = $('[data-pjax]');
    var h = root && root.querySelector('h1');
    requestAnimationFrame(function () {
      if (h) {
        if (!h.hasAttribute('tabindex')) h.setAttribute('tabindex', '-1');
        try { h.focus({ preventScroll: true }); } catch (e) { try { h.focus(); } catch (e2) { /* ignore */ } }
      } else {
        var main = document.getElementById('main');
        if (main) try { main.focus({ preventScroll: true }); } catch (e) { /* ignore */ }
      }
    });
  }

  function fallback(opts, url) {
    if (opts && opts.formEl) {
      try { opts.formEl.submit(); return; } catch (e) { /* ignore */ }
    }
    if (opts && opts.mode === 'pop') { location.reload(); return; }
    location.assign(url.href);
  }

  /* ---------- prefetch (desktop hover/focus 100ms, <=30s memory cache) ---------- */
  function getCache(key) {
    var hit = cache.get(key);
    if (!hit) return null;
    if (Date.now() - hit.ts > CACHE_TTL) { cache.delete(key); return null; }
    return hit.html;
  }
  function putCache(key, html) {
    if (cache.size >= 12) { var first = cache.keys().next().value; if (first !== undefined) cache.delete(first); }
    cache.set(key, { ts: Date.now(), html: html });
  }
  function prefetch(url) {
    if (!prefetchable(url)) return;
    var key = url.pathname + url.search;
    if (cache.has(key)) return;
    try {
      if (prefetchAbort) prefetchAbort.abort();
      prefetchAbort = new AbortController();
      fetch(key, {
        credentials: 'same-origin', redirect: 'follow', signal: prefetchAbort.signal,
        headers: { Accept: 'text/html', 'X-Requested-With': 'pjax' }
      }).then(function (r) {
        var ct = r.headers.get('content-type') || '';
        if (!r.ok || ct.indexOf('text/html') === -1 || r.redirected) return null;
        return r.text();
      }).then(function (html) {
        if (html && html.length < 600000) putCache(key, html);
      }).catch(function () { /* ignore */ });
    } catch (e) { /* ignore */ }
  }
  function hoverPrefetch(e) {
    var a = e.target && e.target.closest ? e.target.closest('a[href]') : null;
    if (!a) return;
    if (a.target && a.target !== '_self') return;
    if (a.hasAttribute('download') || a.hasAttribute('data-pjax-skip')) return;
    var url;
    try { url = new URL(a.href, location.href); } catch (err) { return; }
    if (!prefetchable(url)) return;
    clearTimeout(prefetchTimer);
    prefetchTimer = setTimeout(function () { prefetch(url); }, PREFETCH_DELAY);
  }

  /* ---------- core navigation ---------- */
  function applyDoc(newDoc, finalUrl, opts) {
    var oldC = $('[data-pjax]');
    var newC = newDoc.querySelector('[data-pjax]');
    if (!oldC || !newC) return false;
    closeOverlays();
    var tmp = document.createElement('div');
    tmp.innerHTML = newC.outerHTML;
    var replacement = tmp.firstElementChild;
    if (!replacement) return false;
    oldC.replaceWith(replacement);
    syncShell(newDoc);
    if (opts.history === 'push') {
      var nextIdx = (typeof currentIdx === 'number' ? currentIdx : 0) + 1;
      try { history.pushState({ __pjaxKey: newKey(), __pjaxScroll: 0, __pjaxIdx: nextIdx }, '', finalUrl.href); } catch (e) { /* ignore */ }
      currentIdx = nextIdx;
      window.scrollTo(0, 0);
    } else if (opts.history === 'replace') {
      try {
        history.replaceState({ __pjaxKey: newKey(), __pjaxScroll: 0, __pjaxIdx: typeof currentIdx === 'number' ? currentIdx : 0 }, '', finalUrl.href);
      } catch (e) { /* ignore */ }
    } else if (opts.mode === 'pop') {
      window.scrollTo(0, typeof opts.scroll === 'number' ? opts.scroll : 0);
      var st = history.state;
      if (st && typeof st.__pjaxIdx === 'number') currentIdx = st.__pjaxIdx;
    } else if (opts.mode === 'form') {
      window.scrollTo(0, 0);
    }
    lastPath = location.pathname + location.search;
    return true;
  }

  function postSwap(newDoc, finalUrl, opts) {
    endProgress();
    var detail = { url: finalUrl.href, mode: opts.mode, doc: newDoc, hash: location.hash };
    document.dispatchEvent(new CustomEvent('jotty:pjax-after', { bubbles: true, detail: detail }));
    if (opts.mode === 'form') {
      if (opts.formOk) {
        var flash = $('.form-alert--success', newDoc);
        if (flash) {
          var msg = (flash.textContent || '').replace(/\s+/g, ' ').trim();
          if (msg) document.dispatchEvent(new CustomEvent('jotty:pjax-flash', { bubbles: true, detail: { message: msg, type: 'success' } }));
        }
      }
    }
    announce();
  }

  function navigate(url, opts) {
    opts = opts || {};
    var method = (opts.method || 'GET').toUpperCase();
    var requestKey = url.pathname + url.search;
    if (method === 'GET' && (opts.mode === 'push' || !opts.mode)) saveScroll();
    var mode = opts.mode || 'push';
    var seq = ++activeSeq;
    beginProgress(seq);
    cancelActiveTransition();

    if (method === 'POST') cache.clear();
    if (activeCtrl) { try { activeCtrl.abort(); } catch (e) { /* ignore */ } activeCtrl = null; }
    var cached = method === 'GET' ? getCache(requestKey) : null;
    if (cached) {
      handleHTML(cached, url, 200, mode, opts, seq);
      return;
    }
    var ctrl = new AbortController();
    activeCtrl = ctrl;
    var timedOut = false;
    var timer = setTimeout(function () { timedOut = true; try { ctrl.abort(); } catch (e) { /* ignore */ } }, TIMEOUT);

    var init = {
      method: method, credentials: 'same-origin', redirect: 'follow', signal: ctrl.signal,
      headers: { Accept: 'text/html', 'X-Requested-With': 'pjax' }
    };
    if (opts.body) {
      init.body = opts.body;
      init.headers['Content-Type'] = 'application/x-www-form-urlencoded;charset=UTF-8';
    }
    fetch(requestKey, init).then(function (resp) {
      var finalUrl;
      try { finalUrl = new URL(resp.url || requestKey, location.origin); } catch (e) { finalUrl = url; }
      var ct = resp.headers.get('content-type') || '';
      var isHTML = ct.indexOf('text/html') !== -1;
      if (method === 'GET' && url.hash) {
        try { finalUrl.hash = url.hash; } catch (e) { /* ignore */ }
      }
      if (method === 'POST') {
        if ((resp.status === 400 || resp.status === 422) && isHTML) {
          return resp.text().then(function (html) { return { html: html, finalUrl: finalUrl, status: resp.status, ok: false }; });
        }
        if (resp.status !== 200 || !isHTML) throw new Error('bad response');
        return resp.text().then(function (html) { return { html: html, finalUrl: finalUrl, status: resp.status, ok: true }; });
      }
      if (!resp.ok || !isHTML) throw new Error('bad response');
      return resp.text().then(function (html) {
        if (prefetchable(finalUrl) && !resp.redirected) putCache(requestKey, html);
        return { html: html, finalUrl: finalUrl, status: resp.status, ok: true };
      });
    }).then(function (res) {
      clearTimeout(timer);
      if (seq !== activeSeq || !res) return;
      handleHTML(res.html, res.finalUrl, res.status, mode, opts, seq, res.ok);
    }).catch(function () {
      clearTimeout(timer);
      if (seq !== activeSeq) return;
      if (timedOut) { /* fall through to full navigation */ }
      endProgress();
      fallback(opts, url);
    });
  }

  function handleHTML(html, finalUrl, status, mode, opts, seq, formOk) {
    if (seq !== activeSeq) return;
    var newDoc;
    try { newDoc = new DOMParser().parseFromString(html, 'text/html'); } catch (e) { newDoc = null; }
    var newC = newDoc && newDoc.querySelector('[data-pjax]');
    if (!newDoc || !newC || !newDoc.querySelector('.app-shell')) {
      endProgress();
      fallback(opts, finalUrl);
      return;
    }
    // Redirected to login (expired session etc.) must reload the whole app shell.
    if (finalUrl.pathname === '/login' && location.pathname !== '/login') {
      endProgress();
      fallback(opts, finalUrl);
      return;
    }
    var isForm = mode === 'form';
    var opts2 = {
      mode: mode, scroll: opts.scroll, formEl: opts.formEl,
      formOk: isForm ? (formOk !== false && status !== 400 && status !== 422) : false,
      history: mode === 'push' ? 'push' : (mode === 'replace' ? 'replace' : 'none')
    };
    if (isForm) {
      opts2.history = opts2.formOk ? (finalUrl.href !== location.href ? 'push' : 'replace') : 'none';
    }
    var trans;
    if (mode === 'pop') {
      trans = popTransition(location.pathname, finalUrl.pathname, popFromIdx, readIdx());
    } else if (isForm) {
      trans = { type: 'fade' };
    } else {
      trans = opts.transition || transitionForPaths(location.pathname, finalUrl.pathname);
    }
    cancelActiveTransition();
    applyWithTransition(newDoc, finalUrl, opts2, trans, seq, function () { postSwap(newDoc, finalUrl, opts2); });
  }

  function applyWithTransition(newDoc, finalUrl, opts, trans, seq, done) {
    var finish = function () { if (seq === activeSeq) { try { done(); } catch (e) { /* ignore */ } } };
    var focusIfCurrent = function () { if (seq === activeSeq && location.hash !== '#editor') focusMain(); };
    if (reduced()) {
      applyDoc(newDoc, finalUrl, opts);
      finish();
      focusIfCurrent();
      return;
    }
    var html = document.documentElement;
    if (document.startViewTransition) {
      html.setAttribute('data-nav-transition', trans.type);
      if (trans.type === 'axis') html.setAttribute('data-nav-dir', trans.dir || 'right');
      else html.removeAttribute('data-nav-dir');
      html.classList.add('is-pjax-animating');
      var applied = false;
      var cleaned = false;
      var vt = null;
      var doApply = function () {
        if (applied) return;
        applied = true;
        if (seq !== activeSeq) return;
        applyDoc(newDoc, finalUrl, opts);
      };
      var cleanup = function () {
        if (cleaned) return;
        cleaned = true;
        if (activeVT === vt) activeVT = null;
        if (!activeVT && !activeCancel) cleanupNavAttrs();
      };
      try {
        vt = document.startViewTransition(doApply);
        activeVT = vt;
        // The live shell (topbar, rail, admin tab bar incl. sliding pill) stays
        // visible: root snapshots are transparent (CSS) and the live content is
        // hidden only after the new snapshot has been captured.
        if (vt.ready && vt.ready.then) {
          vt.ready.then(function () {
            if (activeVT === vt) html.classList.add('is-pjax-live-hidden');
          }, function () { /* ignore */ });
        }
        if (vt.updateCallbackDone && vt.updateCallbackDone.then) vt.updateCallbackDone.then(finish, finish);
        else finish();
        var doneOnce = false;
        var onDone = function () {
          if (doneOnce) return;
          doneOnce = true;
          cleanup();
          focusIfCurrent();
        };
        if (vt.finished && vt.finished.then) vt.finished.then(onDone, onDone);
        setTimeout(onDone, 1400);
      } catch (e) {
        cleanupNavAttrs();
        doApply();
        finish();
        focusIfCurrent();
      }
      return;
    }

    /* Fallback: old content animates out (120ms axis / 90ms fade), then the
       new content is inserted and animates in (240ms axis / 210ms fade). */
    var oldEl = $('[data-pjax]');
    var isAxis = trans.type === 'axis';
    var dirLeft = trans.dir === 'left';
    var outMs = isAxis ? 120 : 90;
    var inMs = isAxis ? 240 : 210;
    var outKf = isAxis
      ? [{ opacity: 1, transform: 'translateX(0px)' }, { opacity: 0, transform: 'translateX(' + (dirLeft ? '16px' : '-16px') + ')' }]
      : [{ opacity: 1, transform: 'translateY(0px)' }, { opacity: 0, transform: 'translateY(0px)' }];
    var inKf = isAxis
      ? [{ opacity: 0, transform: 'translateX(' + (dirLeft ? '-32px' : '32px') + ')' }, { opacity: 1, transform: 'translateX(0px)' }]
      : [{ opacity: 0, transform: 'translateY(8px)' }, { opacity: 1, transform: 'translateY(0px)' }];
    var anims = [];
    var timers = [];
    var later = function (fn, ms) { var id = setTimeout(fn, ms); timers.push(id); return id; };
    var swapped = false;
    var cancel = function () {
      timers.forEach(clearTimeout);
      timers = [];
      anims.forEach(function (a) { try { a.cancel(); } catch (e) { /* ignore */ } });
      anims = [];
      cleanupNavAttrs();
      if (activeCancel === cancel) activeCancel = null;
    };
    html.setAttribute('data-nav-transition', trans.type);
    if (isAxis) html.setAttribute('data-nav-dir', trans.dir || 'right');
    html.classList.add('is-pjax-animating');
    activeCancel = cancel;

    var doSwap = function () {
      if (swapped) return;
      swapped = true;
      if (seq !== activeSeq) { cancel(); return; }
      applyDoc(newDoc, finalUrl, opts);
      var newEl = $('[data-pjax]');
      if (newEl && newEl.animate) {
        newEl.classList.add('pjax-animating');
        try {
          anims.push(newEl.animate(inKf, {
            duration: inMs, easing: 'cubic-bezier(0.05, 0.7, 0.1, 1)', fill: 'both'
          }));
        } catch (e) { /* ignore */ }
      }
      later(function () {
        cancel();
        finish();
        focusIfCurrent();
      }, inMs + 10);
    };

    if (oldEl && oldEl.animate) {
      try {
        oldEl.classList.add('pjax-leave');
        var outAnim = oldEl.animate(outKf, {
          duration: outMs, easing: isAxis ? 'cubic-bezier(0.3, 0, 0.8, 0.15)' : 'linear', fill: 'both'
        });
        anims.push(outAnim);
        outAnim.finished.then(doSwap, function () { /* cancelled */ });
        later(doSwap, outMs + 50);
        return;
      } catch (e) { /* fall through to direct swap */ }
    }
    doSwap();
  }

  /* ---------- click interception ---------- */
  document.addEventListener('click', function (e) {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    var a = e.target && e.target.closest ? e.target.closest('a[href]') : null;
    if (!a) return;
    if (a.hasAttribute('download') || a.hasAttribute('data-pjax-skip')) return;
    var target = a.getAttribute('target');
    if (target && target !== '_self') return;
    var rel = (a.getAttribute('rel') || '').toLowerCase().split(/\s+/);
    if (rel.indexOf('external') !== -1) return;
    var href = a.getAttribute('href');
    if (!href || href.charAt(0) === '#' || /^(javascript|mailto|tel|data):/i.test(href)) return;
    var url;
    try { url = new URL(a.href, location.href); } catch (err) { return; }
    if (url.origin !== location.origin) return;
    if (url.protocol !== 'http:' && url.protocol !== 'https:') return;
    if (skippedPath(url.pathname)) return;
    if (url.pathname === location.pathname && url.search === location.search && url.hash) return;
    if (url.href === location.href && !url.hash) { e.preventDefault(); return; }
    e.preventDefault();
    navigate(url, { mode: 'push', transition: transitionForPaths(location.pathname, url.pathname) });
  });

  /* ---------- forms: GET search/filter forms + admin POST forms (data-pjax-form) ---------- */
  document.addEventListener('submit', function (e) {
    var form = e.target;
    if (!form || form.tagName !== 'FORM' || e.defaultPrevented) return;
    if (form.hasAttribute('data-pjax-skip')) return;
    if ((form.getAttribute('enctype') || '').toLowerCase() === 'multipart/form-data' || form.querySelector('input[type="file"]')) return;
    var formTarget = form.getAttribute('target');
    if (formTarget && formTarget !== '_self') return;
    var method = (form.getAttribute('method') || 'get').toLowerCase();
    var action = form.getAttribute('action') || location.href;
    var url;
    try { url = new URL(action, location.href); } catch (err) { return; }
    if (url.origin !== location.origin || skippedPath(url.pathname)) return;
    if (url.protocol !== 'http:' && url.protocol !== 'https:') return;

    if (method === 'get') {
      e.preventDefault();
      var gfd = new FormData(form);
      if (e.submitter && e.submitter.name) gfd.append(e.submitter.name, e.submitter.value || '');
      var gsp = new URLSearchParams();
      gfd.forEach(function (v, k) { if (typeof v === 'string') gsp.append(k, v); });
      var dest = new URL(url.pathname, location.origin);
      dest.search = gsp.toString();
      dest.hash = url.hash || '';
      navigate(dest, { mode: 'push', transition: { type: 'fade' }, formEl: form });
      return;
    }
    if (method !== 'post') return;
    if (!form.hasAttribute('data-pjax-form')) return;
    e.preventDefault();
    var fd = new FormData(form);
    if (e.submitter && e.submitter.name) fd.append(e.submitter.name, e.submitter.value || '');
    var body = new URLSearchParams();
    fd.forEach(function (v, k) { if (typeof v === 'string') body.append(k, v); });
    navigate(pageURL(url.pathname + url.search), {
      mode: 'form', method: 'POST', body: body.toString(), formEl: form, transition: { type: 'fade' }
    });
  });

  /* ---------- back / forward ---------- */
  window.addEventListener('popstate', function () {
    var nowPath = location.pathname + location.search;
    if (nowPath === lastPath) return; // hash-only change
    var url = new URL(location.href);
    if (skippedPath(url.pathname)) return;
    var st = history.state;
    var scroll = st && typeof st.__pjaxScroll === 'number' ? st.__pjaxScroll : 0;
    popFromIdx = typeof currentIdx === 'number' ? currentIdx : 0;
    navigate(url, { mode: 'pop', scroll: scroll, direction: 'back' });
  });

  /* ---------- prefetch listeners (desktop hover / keyboard focus) ---------- */
  document.addEventListener('mouseover', function (e) {
    if (!window.matchMedia || !window.matchMedia('(hover: hover) and (min-width: 600px)').matches) return;
    hoverPrefetch(e);
  });
  document.addEventListener('focusin', function (e) {
    if (!window.matchMedia || !window.matchMedia('(hover: hover) and (min-width: 600px)').matches) return;
    hoverPrefetch(e);
  });
  document.addEventListener('mouseout', function () { clearTimeout(prefetchTimer); });

  window.JottyPjax = {
    enabled: true,
    navigate: function (href, options) {
      var url; try { url = new URL(href, location.href); } catch (e) { return; }
      if (url.origin === location.origin) navigate(url, options || { mode: 'push', transition: transitionForPaths(location.pathname, url.pathname) });
    },
    refresh: function () { navigate(pageURL(), { mode: 'replace', transition: { type: 'fade' } }); }
  };
  document.documentElement.classList.add('has-pjax');
})();
