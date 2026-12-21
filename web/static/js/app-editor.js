/* Jotty (小记) — compose editor: toolbar, draft, tags, images, preview and publish.
 * Split from app.js (v0.21.0 behaviour-equivalent refactor); loaded as a
 * deferred classic script in order and shares the app global scope.
 */
'use strict';

/* ==========================================================================
   Editor
   ========================================================================== */
const visMeta = {
  public: { label: '公开', icon: 'public' },
  login: { label: '登录可见', icon: 'group' },
  private: { label: '仅自己可见', icon: 'lock' },
};
const rawVis = {};
($$('[data-vis]').length ? [] : []).forEach(() => {});
// Read visibility metadata from server-rendered menu items (keeps labels in one place).
function readVisibilityOptions() {
  const opts = {};
  $$('.vis-menu [data-vis]').forEach((b) => {
    opts[b.dataset.vis] = { label: b.dataset.label || visMeta[b.dataset.vis]?.label || b.dataset.vis, icon: b.dataset.icon || visMeta[b.dataset.vis]?.icon || 'public' };
  });
  return opts;
}

function editorState(editor) {
  if (!editor._jotty) {
    editor._jotty = { mode: editor.dataset.mode || 'home', editingCard: null, vis: 'public', tags: [], visOptions: readVisibilityOptions() };
  }
  return editor._jotty;
}

/* M5 offline drafts (PWA): the editor keeps its text + visibility in
   localStorage so a draft survives reloads and offline editing. Keyed per
   signed-in user for new notes (per guest otherwise) and per memo id when
   editing an existing card. Nothing is ever sent to the service worker. */
const DRAFT_PREFIX = 'jotty_draft_v2:';
function draftKeyFor(editor) {
  if (!editor) return '';
  if (editor.dataset.mode === 'inline') {
    const card = editor.closest('.note-card');
    const id = card && card.dataset.noteId;
    return id ? `${DRAFT_PREFIX}edit:${id}` : '';
  }
  const who = boot.viewer && boot.viewer.id ? `u${boot.viewer.id}` : 'guest';
  return `${DRAFT_PREFIX}new:${who}`;
}
function readDraft(editor) {
  const key = draftKeyFor(editor);
  if (!key) return null;
  try {
    const raw = localStorage.getItem(key);
    if (!raw) return null;
    const d = JSON.parse(raw);
    return d && typeof d.content === 'string' ? d : null;
  } catch (e) { return null; }
}
function writeDraft(editor) {
  const key = draftKeyFor(editor);
  const ta = $('[data-editor-input]', editor);
  if (!key || !ta) return;
  try {
    const st = editorState(editor);
    const tags = st.tags || [];
    if (!ta.value.trim() && !tags.length) { localStorage.removeItem(key); return; }
    localStorage.setItem(key, JSON.stringify({ content: ta.value, vis: st.vis || 'public', tags, at: Date.now() }));
  } catch (e) { /* storage may be unavailable (private mode / quota) */ }
}
function clearDraft(editor) {
  const key = draftKeyFor(editor);
  if (!key) return;
  try { localStorage.removeItem(key); } catch (e) { /* ignore */ }
}
function draftLabel(editor, message) {
  const label = $('[data-draft-state]', editor);
  const ta = $('[data-editor-input]', editor);
  if (!label || !ta) return;
  const st = editorState(editor);
  const hasContent = !!ta.value.trim() || (st.tags && st.tags.length > 0);
  if (!hasContent) {
    label.innerHTML = '';
    label.removeAttribute('title');
    label.removeAttribute('aria-label');
    label.classList.remove('is-offline');
    return;
  }
  const offline = typeof navigator !== 'undefined' && navigator.onLine === false;
  const text = message || (offline ? '离线：草稿已保存在本机' : '草稿已保存在本机');
  // v0.22.0: mobile shows a small icon only; full text stays as title/aria-label.
  label.innerHTML = svgIcon(offline ? 'warning' : 'check_circle', 'icon icon--xs');
  label.title = text;
  label.setAttribute('aria-label', text);
  label.classList.toggle('is-offline', offline);
}

/* v0.22.0 — independent tag field (tags no longer live in the note body). */
function renderEditorTags(editor) {
  const list = $('[data-tag-list]', editor);
  if (!list) return;
  const tags = editorState(editor).tags || [];
  list.innerHTML = '';
  tags.forEach((tag, i) => {
    const chip = el('span', { class: 'editor__tag' },
      el('span', { class: 'editor__tag-label', text: tag }),
      el('button', {
        type: 'button', class: 'editor__tag-x', dataset: { tagRemove: String(i) },
        'aria-label': `移除标签 ${tag}`, title: `移除标签 ${tag}`, html: svgIcon('close', 'icon icon--xs'),
      })
    );
    list.appendChild(chip);
  });
  // v0.23.0 scheme A: badge shows the selected count on the bottom-bar button.
  const count = $('[data-tag-count]', editor);
  if (count) {
    count.textContent = String(tags.length);
    count.hidden = tags.length === 0;
  }
  const toggle = $('[data-tag-toggle]', editor);
  const pop = $('[data-tag-pop]', editor);
  if (toggle) {
    const label = tags.length ? `标签：已选 ${tags.length} 个` : '标签';
    toggle.setAttribute('aria-label', label);
    toggle.title = label;
    toggle.classList.toggle('is-active', tags.length > 0 || !!pop && !pop.hidden);
  }
}

// v0.23.0 scheme A: tag editor popover anchored to the bottom-bar tag button.
// v0.23.0 scheme A: keep the popover inside the viewport on narrow screens.
function positionTagPop(editor) {
  const pop = $('[data-tag-pop]', editor);
  if (!pop || pop.hidden) return;
  pop.style.left = '';
  const rect = pop.getBoundingClientRect();
  if (!rect.width) return;
  const margin = 16;
  const maxLeft = Math.max(margin, window.innerWidth - margin - rect.width);
  const desired = Math.min(Math.max(rect.left, margin), maxLeft);
  const shift = Math.round(desired - rect.left);
  if (shift) pop.style.left = `${shift}px`;
}

// Keep the visibility menu inside the viewport on narrow screens — the
// picker sits at the right end of the editor bar, so a left-anchored menu
// would spill past the right edge.
function positionVisMenu(editor) {
  const menu = $('[data-vis-menu]', editor);
  const picker = $('[data-vis-picker]', editor);
  if (!menu || !picker || menu.hidden) return;
  menu.style.left = '';
  // offsetWidth ignores the opening scale() transform, unlike getBoundingClientRect.
  const width = menu.offsetWidth;
  if (!width) return;
  const margin = 12;
  const base = picker.getBoundingClientRect().left;
  const maxLeft = Math.max(margin, window.innerWidth - margin - width);
  const desired = Math.min(Math.max(base, margin), maxLeft);
  const shift = Math.round(desired - base);
  if (shift) menu.style.left = `${shift}px`;
}

// v3.38: fixed-position popovers anchored to a toolbar button (more formats /
// heading level). Opens above the toolbar; flips below when space is short.
function positionToolbarMenu(menu, anchor) {
  if (!menu || !anchor || menu.hidden) return;
  // Mobile lays the toolbar panels out in-flow under the toolbar; only the
  // desktop heading menu is fixed-position and needs anchoring.
  if (getComputedStyle(menu).position !== 'fixed') return;
  const r = anchor.getBoundingClientRect();
  const mw = menu.offsetWidth;
  const mh = menu.offsetHeight;
  if (!mw || !mh) return;
  const margin = 12;
  const gap = 8;
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  let left = Math.min(Math.max(margin, r.left), Math.max(margin, vw - mw - margin));
  let top = r.top - gap - mh;
  let origin = 'bottom left';
  if (top < margin) {
    top = r.bottom + gap;
    origin = 'top left';
  }
  top = Math.min(Math.max(margin, top), Math.max(margin, vh - mh - margin));
  menu.style.left = `${Math.round(left)}px`;
  menu.style.top = `${Math.round(top)}px`;
  menu.style.transformOrigin = origin;
}

function setTagPopOpen(editor, open) {
  const pop = $('[data-tag-pop]', editor);
  const toggle = $('[data-tag-toggle]', editor);
  if (!pop || !toggle) return;
  if (open) closeTagPops(editor);
  pop.hidden = !open;
  toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
  if (open) {
    closeAllMenus(null);
    renderEditorTags(editor);
    positionTagPop(editor);
    const input = $('[data-tag-input]', editor);
    if (input) input.focus();
  } else {
    hideTagSuggest(editor);
    renderEditorTags(editor);
  }
}

function closeTagPop(editor) {
  const pop = $('[data-tag-pop]', editor);
  if (!pop || pop.hidden) return;
  const input = $('[data-tag-input]', editor);
  if (input && input.value.trim()) {
    addEditorTags(editor, input.value);
    input.value = '';
  }
  setTagPopOpen(editor, false);
}

function closeTagPops(except) {
  $$('[data-tag-pop]').forEach((pop) => {
    if (pop.hidden) return;
    const editor = pop.closest('[data-editor]');
    if (editor && editor !== except) closeTagPop(editor);
  });
}

function setEditorTags(editor, tags) {
  const st = editorState(editor);
  st.tags = JottyCore.mergeTags([], Array.isArray(tags) ? tags : String(tags || ''), 10).tags;
  renderEditorTags(editor);
}

function addEditorTags(editor, raw, opts) {
  const st = editorState(editor);
  const res = JottyCore.mergeTags(st.tags || [], raw, 10);
  st.tags = res.tags;
  if (res.added > 0) {
    renderEditorTags(editor);
    writeDraft(editor);
    draftLabel(editor);
  }
  if (!opts || !opts.silent) {
    if (res.rejected > 0) toast('标签仅支持 1–30 个字符（文字、数字、_ - /）', 'warning', 2200);
    else if (res.full > 0) toast('每条笔记最多添加 10 个标签', 'warning', 2200);
  }
  return res;
}

function removeEditorTag(editor, index) {
  const st = editorState(editor);
  if (!st.tags || index < 0 || index >= st.tags.length) return;
  st.tags.splice(index, 1);
  renderEditorTags(editor);
  writeDraft(editor);
  draftLabel(editor);
}

function updateCharCount(editor) {
  const ta = $('[data-editor-input]', editor);
  const count = $('[data-char-count]', editor);
  if (!ta || !count) return;
  const len = Array.from(ta.value).length;
  count.textContent = String(len);
  count.style.color = len > 9800 ? 'var(--md-error)' : '';
}

function autosizeTextarea(ta) {
  if (!ta) return;
  ta.style.height = 'auto';
  const next = Math.min(380, Math.max(76, ta.scrollHeight));
  ta.style.height = `${next}px`;
}

function hideTagSuggest(editor) {
  const box = $('[data-tag-suggest]', editor);
  if (box) { box.hidden = true; box.innerHTML = ''; }
}

function renderTagSuggestBox(editor, tags) {
  const box = $('[data-tag-suggest]', editor);
  if (!box) return;
  if (!tags.length) { hideTagSuggest(editor); return; }
  box.innerHTML = '';
  box.appendChild(el('span', { class: 'tag-suggest__label', html: `${svgIcon('tag', 'icon icon--xs')}<span>标签建议</span>` }));
  tags.forEach((t, i) => {
    const b = el('button', {
      type: 'button', class: 'tag-suggest__item', dataset: { tagSuggestPick: t }, style: `--i:${i}`, role: 'option',
      'aria-label': `添加标签 ${t}`, html: `${svgIcon('tag', 'icon icon--xs')}<span></span>`,
    });
    b.querySelector('span').textContent = `#${t}`;
    box.appendChild(b);
  });
  box.hidden = false;
}

function updateTagFieldSuggest(editor) {
  const input = $('[data-tag-input]', editor);
  const box = $('[data-tag-suggest]', editor);
  if (!input || !box) return;
  const raw = input.value.trim().replace(/^#+/, '');
  const q = raw.toLowerCase();
  const existing = editorState(editor).tags || [];
  const used = new Set(existing.map((t) => String(t).toLowerCase()));
  const tags = (boot.tags || []).filter((t) => {
    const lt = String(t).toLowerCase();
    if (used.has(lt)) return false;
    return q ? lt.startsWith(q) : true;
  }).slice(0, 6);
  renderTagSuggestBox(editor, tags);
}

function dispatchInput(ta) {
  ta.dispatchEvent(new Event('input', { bubbles: true }));
}

function setEditorVisibility(editor, value) {
  const st = editorState(editor);
  const meta = st.visOptions[value] || visMeta[value] || visMeta.public;
  st.vis = value;
  const hidden = $('[data-editor-visibility]', editor);
  if (hidden) hidden.value = value;
  const label = $('[data-vis-label]', editor);
  if (label) label.textContent = meta.label;
  const iconWrap = $('[data-vis-icon]', editor);
  if (iconWrap) {
    iconWrap.innerHTML = svgIcon(meta.icon);
    iconWrap.classList.remove('is-switching');
    void iconWrap.offsetWidth;
    iconWrap.classList.add('is-switching');
  }
  const btn = $('[data-vis-btn]', editor);
  if (btn) btn.setAttribute('aria-label', `可见范围：${meta.label}`);
  $$('[data-vis]', editor).forEach((item) => {
    const on = item.dataset.vis === value;
    item.classList.toggle('is-selected', on);
    item.setAttribute('aria-checked', on ? 'true' : 'false');
  });
}

async function fetchPreview(content) {
  const res = await fetch(boot.previewUrl || '/api/preview', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': boot.csrf || '' },
    body: JSON.stringify({ content }),
  });
  let data = null;
  try { data = await res.json(); } catch (e) { /* ignore */ }
  if (!res.ok) throw new Error((data && data.error) || `预览生成失败（${res.status}）`);
  return (data && typeof data.html === 'string') ? data.html : '';
}

// M2: persist memo mutations to the real backend while keeping the M1 optimistic
// animation. Non-fatal: a failure shows an error toast but never breaks the UI.
async function memoPOST(url, payload) {
  const res = await fetch(url, {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': boot.csrf || '' },
    body: JSON.stringify(payload || {}),
  });
  let data = null;
  try { data = await res.json(); } catch (e) { /* ignore */ }
  if (!res.ok) throw new Error((data && data.message) || `操作失败（${res.status}）`);
  return data || {};
}
