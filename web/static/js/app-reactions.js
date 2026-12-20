/* Split from app-notes.js (behaviour-equivalent refactor); shares the app global scope. */
'use strict';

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
