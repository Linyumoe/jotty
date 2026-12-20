/* Jotty (小记) — note card actions: copy, pin, delete, fold, inline edit and reactions.
 * Split from app.js (v0.21.0 behaviour-equivalent refactor); loaded as a
 * deferred classic script in order and shares the app global scope.
 */
'use strict';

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

// v0.23.2: after unpinning, put the card back at its chronological slot
// (server order: pinned first, then created_at DESC, id DESC) without reload.
function placeCardChronologically(list, card) {
  if (!list || !card) return;
  const created = card.dataset.created || '';
  const idNum = Number(card.dataset.noteId);
  const mineId = Number.isFinite(idNum) ? idNum : 0;
  const others = $$('.note-card', list).filter((c) => c !== card && c.dataset.pinned !== '1');
  let anchor = null;
  for (const c of others) {
    const cCreated = c.dataset.created || '';
    const cIdNum = Number(c.dataset.noteId);
    const cId = Number.isFinite(cIdNum) ? cIdNum : 0;
    if (cCreated < created || (cCreated === created && cId < mineId)) { anchor = c; break; }
  }
  list.insertBefore(card, anchor);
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
      } else {
        placeCardChronologically(list, card);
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
      const next = JottyCore.reconcileReactionResponse(active, pill.dataset.count, data);
      if (next.count <= 0) { pill.remove(); return; }
      clearReactionLeaving(pill);
      setPillState(pill, next.active, next.count);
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
    msg.textContent = `已为 ${username} 生成一次性临时密码，下次登录需修改。关闭后无法再次查看。`;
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

  // v3.37: one-click copy for rendered code blocks (cards, details, preview).
  const codeCopyEl = target.closest('[data-copy-code]');
  if (codeCopyEl) {
    const block = codeCopyEl.closest('.code-block');
    const codeEl = block ? block.querySelector('pre code') : null;
    const ok = codeEl ? await copyText(codeEl.textContent || '') : false;
    if (ok) {
      codeCopyEl.classList.add('is-copied');
      codeCopyEl.setAttribute('aria-label', '已复制');
      codeCopyEl.title = '已复制';
      clearTimeout(codeCopyEl._copyTimer);
      codeCopyEl._copyTimer = setTimeout(() => {
        codeCopyEl.classList.remove('is-copied');
        codeCopyEl.setAttribute('aria-label', '复制代码');
        codeCopyEl.title = '复制代码';
      }, 1500);
      toast('代码已复制', 'success', 2000);
    } else {
      toast('复制失败，请手动选择代码复制', 'error');
    }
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
    actionEl.setAttribute('aria-label', expanded ? '收起全文' : '展开全文');
    actionEl.title = expanded ? '收起全文' : '展开全文';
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
        ? '删除后进入回收站保留 7 天，同时写入操作日志。'
        : '删除后进入回收站，7 天内可恢复。',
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
    toast(isRealNote(card) ? '已移入回收站，7 天内可恢复' : '演示模式：笔记未真正删除', 'info');
    return;
  }
});

