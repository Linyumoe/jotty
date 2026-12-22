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

// v3.64: comment composers show a live "N/500" counter (code-point count, same
// as the server's rune limit). Re-synced after pjax swaps so a restored draft
// starts with the right number; the reply composer is a hidden form until opened.
function syncCommentCounter(form) {
  if (!form) return;
  const counter = $('[data-comment-counter]', form);
  if (!counter) return;
  const input = $('[data-comment-input]', form);
  const max = Number(input && input.getAttribute('maxlength')) || 500;
  const n = window.JottyCore ? window.JottyCore.commentCharCount(input ? input.value : '') : 0;
  counter.textContent = n + '/' + max;
  counter.classList.toggle('is-over', n > max);
}

function initCommentForms() {
  $$('[data-comment-form]').forEach((form) => syncCommentCounter(form));
}

document.addEventListener('input', (e) => {
  const target = e.target;
  if (!(target instanceof Element)) return;
  const input = target.closest('[data-comment-input]');
  if (!input) return;
  syncCommentCounter(input.closest('[data-comment-form]'));
});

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

  // v3.54: comment reply composer toggle (delegated so pjax swaps keep it).
  const replyToggle = target.closest('[data-reply-toggle]');
  if (replyToggle) {
    e.preventDefault();
    const comment = replyToggle.closest('.comment');
    const form = comment ? $('.comment-form--reply', comment) : null;
    if (!form) return;
    const opening = form.hidden;
    $$('.comment-form--reply').forEach((other) => {
      if (other === form || other.hidden) return;
      other.hidden = true;
      const otherToggle = other.closest('.comment') ? $('[data-reply-toggle]', other.closest('.comment')) : null;
      if (otherToggle) otherToggle.setAttribute('aria-expanded', 'false');
    });
    form.hidden = !opening;
    replyToggle.setAttribute('aria-expanded', opening ? 'true' : 'false');
    if (opening) {
      const ta = $('textarea', form);
      if (ta) ta.focus();
    }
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
