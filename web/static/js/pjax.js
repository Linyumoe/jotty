/* Jotty pjax — self-written no-refresh navigation (SPEC 3.17, v3.9–v3.11).
   Swaps only [data-pjax]; the shell stays alive. Node-level DOM morph keeps
   unchanged blocks (state, focus, running animations) and animates only the
   blocks that were added or removed; the restrained cross-fade (old 60ms →
   new 140ms, opacity only) is the fallback when the structure differs too
   much. No blank frame, cross-shell responses fall back to a full load. */
(function () {
  'use strict';
  if (window.__jottyPjaxLoaded) return;
  window.__jottyPjaxLoaded = true;

  var TIMEOUT = 8000;
  var PROGRESS_DELAY = 250; 
  var OUT_MS = 60;          
  var IN_MS = 140;
  var IN_DELAY = 40;        
  var LEAVE_MS = 120;       
  var progressTimer = null;
  var progressHideTimer = null;
  var activeCtrl = null;
  var activeSeq = 0;
  var lastPath = location.pathname + location.search;
  var activeCancel = null;
  var pendingLeave = [];

  function $(sel, root) { return (root || document).querySelector(sel); }
  function $$(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }
  function reduced() { return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches); }
  function pageURL(path) { return new URL(path || (location.pathname + location.search), location.origin); }
  function jumpTo(y) {
    try { window.scrollTo({ top: y, left: 0, behavior: 'instant' }); }
    catch (e) { window.scrollTo(0, y); }
  }

  function skippedPath(path) {
    return path === '/__health' || path === '/feed.xml' || path === '/install' || path === '/install.php' ||
      path === '/logout' || path === '/search'  ||
      path.indexOf('/media/') === 0 || path.indexOf('/avatar/') === 0 ||
      path.indexOf('/assets/') === 0 || path.indexOf('/__') === 0;
  }

  var TAB_ORDER = ['/admin', '/admin/site', '/admin/appearance', '/admin/storage', '/admin/members',
    '/admin/titles', '/admin/notes', '/admin/export', '/admin/logs', '/admin/system'];
  function tabIndex(path) { return TAB_ORDER.indexOf(path); }

  function currentShell() {
    var b = document.body;
    var s = b && b.getAttribute('data-shell');
    if (s === 'admin' || s === 'app') return s;
    return document.querySelector('#admin-main') ? 'admin' : 'app';
  }
  function shellForPath(path) {
    return (path === '/admin' || path.indexOf('/admin/') === 0) ? 'admin' : 'app';
  }
  function shellMismatch(url) { return shellForPath(url.pathname) !== currentShell(); }
  function containerFor(shell) { return shell === 'admin' ? '#admin-content' : '#app-main'; }
  function containerSafe(el) {
    if (!el) return false;
    if (el.querySelector('.rail, .topbar, .admin-tabs, .site-footer, .app-shell, .main-col')) return false;
    return true;
  }
  function shellIntact(shell) {
    var one = function (sel) { return document.querySelectorAll(sel).length; };
    if (one('.rail') > 1 || one('.topbar') > 1 || one('.site-footer') > 1) return false;
    var tabs = one('.admin-tabs');
    if (shell === 'admin' ? tabs !== 1 : tabs !== 0) return false;
    if (one('[data-pjax]') !== 1) return false;
    var b = document.body;
    if (b && b.getAttribute('data-shell') && b.getAttribute('data-shell') !== shell) return false;
    return true;
  }

  

  function axisRight(fromPath, toPath) {
    var fc = tabIndex(fromPath), tc = tabIndex(toPath);
    if (fc >= 0 && tc >= 0 && fc !== tc) return tc > fc ? { type: 'axis', dir: 'right' } : { type: 'axis', dir: 'left' };
    return null;
  }
  function axisOptIn() {
    return document.documentElement.getAttribute('data-nav-mode') === 'axis';
  }
  function transitionForPaths(fromPath, toPath) {
    if (axisOptIn()) {
      var a = axisRight(fromPath, toPath);
      if (a) return a;
    }
    return { type: 'fade' };
  }
  function popTransition(fromPath, toPath) {
    return (axisOptIn() && axisRight(fromPath, toPath)) || { type: 'fade' };
  }
  function cleanupNavAttrs() {
    var html = document.documentElement;
    html.removeAttribute('data-nav-transition');
    html.removeAttribute('data-nav-dir');
    html.classList.remove('is-pjax-animating');
    $$('[data-pjax].pjax-animating').forEach(function (el) { el.classList.remove('pjax-animating'); });
  }
  function flushLeaving() {
    pendingLeave.forEach(function (n) { if (n.parentNode) n.parentNode.removeChild(n); });
    pendingLeave = [];
  }
  function cancelActiveTransition() {
    var cancel = activeCancel;
    activeCancel = null;
    if (cancel) { try { cancel(); } catch (e) { } }
    flushLeaving();
    cleanupNavAttrs();
  }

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

  function saveScroll() {
    if (!history.replaceState) return;
    try {
      var st = history.state && typeof history.state === 'object' ? history.state : {};
      st.__pjaxScroll = window.scrollY || window.pageYOffset || 0;
      history.replaceState(st, '', location.href);
    } catch (e) { }
  }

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

  // v3.18–v3.21: mirror shell-level sidebar state from the new document.
  // Search value / hidden inputs / chip state update in place; the calendar
  // section (a small changed block) is swapped as a whole.
  function syncSidebar(newDoc) {
    var form = $('.sidebar-search'), nf = $('.sidebar-search', newDoc);
    if (!form || !nf) return;
    var inp = $('.sidebar-search__input', form), nin = $('.sidebar-search__input', nf);
    if (inp && nin && document.activeElement !== inp) {
      inp.value = nin.value;
      var clr = $('.sidebar-search__clear', form);
      if (clr) clr.hidden = !nin.value;
    }
    ['tag', 'date'].forEach(function (n) {
      var h = $('input[name="' + n + '"]', form), nh = $('input[name="' + n + '"]', nf);
      if (h && nh) h.value = nh.value;
      else if (h && !nh) h.parentNode.removeChild(h);
      else if (!h && nh) form.appendChild(nh.cloneNode(true));
    });
    var nact = null;
    $$('.side-chip.is-active', newDoc).forEach(function (a) { nact = a.getAttribute('data-sidebar-chip'); });
    $$('.side-chip').forEach(function (a) { a.classList.toggle('is-active', a.getAttribute('data-sidebar-chip') === nact); });
    var cal = $('.sidebar-calendar'), ncal = $('.sidebar-calendar', newDoc);
    if (cal && ncal && cal.innerHTML !== ncal.innerHTML) cal.innerHTML = ncal.innerHTML;
  }

  function syncShell(newDoc) {
    if (newDoc.body && newDoc.body.className !== document.body.className) {
      document.body.className = newDoc.body.className;
    }
    syncAdminTabs(newDoc);
    syncSidebar(newDoc);
    var newRail = {};
    $$('.rail__nav .rail__item', newDoc).forEach(function (a) { newRail[a.getAttribute('href')] = a; });
    $$('.rail__nav .rail__item').forEach(function (a) {
      var m = newRail[a.getAttribute('href')];
      a.classList.toggle('is-active', !!(m && m.classList.contains('is-active')));
      if (m && m.hasAttribute('aria-current')) a.setAttribute('aria-current', m.getAttribute('aria-current'));
      else a.removeAttribute('aria-current');
    });
    document.title = newDoc.title;
    var bootOld = document.getElementById('jotty-boot');
    var bootNew = newDoc.getElementById('jotty-boot');
    if (bootOld && bootNew) bootOld.textContent = bootNew.textContent;
  }

  function closeOverlays() {
    $$('dialog[open]').forEach(function (d) { try { d.close(); } catch (e) { } });
    var panel = $('[data-avatar-panel]');
    if (panel) panel.hidden = true;
    var tog = $('[data-avatar-toggle]');
    if (tog) tog.setAttribute('aria-expanded', 'false');
    document.dispatchEvent(new CustomEvent('jotty:pjax-before-swap', { bubbles: true }));
  }

  function focusMain() {
    if (location.hash === '#editor') return;
    var h = $('[data-pjax] h1');
    if (!h) return;
    if (!h.hasAttribute('tabindex')) h.setAttribute('tabindex', '-1');
    try { h.focus({ preventScroll: true }); } catch (e) { }
  }

  function fallback(opts, url) {
    if (opts && opts.formEl) {
      try { opts.formEl.submit(); return; } catch (e) { }
    }
    if (opts && opts.mode === 'pop') { location.reload(); return; }
    location.assign(url.href);
  }

  function buildReplacement(newDoc) {
    var newC = newDoc.querySelector('[data-pjax]');
    if (!newC || !containerSafe(newC)) return null;
    var tmp = document.createElement('div');
    tmp.innerHTML = newC.outerHTML;
    var rep = tmp.firstElementChild;
    if (!rep || !containerSafe(rep)) return null;
    return rep;
  }

  function finishSwap(newDoc, finalUrl, opts) {
    syncShell(newDoc);
    if (opts.history === 'push') {
      try { history.pushState({ __pjaxScroll: 0 }, '', finalUrl.href); } catch (e) { }
      jumpTo(0);
    } else if (opts.history === 'replace') {
      try { history.replaceState({ __pjaxScroll: 0 }, '', finalUrl.href); } catch (e) { }
    } else if (opts.mode === 'pop') {
      jumpTo(typeof opts.scroll === 'number' ? opts.scroll : 0);
    } else if (opts.mode === 'form') {
      jumpTo(0);
    }
    lastPath = location.pathname + location.search;
  }

  

  var RUNTIME_ATTR = /^data-(jotty|staggered|submit-guarded|count|bound)/;

  function morphKey(node) {
    if (!node || node.nodeType !== 1) return null;
    var k = node.getAttribute('data-morph-key') || node.id;
    return k ? node.tagName + '|' + k : null;
  }

  function styleDecls(el) {
    var raw = el.getAttribute('style') || '';
    var out = [];
    raw.split(';').forEach(function (d) {
      if (d.trim()) out.push(d.trim());
    });
    return out;
  }
  function propOf(decl) { return decl.split(':')[0].trim().toLowerCase(); }

  
  function syncStyle(oldEl, newEl) {
    var next = styleDecls(newEl);
    var have = {};
    next.forEach(function (d) { have[propOf(d)] = true; });
    styleDecls(oldEl).forEach(function (d) {
      var p = propOf(d);
      if (p.indexOf('--') === 0 && !have[p]) next.push(d);
    });
    var css = next.join('; ');
    if ((oldEl.getAttribute('style') || '') === css) return;
    if (css) oldEl.setAttribute('style', css); else oldEl.removeAttribute('style');
  }

  function syncAttrs(oldEl, newEl) {
    var i, a;
    for (i = oldEl.attributes.length - 1; i >= 0; i--) {
      a = oldEl.attributes[i];
      if (a.name === 'style') continue;
      if (newEl.hasAttribute(a.name)) continue;
      if (RUNTIME_ATTR.test(a.name)) continue; 
      oldEl.removeAttribute(a.name);
    }
    for (i = 0; i < newEl.attributes.length; i++) {
      a = newEl.attributes[i];
      if (a.name === 'style') continue;
      if (oldEl.getAttribute(a.name) !== a.value) oldEl.setAttribute(a.name, a.value);
    }
    syncStyle(oldEl, newEl);
  }

  
  function syncFormValue(oldEl, newEl) {
    var tag = oldEl.tagName;
    if (tag === 'INPUT') {
      var type = (oldEl.getAttribute('type') || '').toLowerCase();
      if (type === 'checkbox' || type === 'radio') {
        if (oldEl.checked !== newEl.checked) oldEl.checked = newEl.checked;
        return;
      }
      if (document.activeElement === oldEl) return;
      if (oldEl.value !== oldEl.defaultValue) return; 
      var nv = newEl.getAttribute('value');
      if (nv !== null && oldEl.value !== nv) oldEl.value = nv;
    } else if (tag === 'TEXTAREA') {
      if (document.activeElement === oldEl) return;
      if (oldEl.value !== oldEl.defaultValue) return;
      if (oldEl.value !== newEl.value) oldEl.value = newEl.value;
    } else if (tag === 'SELECT') {
      if (oldEl.value !== newEl.value) oldEl.value = newEl.value;
    }
  }

  function morphNode(oldEl, newEl, stats, depth) {
    syncAttrs(oldEl, newEl);
    syncFormValue(oldEl, newEl);
    morphChildren(oldEl, newEl, stats, depth);
  }

  function morphChildren(oldParent, newParent, stats, depth) {
    var pool = Array.prototype.slice.call(oldParent.childNodes);
    var result = [];
    Array.prototype.slice.call(newParent.childNodes).forEach(function (nc) {
      var idx = findMatch(pool, nc);
      var match = idx === -1 ? null : pool.splice(idx, 1)[0];
      if (match) {
        if (match.nodeType === 1) morphNode(match, nc, stats, depth + 1);
        else if (match.nodeValue !== nc.nodeValue) match.nodeValue = nc.nodeValue;
        result.push(match);
      } else {
        var adopted = nc;
        try { adopted = document.importNode(nc, true); } catch (e) { adopted = nc; }
        if (adopted.nodeType === 1) {
          stats.added.push(adopted);
          if (depth === 0) stats.topAdded++;
        }
        result.push(adopted);
      }
    });

    
    var removedSet = pool;
    var ref = oldParent.firstChild;
    result.forEach(function (node) {
      while (ref && removedSet.indexOf(ref) !== -1) ref = ref.nextSibling;
      if (ref === node) { ref = node.nextSibling; return; }
      oldParent.insertBefore(node, ref);
    });

    removedSet.forEach(function (node) {
      if (node.nodeType === 1) {
        stats.removed.push(node);
        if (depth === 0) stats.topRemoved++;
      } else if (node.parentNode) {
        node.parentNode.removeChild(node);
      }
    });
  }

  function morphContainer(oldEl, rep) {
    var stats = { added: [], removed: [], topAdded: 0, topRemoved: 0 };
    morphNode(oldEl, rep, stats, -1);
    return stats;
  }

  function elementChildren(el) {
    return Array.prototype.filter.call(el.childNodes, function (n) { return n.nodeType === 1; });
  }

  
  function findMatch(pool, nc) {
    var k = morphKey(nc), i, oc;
    if (k) for (i = 0; i < pool.length; i++) if (pool[i].nodeType === 1 && morphKey(pool[i]) === k) return i;
    for (i = 0; i < pool.length; i++) {
      oc = pool[i];
      if (oc.nodeType !== nc.nodeType) continue;
      if (nc.nodeType === 1 && (oc.tagName !== nc.tagName || morphKey(oc))) continue;
      return i;
    }
    return -1;
  }

  function planMorph(oldEl, rep) {
    if (!oldEl || !rep || oldEl.tagName !== rep.tagName) return null;
    var pool = elementChildren(oldEl), added = 0, total = 0;
    elementChildren(rep).forEach(function (nc) {
      total++;
      var idx = findMatch(pool, nc);
      if (idx === -1) added++; else pool.splice(idx, 1);
    });
    return { total: total, added: added, removed: pool.length };
  }

  
  function morphWorthwhile(plan) {
    if (!plan || plan.total === 0) return false;
    return plan.added + plan.removed < Math.max(1, Math.ceil(plan.total * 0.6));
  }

  function animateBlocks(stats) {
    var animated = false;
    stats.added.forEach(function (node) {
      if (!node.classList) return;
      node.classList.add('pjax-enter');
      node.addEventListener('animationend', function () { node.classList.remove('pjax-enter'); }, { once: true });
      animated = true;
    });
    stats.removed.forEach(function (node) {
      if (!node.parentNode) return;
      if (!node.classList) { node.parentNode.removeChild(node); return; }
      node.classList.add('pjax-leave-block');
      pendingLeave.push(node);
      setTimeout(function () {
        if (node.parentNode) node.parentNode.removeChild(node);
        var i = pendingLeave.indexOf(node);
        if (i !== -1) pendingLeave.splice(i, 1);
      }, LEAVE_MS + 40);
      animated = true;
    });
    return animated;
  }

  function applyMorph(newDoc, finalUrl, opts, rep) {
    var oldEl = $('[data-pjax]');
    if (!oldEl || !rep) return null;
    if (!morphWorthwhile(planMorph(oldEl, rep))) return null;
    closeOverlays();
    var stats = morphContainer(oldEl, rep);
    finishSwap(newDoc, finalUrl, opts);
    var animated = reduced() ? false : animateBlocks(stats);
    if (!animated) flushLeaving();
    return { animated: animated };
  }

  function applyDoc(newDoc, finalUrl, opts) {
    var oldC = $('[data-pjax]');
    var rep = buildReplacement(newDoc);
    if (!oldC || !rep) return false;
    closeOverlays();
    oldC.replaceWith(rep);
    finishSwap(newDoc, finalUrl, opts);
    return true;
  }

  
  function applyStacked(newDoc, finalUrl, opts, trans, rep) {
    var oldEl = $('[data-pjax]');
    if (!oldEl || !rep || !oldEl.animate || !rep.animate || !oldEl.parentNode) {
      return applyDoc(newDoc, finalUrl, opts);
    }
    closeOverlays();
    var parent = oldEl.parentNode;
    var prevPos = parent.style.position;
    if (getComputedStyle(parent).position === 'static') parent.style.position = 'relative';
    var pr = parent.getBoundingClientRect();
    var or = oldEl.getBoundingClientRect();
    oldEl.removeAttribute('data-pjax');
    oldEl.setAttribute('data-pjax-leaving', '');
    oldEl.classList.add('pjax-leave');
    oldEl.style.position = 'absolute';
    oldEl.style.left = (or.left - pr.left) + 'px';
    oldEl.style.top = (or.top - pr.top) + 'px';
    oldEl.style.width = or.width + 'px';
    oldEl.style.maxWidth = 'none';
    oldEl.style.margin = '0';
    oldEl.style.pointerEvents = 'none';
    oldEl.style.zIndex = '1';
    parent.insertBefore(rep, oldEl.nextSibling);
    finishSwap(newDoc, finalUrl, opts);

    var isAxis = trans.type === 'axis';
    var dirLeft = trans.dir === 'left';
    var outMs = isAxis ? 120 : OUT_MS;
    var inDelay = isAxis ? 40 : IN_DELAY;
    var inMs = isAxis ? 160 : IN_MS;
    var outKf = isAxis
      ? [{ opacity: 1, transform: 'translateX(0px)' }, { opacity: 0, transform: 'translateX(' + (dirLeft ? '16px' : '-16px') + ')' }]
      : [{ opacity: 1 }, { opacity: 0 }];
    var inKf = isAxis
      ? [{ opacity: 0, transform: 'translateX(' + (dirLeft ? '-32px' : '32px') + ')' }, { opacity: 1, transform: 'translateX(0px)' }]
      : [{ opacity: 0 }, { opacity: 1 }];
    var anims = [];
    try {
      anims.push(oldEl.animate(outKf, {
        duration: outMs, easing: isAxis ? 'cubic-bezier(0.3, 0, 0.8, 0.15)' : 'linear', fill: 'both'
      }));
      rep.classList.add('pjax-animating');
      anims.push(rep.animate(inKf, {
        duration: inMs, delay: inDelay, easing: 'cubic-bezier(0.05, 0.7, 0.1, 1)', fill: 'both'
      }));
    } catch (e) { }
    var finished = false;
    var finish = function () {
      if (finished) return;
      finished = true;
      anims.forEach(function (a) { try { a.cancel(); } catch (e) { } });
      anims = [];
      if (oldEl.parentNode) oldEl.parentNode.removeChild(oldEl);
      rep.classList.remove('pjax-animating');
      parent.style.position = prevPos;
    };
    return { done: finish, total: inDelay + inMs + 10, cancel: finish };
  }

  function postSwap(newDoc, finalUrl, opts) {
    endProgress();
    if (!shellIntact(currentShell())) {
      if (opts && opts.formEl) { try { opts.formEl.submit(); return; } catch (e) { } }
      location.assign(finalUrl.href);
      return;
    }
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

    if (activeCtrl) { try { activeCtrl.abort(); } catch (e) { } activeCtrl = null; }
    var ctrl = new AbortController();
    activeCtrl = ctrl;
    var timedOut = false;
    var timer = setTimeout(function () { timedOut = true; try { ctrl.abort(); } catch (e) { } }, TIMEOUT);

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
        try { finalUrl.hash = url.hash; } catch (e) { }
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
        return { html: html, finalUrl: finalUrl, status: resp.status, ok: true };
      });
    }).then(function (res) {
      clearTimeout(timer);
      if (seq !== activeSeq || !res) return;
      handleHTML(res.html, res.finalUrl, res.status, mode, opts, seq, res.ok);
    }).catch(function () {
      clearTimeout(timer);
      if (seq !== activeSeq) return;
      if (timedOut) { }
      endProgress();
      fallback(opts, url);
    });
  }

  function handleHTML(html, finalUrl, status, mode, opts, seq, formOk) {
    if (seq !== activeSeq) return;
    var newDoc;
    try { newDoc = new DOMParser().parseFromString(html, 'text/html'); } catch (e) { newDoc = null; }
    var shell = currentShell();
    var newShell = newDoc && newDoc.body ? newDoc.body.getAttribute('data-shell') : '';
    var newC = newDoc ? newDoc.querySelector(containerFor(shell)) : null;
    var shellOK = !!newDoc && !!newC && !!newDoc.querySelector('.app-shell') &&
      newDoc.querySelectorAll('[data-pjax]').length === 1 &&
      shellForPath(finalUrl.pathname) === shell &&
      (!newShell || newShell === shell) &&
      containerSafe(newC);
    if (!shellOK) {
      endProgress();
      fallback(opts, finalUrl);
      return;
    }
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
      trans = popTransition(location.pathname, finalUrl.pathname);
    } else if (isForm) {
      trans = { type: 'fade' };
    } else {
      trans = opts.transition || transitionForPaths(location.pathname, finalUrl.pathname);
    }
    cancelActiveTransition();
    applyWithTransition(newDoc, finalUrl, opts2, trans, seq, function () { postSwap(newDoc, finalUrl, opts2); });
  }

  function applyWithTransition(newDoc, finalUrl, opts, trans, seq, done) {
    var finish = function () { if (seq === activeSeq) { try { done(); } catch (e) { } } };
    var focusIfCurrent = function () { if (seq === activeSeq && location.hash !== '#editor') focusMain(); };
    var rep = buildReplacement(newDoc);
    if (!$('[data-pjax]') || !rep) {
      applyDoc(newDoc, finalUrl, opts);
      finish();
      focusIfCurrent();
      return;
    }

    
    var morphed = applyMorph(newDoc, finalUrl, opts, rep);
    if (morphed) {
      finish();
      focusIfCurrent();
      return;
    }

    if (reduced()) {
      applyDoc(newDoc, finalUrl, opts);
      finish();
      focusIfCurrent();
      return;
    }

    
    var html = document.documentElement;
    html.setAttribute('data-nav-transition', trans.type);
    if (trans.type === 'axis') html.setAttribute('data-nav-dir', trans.dir || 'right');
    else html.removeAttribute('data-nav-dir');
    html.classList.add('is-pjax-animating');
    var stacked = applyStacked(newDoc, finalUrl, opts, trans, rep);
    var settled = false;
    var settleTimer = 0;
    var cancel = function () {
      clearTimeout(settleTimer);
      if (stacked && typeof stacked === 'object') { try { stacked.cancel(); } catch (e) { } }
      cleanupNavAttrs();
      if (activeCancel === cancel) activeCancel = null;
    };
    activeCancel = cancel;
    var settle = function () {
      if (settled) return;
      settled = true;
      if (stacked && typeof stacked === 'object') { try { stacked.done(); } catch (e) { } }
      cleanupNavAttrs();
      if (activeCancel === cancel) activeCancel = null;
      finish();
      focusIfCurrent();
    };
    if (!stacked || typeof stacked !== 'object') {
      settle();
      return;
    }
    settleTimer = setTimeout(settle, stacked.total);
  }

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
    if (shellMismatch(url)) return;
    if (url.pathname === location.pathname && url.search === location.search && url.hash) return;
    if (url.href === location.href && !url.hash) { e.preventDefault(); return; }
    e.preventDefault();
    var trans = transitionForPaths(location.pathname, url.pathname);
    if (a.getAttribute('data-nav-transition') === 'axis') {
      trans = axisRight(location.pathname, url.pathname) || { type: 'fade' };
    }
    navigate(url, { mode: 'push', transition: trans });
  });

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
    if (shellMismatch(url)) return; // v3.9 #34 — cross-shell submit stays a full page load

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

  window.addEventListener('popstate', function () {
    var nowPath = location.pathname + location.search;
    if (nowPath === lastPath) return; // hash-only change
    var url = new URL(location.href);
    if (skippedPath(url.pathname)) return;
    if (shellMismatch(url)) { location.reload(); return; }
    var st = history.state;
    var scroll = st && typeof st.__pjaxScroll === 'number' ? st.__pjaxScroll : 0;
    navigate(url, { mode: 'pop', scroll: scroll });
  });

  window.JottyPjax = {
    enabled: true,
    navigate: function (href, options) {
      var url; try { url = new URL(href, location.href); } catch (e) { return; }
      if (url.origin !== location.origin) return;
      if (shellMismatch(url)) { location.assign(url.href); return; }
      navigate(url, options || { mode: 'push', transition: transitionForPaths(location.pathname, url.pathname) });
    },
    refresh: function () { navigate(pageURL(), { mode: 'replace', transition: { type: 'fade' } }); }
  };
  document.documentElement.classList.add('has-pjax');
})();
