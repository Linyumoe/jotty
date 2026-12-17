/* Jotty pjax — self-written same-origin no-refresh navigation (SPEC 3.17).
   Replaces only [data-pjax] inside [data-pjax-region]; keeps the app shell
   (topbar, rail, theme, scripts) alive. Falls back to full navigation on any
   error, timeout (8s) or when JavaScript is disabled. No dependencies. */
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

  function $(sel, root) { return (root || document).querySelector(sel); }
  function $$(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }
  function reduced() { return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches); }
  function newKey() { return 'p' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6); }
  function pageURL(path) { return new URL(path || (location.pathname + location.search), location.origin); }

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
      st.__pjaxScroll = window.scrollY || window.pageYOffset || 0;
      history.replaceState(st, '', location.href);
    } catch (e) { /* ignore */ }
  }
  (function initState() {
    try {
      var st = history.state && typeof history.state === 'object' ? history.state : {};
      if (!st.__pjaxKey) st.__pjaxKey = newKey();
      if (typeof st.__pjaxScroll !== 'number') st.__pjaxScroll = window.scrollY || 0;
      history.replaceState(st, '', location.href);
    } catch (e) { /* ignore */ }
  })();

  /* ---------- head/shell sync ---------- */
  function syncShell(newDoc) {
    if (newDoc.body && newDoc.body.className !== document.body.className) {
      document.body.className = newDoc.body.className;
    }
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
        try { h.focus({ preventScroll: true }); } catch (e) { try { h.focus(); } catch (e2) {} }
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
    var region = $('[data-pjax-region]');
    var newC = $('[data-pjax]', newDoc);
    if (!region || !newC) return false;
    closeOverlays();
    region.innerHTML = newC.outerHTML;
    syncShell(newDoc);
    if (opts.history === 'push') {
      try { history.pushState({ __pjaxKey: newKey(), __pjaxScroll: 0 }, '', finalUrl.href); } catch (e) { /* ignore */ }
    } else if (opts.history === 'replace') {
      try { history.replaceState({ __pjaxKey: newKey(), __pjaxScroll: 0 }, '', finalUrl.href); } catch (e) { /* ignore */ }
    }
    if (opts.history === 'push') {
      window.scrollTo(0, 0);
    } else if (opts.mode === 'pop') {
      window.scrollTo(0, typeof opts.scroll === 'number' ? opts.scroll : 0);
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
    if (location.hash !== '#editor') focusMain();
  }

  function navigate(url, opts) {
    opts = opts || {};
    var method = (opts.method || 'GET').toUpperCase();
    var requestKey = url.pathname + url.search;
    if (method === 'GET' && (opts.mode === 'push' || !opts.mode)) saveScroll();
    var mode = opts.mode || 'push';
    var seq = ++activeSeq;
    beginProgress(seq);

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
      fallback(opts, opts.mode === 'form' ? opts : pageURL(finalUrl.href));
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
      opts2.mode = 'form';
    }
    var direction = opts.direction || 'forward';
    if (mode === 'pop' && tabIndex(location.pathname) >= 0 && tabIndex(finalUrl.pathname) >= 0) {
      direction = tabIndex(finalUrl.pathname) > tabIndex(location.pathname) ? 'admin-right' : 'admin-left';
    }
    applyWithTransition(newDoc, finalUrl, opts2, direction, function () { postSwap(newDoc, finalUrl, opts2); });
  }

  function applyWithTransition(newDoc, finalUrl, opts, direction, done) {
    var finish = function () { try { done(); } catch (e) { /* ignore */ } };
    var useVT = !!document.startViewTransition && !reduced() && direction !== 'none';
    if (useVT) {
      document.documentElement.setAttribute('data-pjax-dir', direction);
      var cleaned = false;
      var cleanup = function () {
        if (cleaned) return;
        cleaned = true;
        document.documentElement.removeAttribute('data-pjax-dir');
      };
      try {
        var vt = document.startViewTransition(function () { applyDoc(newDoc, finalUrl, opts); });
        if (vt.updateCallbackDone && vt.updateCallbackDone.then) {
          vt.updateCallbackDone.then(finish, finish);
        } else {
          finish();
        }
        if (vt.finished && vt.finished.then) vt.finished.then(cleanup, cleanup);
        setTimeout(cleanup, 1200);
      } catch (e) {
        cleanup();
        applyDoc(newDoc, finalUrl, opts);
        finish();
      }
      return;
    }
    applyDoc(newDoc, finalUrl, opts);
    if (!reduced() && direction !== 'none') {
      var root = $('[data-pjax]');
      if (root) {
        root.classList.add('pjax-enter');
        if (direction === 'admin-right') root.classList.add('pjax-enter--right');
        else if (direction === 'admin-left') root.classList.add('pjax-enter--left');
        setTimeout(function () { root.classList.remove('pjax-enter', 'pjax-enter--right', 'pjax-enter--left'); }, 280);
      }
    }
    finish();
  }

  function directionFor(url, link) {
    var cur = tabIndex(location.pathname);
    var target = tabIndex(url.pathname);
    if (cur >= 0 && target >= 0 && cur !== target) return target > cur ? 'admin-right' : 'admin-left';
    if (link && link.closest && link.closest('.admin-tabs')) return 'forward';
    return 'forward';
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
    navigate(url, { mode: 'push', direction: directionFor(url, a) });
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
      navigate(dest, { mode: 'push', direction: 'forward', formEl: form });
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
      mode: 'form', method: 'POST', body: body.toString(), formEl: form, direction: 'none'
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
    navigate(url, { mode: 'pop', scroll: scroll, direction: 'back', scrollTop: false });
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
      if (url.origin === location.origin) navigate(url, options || { mode: 'push' });
    },
    refresh: function () { navigate(pageURL(), { mode: 'replace' }); }
  };
  document.documentElement.classList.add('has-pjax');
})();
