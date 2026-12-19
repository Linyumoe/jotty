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

// v0.26.1: .btn labels must stay a single text node next to the icon
// (SPEC v3.11 #37), so update the existing text node instead of a <span>.
function setOwnerMarkButtonLabel(toggle, text) {
  if (!toggle) return;
  let replaced = false;
  for (const node of Array.from(toggle.childNodes)) {
    if (node.nodeType === 3) {
      if (!replaced) { node.textContent = text; replaced = true; }
      else if (!node.textContent.trim()) node.remove();
    }
  }
  if (!replaced) toggle.appendChild(document.createTextNode(text));
}

// v0.26.1: live preview for the built-in「站长」identity chip toggle.
function applyOwnerMark(hidden) {
  ['[data-profile-owner-badge]', '[data-menu-owner-badge]'].forEach((sel) => {
    $$(sel).forEach((slot) => { slot.hidden = !!hidden; });
  });
  const toggle = $('[data-owner-mark-toggle]');
  if (toggle) {
    toggle.dataset.hidden = hidden ? '1' : '0';
    toggle.setAttribute('aria-pressed', hidden ? 'true' : 'false');
    setOwnerMarkButtonLabel(toggle, hidden ? '显示站长标识' : '摘下站长标识');
  }
  const state = $('[data-owner-mark-state]');
  if (state) state.textContent = hidden ? '已摘下' : '显示中';
  if (boot.viewer) boot.viewer.showOwnerBadge = !hidden;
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
  const ownerMark = $('[data-owner-mark-toggle]');
  if (ownerMark && bindOnce(ownerMark, 'OwnerMark')) {
    ownerMark.addEventListener('click', async () => {
      if (ownerMark.getAttribute('aria-busy') === 'true') return;
      const csrf = ownerMark.dataset.csrf || boot.csrf || '';
      if (!csrf) { toast('页面令牌缺失，请刷新页面后重试', 'error'); return; }
      const nextHidden = ownerMark.dataset.hidden === '1' ? '0' : '1';
      ownerMark.setAttribute('aria-busy', 'true');
      try {
        const res = await fetch('/settings/owner-badge', {
          method: 'POST', credentials: 'same-origin',
          headers: {
            'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8',
            'X-CSRF-Token': csrf,
            'X-Requested-With': 'fetch',
            Accept: 'application/json',
          },
          body: new URLSearchParams({ _csrf: csrf, hidden: nextHidden }).toString(),
        });
        let data = null;
        try { data = await res.json(); } catch (err) { /* ignore */ }
        if (!res.ok || !data || data.ok !== true) throw new Error((data && data.message) || '保存失败，请稍后重试');
        applyOwnerMark(!!data.hidden);
        toast(data.message || '站长身份标识已更新', 'success');
      } catch (err) {
        toast(err.message || '保存失败，请稍后重试', 'error');
      } finally {
        ownerMark.removeAttribute('aria-busy');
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
  const badgesDialog = $('[data-member-badges-dialog]');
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

    if (action === 'badges') {
      if (!badgesDialog || !activeRow) return;
      const nameEl = $('[data-member-badges-name]', badgesDialog);
      if (nameEl) nameEl.textContent = `${display}（@${username}）`;
      const granted = new Set((row.dataset.badgeGranted || '').split(',').filter(Boolean));
      const currentBadge = row.dataset.badgeId || '0';
      $$('[data-badge-grant]', badgesDialog).forEach((cb) => { cb.checked = granted.has(cb.value); });
      $$('[data-badge-wear-pick]', badgesDialog).forEach((r) => { r.checked = r.value === currentBadge; });
      if (!$('[data-badge-wear-pick]:checked', badgesDialog)) {
        const noneRadio = $('[data-badge-wear-pick][value="0"]', badgesDialog);
        if (noneRadio) noneRadio.checked = true;
      }
      const ownerMarkRow = $('[data-owner-mark-row]', badgesDialog);
      const ownerMarkCb = $('[data-owner-mark-visible]', badgesDialog);
      if (ownerMarkRow && ownerMarkCb) {
        const isOwnerRow = row.dataset.owner === '1';
        ownerMarkRow.hidden = !isOwnerRow;
        if (isOwnerRow) ownerMarkCb.checked = row.dataset.ownerBadgeVisible !== '0';
      }
      badgesDialog.showModal();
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
      message = `将永久删除 ${display}（@${username}）及其全部笔记、图片文件、头像、表情反应、头衔 / 徽标授予记录与会话，不可恢复。`;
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

  if (badgesDialog) {
    $$('[data-dialog-close]', badgesDialog).forEach((b) => b.addEventListener('click', () => badgesDialog.close()));
    badgesDialog.addEventListener('click', (e) => { if (e.target === badgesDialog) badgesDialog.close(); });
    const saveBtn = $('[data-member-badges-save]', badgesDialog);
    saveBtn?.addEventListener('click', () => {
      if (!activeRow) return;
      const wear = $('[data-badge-wear-pick]:checked', badgesDialog);
      const wearId = wear ? wear.value : '0';
      const granted = $$('[data-badge-grant]', badgesDialog).filter((cb) => cb.checked).map((cb) => cb.value);
      if (wearId !== '0' && !granted.includes(wearId)) granted.push(wearId);
      const payload = {
        action: 'badges', user_id: activeRow.dataset.userId, granted: granted.join(','), badge_id: wearId,
        owner_badge_visible: '',
      };
      const ownerMarkRow = $('[data-owner-mark-row]', badgesDialog);
      const ownerMarkCb = $('[data-owner-mark-visible]', badgesDialog);
      if (ownerMarkRow && !ownerMarkRow.hidden && ownerMarkCb) {
        payload.owner_badge_visible = ownerMarkCb.checked ? '1' : '0';
      }
      badgesDialog.close();
      submitHiddenForm('member-action-form', payload);
    });
  }
}

let titleCtx = null;
let titleDocBound = false;

async function onTitleDocClick(e) {
  if (!titleCtx) return;
  const { editDialog, deleteDialog, nameInput, nameError, preselectColor, preselectIcon, setEditingId } = titleCtx;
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
      preselectIcon(openBtn.dataset.titleIcon || card?.dataset.titleIcon || '');
    } else {
      nameInput.value = '';
      preselectColor('auto');
      preselectIcon('');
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
  const currentIcon = () => (editDialog && $('[data-title-icon-input]:checked', editDialog)?.value) || '';
  const syncPreview = () => {
    if (!preview) return;
    const name = (nameInput?.value || '').trim() || '头衔';
    preview.textContent = name;
    preview.className = 'title-chip title-chip--' + currentColor();
    const icon = chipIconNode(currentIcon(), 'title-chip__icon');
    if (icon) preview.insertBefore(icon, preview.firstChild);
  };
  const preselectColor = (color) => {
    const c = color && /^[a-z]+$/.test(color) ? color : 'auto';
    const input = $(`[data-title-color-input][value="${c}"]`, editDialog) || $('[data-title-color-input][value="auto"]', editDialog);
    if (input) input.checked = true;
    syncPreview();
  };
  const preselectIcon = (icon) => {
    const key = icon && /^[a-z0-9_]+$/.test(icon) ? icon : '';
    const input = $(`[data-title-icon-input][value="${key}"]`, editDialog) || $('[data-title-icon-input][value=""]', editDialog);
    if (input) input.checked = true;
    syncPreview();
  };

  titleCtx = {
    editDialog, deleteDialog, nameInput, nameError, preselectColor, preselectIcon,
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
    $$('[data-title-icon-input]', editDialog).forEach((r) => r.addEventListener('change', syncPreview));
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
        action: id ? 'update' : 'create', id: id || '', name, color: currentColor(), icon: currentIcon(),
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

let badgeCtx = null;
let badgeDocBound = false;

async function onBadgeDocClick(e) {
  if (!badgeCtx) return;
  const { editDialog, deleteDialog, nameInput, nameError, preselectColor, preselectIcon, setEditingId } = badgeCtx;
  const target = e.target;
  if (!(target instanceof Element)) return;
  const openBtn = target.closest('[data-badge-open]');
  if (!openBtn) return;
  const mode = openBtn.dataset.badgeOpen;
  const card = openBtn.closest('[data-badge-card]');
  if (mode === 'create' || mode === 'edit') {
    if (!editDialog) return;
    const id = mode === 'edit' ? (openBtn.dataset.badgeId || card?.dataset.badgeId || '') : '';
    setEditingId(id);
    const heading = $('[data-badge-edit-title]', editDialog);
    if (heading) heading.textContent = mode === 'edit' ? '编辑徽标' : '新建徽标';
    if (nameError) nameError.hidden = true;
    nameInput.classList.remove('is-invalid');
    if (mode === 'edit') {
      nameInput.value = openBtn.dataset.badgeName || card?.dataset.badgeName || '';
      preselectColor(openBtn.dataset.badgeColor || card?.dataset.badgeColor || 'auto');
      preselectIcon(openBtn.dataset.badgeIcon || card?.dataset.badgeIcon || '');
    } else {
      nameInput.value = '';
      preselectColor('auto');
      preselectIcon('');
    }
    editDialog.dataset.badgeId = id;
    editDialog.showModal();
    setTimeout(() => { nameInput.focus(); nameInput.select?.(); }, 40);
  } else if (mode === 'grant-all') {
    const name = openBtn.dataset.badgeName || card?.dataset.badgeName || '';
    const id = openBtn.dataset.badgeId || card?.dataset.badgeId || '';
    const ok = await confirmDialog({
      title: '将徽标授予全体成员？',
      message: `确定要把徽标「${name}」一次性授予当前全部成员吗？已持有该徽标的成员会自动跳过，且不会改变任何人的当前佩戴。`,
      confirmText: '确认授予全体',
    });
    if (!ok) return;
    submitHiddenForm('badge-action-form', { action: 'grant_all', id });
  } else if (mode === 'delete') {
    if (!deleteDialog) return;
    const name = openBtn.dataset.badgeName || card?.dataset.badgeName || '';
    const id = openBtn.dataset.badgeId || card?.dataset.badgeId || '';
    const nameEl = $('[data-badge-delete-name]', deleteDialog);
    if (nameEl) nameEl.textContent = name;
    deleteDialog.dataset.badgeId = id;
    deleteDialog.showModal();
  }
}

function initAdminBadges() {
  const editDialog = document.getElementById('badge-edit-dialog');
  const deleteDialog = document.getElementById('badge-delete-dialog');
  if (!editDialog && !deleteDialog) { badgeCtx = null; return; }
  if (!bindOnce(editDialog || deleteDialog, 'Badges')) return;
  const editForm = editDialog ? $('[data-badge-edit-form]', editDialog) : null;
  const nameInput = editDialog ? $('[data-badge-name-input]', editDialog) : null;
  const nameError = editDialog ? $('[data-badge-name-error]', editDialog) : null;
  const preview = editDialog ? $('[data-badge-preview]', editDialog) : null;
  let editingId = '';
  const zeroWidthRe = /[\u200B-\u200D\u2060\uFEFF]/;

  const currentColor = () => (editDialog && $('[data-badge-color-input]:checked', editDialog)?.value) || 'auto';
  const currentIcon = () => (editDialog && $('[data-badge-icon-input]:checked', editDialog)?.value) || '';
  const syncPreview = () => {
    if (!preview) return;
    const name = (nameInput?.value || '').trim() || '徽标';
    preview.textContent = name;
    preview.className = 'badge-chip badge-chip--' + currentColor();
    const icon = chipIconNode(currentIcon(), 'badge-chip__icon');
    if (icon) preview.insertBefore(icon, preview.firstChild);
  };
  const preselectColor = (color) => {
    const c = color && /^[a-z]+$/.test(color) ? color : 'auto';
    const input = $(`[data-badge-color-input][value="${c}"]`, editDialog) || $('[data-badge-color-input][value="auto"]', editDialog);
    if (input) input.checked = true;
    syncPreview();
  };
  const preselectIcon = (icon) => {
    const key = icon && /^[a-z0-9_]+$/.test(icon) ? icon : '';
    const input = $(`[data-badge-icon-input][value="${key}"]`, editDialog) || $('[data-badge-icon-input][value=""]', editDialog);
    if (input) input.checked = true;
    syncPreview();
  };

  badgeCtx = {
    editDialog, deleteDialog, nameInput, nameError, preselectColor, preselectIcon,
    setEditingId: (v) => { editingId = v; },
  };
  if (!badgeDocBound) { badgeDocBound = true; document.addEventListener('click', onBadgeDocClick); }

  if (editDialog) {
    $$('[data-dialog-close]', editDialog).forEach((b) => b.addEventListener('click', () => editDialog.close()));
    editDialog.addEventListener('click', (e) => { if (e.target === editDialog) editDialog.close(); });
    nameInput.addEventListener('input', () => {
      nameError.hidden = true;
      nameInput.classList.remove('is-invalid');
      syncPreview();
    });
    $$('[data-badge-color-input]', editDialog).forEach((r) => r.addEventListener('change', syncPreview));
    $$('[data-badge-icon-input]', editDialog).forEach((r) => r.addEventListener('change', syncPreview));
    const save = () => {
      const name = nameInput.value.trim();
      const len = Array.from(name).length;
      let err = '';
      if (len < 1 || len > 12) err = '徽标名称需为 1–12 个字符';
      else if (/[<>\u0000-\u001F\u007F]/.test(name) || zeroWidthRe.test(name)) err = '名称不能包含尖括号、控制字符或零宽字符';
      if (err) {
        nameError.textContent = err;
        nameError.hidden = false;
        nameInput.classList.add('is-invalid');
        nameInput.focus();
        return;
      }
      const id = editDialog.dataset.badgeId || '';
      editDialog.close();
      submitHiddenForm('badge-action-form', {
        action: id ? 'update' : 'create', id: id || '', name, color: currentColor(), icon: currentIcon(),
      });
    };
    $('[data-badge-edit-save]', editDialog)?.addEventListener('click', save);
    editForm?.addEventListener('submit', (e) => { e.preventDefault(); save(); });
    nameInput.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') { e.preventDefault(); save(); }
    });
  }

  if (deleteDialog) {
    $$('[data-dialog-close]', deleteDialog).forEach((b) => b.addEventListener('click', () => deleteDialog.close()));
    deleteDialog.addEventListener('click', (e) => { if (e.target === deleteDialog) deleteDialog.close(); });
    $('[data-badge-delete-confirm]', deleteDialog)?.addEventListener('click', () => {
      const id = deleteDialog.dataset.badgeId || '';
      deleteDialog.close();
      submitHiddenForm('badge-action-form', { action: 'delete', id });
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

  // v0.26.0: import an export ZIP back into the site (same page).
  const importForm = $('[data-import-form]');
  const importDialog = document.getElementById('import-confirm-dialog');
  const importFile = $('[data-import-file]');
  const importAck = $('[data-import-ack]');
  const importOpen = $('[data-import-open]');
  const importConfirm = $('[data-import-confirm]');
  if (importForm && importDialog && importFile && importAck && importOpen && importConfirm) {
    const syncImport = () => {
      const picked = importFile.files && importFile.files.length > 0;
      importOpen.disabled = !(picked && importAck.checked);
    };
    importFile.addEventListener('change', syncImport);
    importAck.addEventListener('change', syncImport);
    syncImport();
    importOpen.addEventListener('click', () => {
      if (importOpen.disabled) return;
      const f = importFile.files && importFile.files[0];
      const nameEl = $('[data-import-filename]', importDialog);
      if (nameEl) nameEl.textContent = f ? f.name : '所选 ZIP';
      importDialog.showModal();
    });
    $$('[data-dialog-close]', importDialog).forEach((b) => b.addEventListener('click', () => importDialog.close()));
    importDialog.addEventListener('click', (e) => { if (e.target === importDialog) importDialog.close(); });
    importConfirm.addEventListener('click', () => {
      importConfirm.disabled = true;
      importDialog.close();
      importOpen.disabled = true;
      importOpen.textContent = '正在导入，请稍候…';
      importForm.submit();
    });
  }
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

