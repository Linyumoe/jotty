/* Jotty (小记) — compose rail, heatmap, settings, admin pages, recycle bin, API tokens and admin tabs.
 * Split from app.js (v0.21.0 behaviour-equivalent refactor); loaded as a
 * deferred classic script in order and shares the app global scope.
 */
'use strict';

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
// v0.25.0: a missing icon produces NO svg node — never an empty span,
// placeholder square or default dot. The icon key always comes from the
// server-side built-in whitelist (or the local picker whitelist).
function chipIconNode(icon, cls) {
  if (!icon || !/^[a-z0-9_]+$/.test(icon)) return null;
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  svg.setAttribute('class', 'icon icon--xs ' + cls);
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('focusable', 'false');
  const use = document.createElementNS(ns, 'use');
  use.setAttribute('href', '#i-' + icon);
  svg.appendChild(use);
  return svg;
}

function titleChipNode(title) {
  const chip = document.createElement('span');
  const c = title && title.color && /^[a-z]+$/.test(title.color) ? title.color : 'auto';
  chip.className = 'title-chip title-chip--' + c;
  chip.title = '头衔：' + title.name;
  chip.setAttribute('aria-label', '头衔：' + title.name);
  const icon = chipIconNode(title && title.icon, 'title-chip__icon');
  if (icon) chip.appendChild(icon);
  const text = document.createElement('span');
  text.className = 'title-chip__text';
  text.textContent = title.name;
  chip.appendChild(text);
  return chip;
}

function badgeChipNode(badge) {
  const chip = document.createElement('span');
  const c = badge && badge.color && /^[a-z]+$/.test(badge.color) ? badge.color : 'auto';
  chip.className = 'badge-chip badge-chip--' + c;
  chip.title = '徽标：' + badge.name;
  chip.setAttribute('aria-label', '徽标：' + badge.name);
  const icon = chipIconNode(badge && badge.icon, 'badge-chip__icon');
  if (icon) chip.appendChild(icon);
  const text = document.createElement('span');
  text.className = 'badge-chip__text';
  text.textContent = badge.name;
  chip.appendChild(text);
  return chip;
}

function renderProfileTitle(title) {
  ['[data-profile-title]', '[data-menu-title]'].forEach((sel) => {
    $$(sel).forEach((slot) => {
      slot.textContent = '';
      if (!title) { slot.hidden = true; return; }
      slot.appendChild(titleChipNode(title));
      slot.hidden = false;
    });
  });
  if (boot.viewer) {
    boot.viewer.title = title ? { id: title.id, name: title.name, color: title.color, icon: title.icon || '' } : null;
    boot.viewer.titleName = title ? title.name : '';
    boot.viewer.titleColor = title ? title.color : '';
    boot.viewer.titleIcon = title ? (title.icon || '') : '';
  }
}

// v0.25.0: same live preview for the badge chip in settings + sidebar menu.
function renderProfileBadge(badge) {
  ['[data-profile-badge]', '[data-menu-badge]'].forEach((sel) => {
    $$(sel).forEach((slot) => {
      slot.textContent = '';
      if (!badge) { slot.hidden = true; return; }
      slot.appendChild(badgeChipNode(badge));
      slot.hidden = false;
    });
  });
  if (boot.viewer) {
    boot.viewer.badgeName = badge ? badge.name : '';
    boot.viewer.badgeColor = badge ? badge.color : '';
    boot.viewer.badgeIcon = badge ? (badge.icon || '') : '';
  }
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
  const badgeWear = $('[data-badge-wear]');
  if (badgeWear && bindOnce(badgeWear, 'BadgeWear')) {
    badgeWear.addEventListener('click', async (e) => {
      const btn = e.target.closest('.title-option');
      if (!btn || btn.classList.contains('is-active') || btn.getAttribute('aria-busy') === 'true') return;
      const badgeId = btn.dataset.badgeId || '0';
      const csrf = badgeWear.dataset.csrf || boot.csrf || '';
      if (!csrf) { toast('页面令牌缺失，请刷新页面后重试', 'error'); return; }
      btn.setAttribute('aria-busy', 'true');
      try {
        const res = await fetch('/settings/badge', {
          method: 'POST', credentials: 'same-origin',
          headers: {
            'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8',
            'X-CSRF-Token': csrf,
            'X-Requested-With': 'fetch',
            Accept: 'application/json',
          },
          body: new URLSearchParams({ _csrf: csrf, badge_id: badgeId }).toString(),
        });
        let data = null;
        try { data = await res.json(); } catch (err) { /* ignore */ }
        if (!res.ok || !data || data.ok !== true) throw new Error((data && data.message) || '保存失败，请稍后重试');
        const applied = String(data.badgeId || 0);
        $$('.title-option', badgeWear).forEach((b) => {
          const on = (b.dataset.badgeId || '0') === applied;
          b.classList.toggle('is-active', on);
          b.setAttribute('aria-checked', on ? 'true' : 'false');
        });
        const active = $('.title-option.is-active', badgeWear);
        if (active && !reduceMotion()) {
          active.classList.add('is-popping');
          setTimeout(() => active.classList.remove('is-popping'), 480);
        }
        const badge = data.badge || null;
        const current = $('[data-current-badge]');
        if (current) current.textContent = badge ? badge.name : '不显示';
        renderProfileBadge(badge);
        toast(data.message || '徽标已更新', 'success');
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
// v3.38: hidden action forms (member / title / badge / recycle / token revoke)
// go through pjax's form mode so the page updates in place without a reload.
function pjaxSubmitForm(form) {
  if (!form || !window.JottyPjax || typeof window.JottyPjax.navigate !== 'function') return false;
  const action = form.getAttribute('action') || location.href;
  let url;
  try { url = new URL(action, location.href); } catch (e) { return false; }
  if (url.origin !== location.origin) return false;
  const body = new URLSearchParams();
  new FormData(form).forEach((v, k) => { if (typeof v === 'string') body.append(k, v); });
  if (typeof notePjaxFormSubmit === 'function') notePjaxFormSubmit();
  window.JottyPjax.navigate(new URL(url.pathname + url.search, location.origin), {
    mode: 'form', method: 'POST', body: body.toString(), formEl: form, transition: { type: 'fade' },
  });
  return true;
}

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
  if (pjaxSubmitForm(form)) return;
  form.submit();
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
