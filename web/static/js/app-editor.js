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

function wrapInline(ta, before, after, placeholder) {
  const s = ta.selectionStart;
  const e = ta.selectionEnd;
  const v = ta.value;
  const selected = v.slice(s, e);
  const inner = selected || placeholder;
  const wrappedBefore = v.slice(Math.max(0, s - before.length), s) === before && v.slice(e, e + after.length) === after;
  if (wrappedBefore && v.slice(s - before.length, s) === before) {
    const start = s - before.length;
    ta.setRangeText(inner, start, e + after.length, 'end');
    ta.setSelectionRange(start, start + inner.length);
  } else {
    ta.setRangeText(before + inner + after, s, e, 'end');
    ta.setSelectionRange(s + before.length, s + before.length + inner.length);
  }
  ta.focus();
  dispatchInput(ta);
}

function prefixLines(ta, kind) {
  const s = ta.selectionStart;
  const e = ta.selectionEnd;
  const v = ta.value;
  let lineStart = v.lastIndexOf('\n', s - 1) + 1;
  let lineEnd = v.indexOf('\n', e);
  if (lineEnd === -1) lineEnd = v.length;
  if (e > s && v[e - 1] === '\n') {
    // Selection ends at the start of the next line; don't include that line.
    lineEnd = e - 1;
  }
  const block = v.slice(lineStart, lineEnd);
  const lines = block.split('\n');
  let out;
  if (kind === 'heading') {
    out = lines.map((l) => {
      if (l.startsWith('### ')) return l.slice(4);
      if (l.startsWith('## ')) return `### ${l.slice(3)}`;
      return `## ${l.replace(/^#{1,6}\s+/, '')}`;
    });
  } else if (kind === 'ol') {
    const all = lines.every((l) => /^\d+\.\s/.test(l));
    out = lines.map((l, i) => {
      const stripped = l.replace(/^\d+\.\s/, '');
      return all ? stripped : `${i + 1}. ${stripped}`;
    });
  } else {
    const prefixes = { quote: '> ', ul: '- ', task: '- [ ] ' };
    const prefix = prefixes[kind] || '';
    const test = (l) => l.startsWith(prefix);
    const strip = (l) => l.slice(prefix.length);
    const all = lines.every(test);
    out = lines.map((l) => (all ? strip(l) : prefix + l));
  }
  const next = out.join('\n');
  ta.setRangeText(next, lineStart, lineEnd, 'end');
  ta.setSelectionRange(lineStart, lineStart + next.length);
  ta.focus();
  dispatchInput(ta);
}

function formatCode(ta) {
  const s = ta.selectionStart;
  const e = ta.selectionEnd;
  const selected = ta.value.slice(s, e);
  if (selected.includes('\n') || (selected === '' && ta.value.slice(0, s).endsWith('```\n'))) {
    const inner = selected || '代码';
    const text = '```\n' + inner + '\n```';
    ta.setRangeText(text, s, e, 'end');
    ta.setSelectionRange(s + 4, s + 4 + inner.length);
  } else {
    wrapInline(ta, '`', '`', 'code');
  }
  ta.focus();
  dispatchInput(ta);
}

function formatCodeBlock(ta) {
  const s = ta.selectionStart;
  const e = ta.selectionEnd;
  const selected = ta.value.slice(s, e);
  const inner = selected || '代码';
  const pre = s > 0 && ta.value[s - 1] !== '\n' ? '\n' : '';
  const text = pre + '```\n' + inner + '\n```\n';
  ta.setRangeText(text, s, e, 'end');
  const start = s + pre.length + 4;
  ta.setSelectionRange(start, start + inner.length);
  ta.focus();
  dispatchInput(ta);
}

// v3.38: heading picker — set the line(s) to plain text or H1/H2/H3 directly.
function applyHeading(ta, level) {
  const s = ta.selectionStart;
  const e = ta.selectionEnd;
  const v = ta.value;
  let lineStart = v.lastIndexOf('\n', s - 1) + 1;
  let lineEnd = v.indexOf('\n', e);
  if (lineEnd === -1) lineEnd = v.length;
  if (e > s && v[e - 1] === '\n') lineEnd = e - 1;
  const lines = v.slice(lineStart, lineEnd).split('\n');
  const out = lines.map((l) => {
    const bare = l.replace(/^#{1,6}\s+/, '');
    return level > 0 ? `${'#'.repeat(level)} ${bare}` : bare;
  }).join('\n');
  ta.setRangeText(out, lineStart, lineEnd, 'end');
  ta.setSelectionRange(lineStart, lineStart + out.length);
  ta.focus();
  dispatchInput(ta);
  autosizeTextarea(ta);
  updateFormatState(ta.closest('[data-editor]'));
}

function applyFormat(editor, fmt) {
  const ta = $('[data-editor-input]', editor);
  if (!ta) return;
  ta.focus();
  switch (fmt) {
    case 'bold': wrapInline(ta, '**', '**', '加粗文字'); break;
    case 'italic': wrapInline(ta, '*', '*', '斜体文字'); break;
    case 'strike': wrapInline(ta, '~~', '~~', '删除线文字'); break;
    case 'sup': case 'superscript': wrapInline(ta, '^', '^', '上标'); break;
    case 'sub': case 'subscript': wrapInline(ta, '~', '~', '下标'); break;
    case 'code': formatCode(ta); break;
    case 'codeblock': formatCodeBlock(ta); break;
    case 'link': wrapInline(ta, '[', '](https://)', '链接文字'); break;
    case 'heading': case 'quote': case 'ul': case 'ol': case 'task': prefixLines(ta, fmt); break;
    case 'hr': {
      const p = ta.selectionStart;
      ta.setRangeText('\n\n---\n\n', p, ta.selectionEnd, 'end');
      ta.setSelectionRange(p + 7, p + 7);
      dispatchInput(ta);
      break;
    }
    case 'table': {
      const table = '| 列 1 | 列 2 |\n| --- | --- |\n| 内容 | 内容 |\n';
      const p = ta.selectionStart;
      const pre = p > 0 && ta.value[p - 1] !== '\n' ? '\n' : '';
      ta.setRangeText(pre + table, p, ta.selectionEnd, 'end');
      ta.setSelectionRange(p + pre.length + 2, p + pre.length + 5);
      dispatchInput(ta);
      break;
    }
    default: break;
  }
  autosizeTextarea(ta);
  updateFormatState(editor);
}

function updateFormatState(editor) {
  const ta = $('[data-editor-input]', editor);
  if (!ta) return;
  const s = ta.selectionStart;
  const e = ta.selectionEnd;
  if (s === null || e === null) return;
  const v = ta.value;
  const around = (b, a) => v.slice(Math.max(0, s - b.length), s) === b && v.slice(e, e + a.length) === a;
  const ls = v.lastIndexOf('\n', s - 1) + 1;
  let le = v.indexOf('\n', s);
  if (le === -1) le = v.length;
  const line = v.slice(ls, le);
  const task = /^\s*-\s\[[ xX]\]\s/.test(line);
  const ul = /^\s*[-*]\s/.test(line) && !task;
  const ol = /^\s*\d+\.\s/.test(line);
  const states = {
    bold: around('**', '**'),
    italic: around('*', '*') && !around('**', '**'),
    strike: around('~~', '~~'),
    sup: around('^', '^'),
    sub: around('~', '~') && !around('~~', '~~'),
    code: around('`', '`'),
    link: v.slice(Math.max(0, s - 1), s) === '[' && (v.slice(e, e + 2) === '](' || (e > s && v.slice(e, e + 1) === ']')),
    quote: /^\s*>\s/.test(line),
    ul, ol, task,
    heading: /^#{1,6}\s/.test(line),
  };
  $$('[data-fmt]', editor).forEach((btn) => {
    btn.classList.toggle('is-active', !!states[btn.dataset.fmt]);
  });
  const hm = line.match(/^(#{1,6})\s+/);
  const level = hm ? hm[1].length : 0;
  $$('[data-heading-btn]', editor).forEach((btn) => {
    const lvl = $('[data-heading-level]', btn);
    btn.classList.toggle('is-heading', level > 0);
    if (lvl) { lvl.hidden = level === 0; lvl.textContent = level ? `H${level}` : ''; }
    const label = level ? `标题（当前 H${level}）` : '标题';
    btn.setAttribute('aria-label', label);
    btn.title = label;
  });
  $$('[data-heading-pick]', editor).forEach((item) => {
    const on = Number(item.dataset.headingPick) === level;
    item.classList.toggle('is-active', on);
    item.setAttribute('aria-checked', on ? 'true' : 'false');
  });
}

function switchEditorTab(editor, tab) {
  const st = editorState(editor);
  st.tab = tab;
  const segmented = $('[data-segmented]', editor);
  if (segmented) segmented.style.setProperty('--seg-index', tab === 'preview' ? '1' : '0');
  $$('[data-editor-tab]', editor).forEach((b) => {
    const on = b.dataset.editorTab === tab;
    b.classList.toggle('is-active', on);
    b.setAttribute('aria-selected', on ? 'true' : 'false');
  });
  const write = $('[data-editor-write]', editor);
  const preview = $('[data-editor-preview]', editor);
  if (write) write.hidden = tab === 'preview';
  if (preview) preview.hidden = tab !== 'preview';
  if (tab === 'preview') loadPreview(editor);
  else {
    const ta = $('[data-editor-input]', editor);
    if (ta) { ta.focus(); autosizeTextarea(ta); }
  }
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

// Single source of truth for the "real persisted note vs preview-only demo
// card" branch: the predicate itself lives in JottyCore (unit-tested by
// node:test); every optimistic mutation, toast and persistence decision goes
// through this wrapper.
function isRealNote(card) {
  return JottyCore.isRealNoteCard(card);
}

async function loadPreview(editor) {
  const ta = $('[data-editor-input]', editor);
  const pane = $('[data-editor-preview]', editor);
  if (!ta || !pane) return;
  const seq = (editor._previewSeq = (editor._previewSeq || 0) + 1);
  const content = ta.value;
  if (!content.trim()) {
    pane.innerHTML = '';
    pane.appendChild(el('p', { class: 'muted-text', text: '还没有内容，切回「写」开始记录吧。' }));
    return;
  }
  pane.classList.add('is-loading');
  pane.setAttribute('aria-busy', 'true');
  try {
    const html = await fetchPreview(content);
    if (seq !== editor._previewSeq) return;
    pane.innerHTML = html || '';
    if (!html.trim()) pane.appendChild(el('p', { class: 'muted-text', text: '还没有内容，切回「写」开始记录吧。' }));
  } catch (err) {
    if (seq !== editor._previewSeq) return;
    pane.innerHTML = '';
    pane.appendChild(el('p', { class: 'field__error', text: err.message || '预览生成失败' }));
  } finally {
    if (seq === editor._previewSeq) {
      pane.classList.remove('is-loading');
      pane.removeAttribute('aria-busy');
    }
  }
}

function resetEditorAfterPublish(editor) {
  const ta = $('[data-editor-input]', editor);
  if (!ta) return;
  ta.value = '';
  ta.style.height = '';
  updateCharCount(editor);
  hideTagSuggest(editor);
  clearEditorImages(editor);
  clearDraft(editor);
  const tagInput = $('[data-tag-input]', editor);
  if (tagInput) tagInput.value = '';
  const st = editorState(editor);
  st.tags = [];
  closeTagPop(editor);
  renderEditorTags(editor);
  draftLabel(editor);
  if (editor.dataset.mode !== 'inline') {
    setEditorVisibility(editor, 'public');
    if (isMobile()) editor.classList.add('is-collapsed');
    switchEditorTab(editor, 'write');
  }
  updateFormatState(editor);
}

function setPublishState(btn, state) {
  if (!btn) return;
  // v0.23.2: inline editors edit an existing note, so the button reads 修改.
  const editing = btn.closest('[data-editor]')?.dataset.mode === 'inline';
  const labels = editing
    ? { loading: '修改中', success: '已修改', idle: '修改' }
    : { loading: '发布中', success: '已发布', idle: '发布' };
  btn.classList.remove('is-loading', 'is-success');
  btn.disabled = false;
  const use = $('use', btn);
  if (state === 'loading') {
    btn.classList.add('is-loading');
    btn.disabled = true;
    setBtnText(btn, labels.loading);
  } else if (state === 'success') {
    btn.classList.add('is-success');
    btn.disabled = true;
    if (use) use.setAttribute('href', '#i-check');
    setBtnText(btn, labels.success);
  } else {
    if (use) use.setAttribute('href', '#i-send');
    setBtnText(btn, labels.idle);
  }
}

let demoReactionToastShown = false;

function extractTags(text) {
  return JottyCore.extractTags(text);
}

// M3: render the uploaded images into a locally-built card with the SAME
// structure/data attributes as the SSR partial, so a just-published note shows
// its thumbnails immediately and the lightbox works without a page refresh.
function buildCardMedia(images) {
  const box = el('div', { class: `note-card__media note-card__media--n${images.length}`, dataset: { media: '' } });
  images.forEach((im, i) => {
    const tile = el('button', {
      type: 'button', class: 'media-tile',
      style: `--tile-color: ${im.color || '#6750A4'}; aspect-ratio: ${im.width || 4} / ${im.height || 3};`,
      dataset: {
        lightbox: '', src: im.mediumUrl || im.url || '', medium: im.mediumUrl || im.url || '',
        full: im.fullUrl || im.url || '', gif: im.isGif ? '1' : '0', alt: '图片', index: String(i),
      },
      'aria-label': '查看大图：图片',
    },
      el('img', {
        src: im.url || im.preview || '', alt: '图片', loading: 'lazy', decoding: 'async',
        width: String(im.width || 4), height: String(im.height || 3),
      }),
      el('span', { class: 'media-tile__zoom', 'aria-hidden': 'true', html: svgIcon('zoom_in', 'icon icon--sm') })
    );
    if (im.isGif) tile.appendChild(el('span', { class: 'media-tile__gif', 'aria-hidden': 'true', text: 'GIF' }));
    box.appendChild(tile);
  });
  return box;
}

function buildLocalCard(html, raw, visibility, images, tags) {
  const v = boot.viewer || {};
  const cardTags = Array.isArray(tags) ? tags.slice() : [];
  const vis = visMeta[visibility] || visMeta.public;
  const now = new Date();
  const timeISO = now.toISOString().replace(/\.\d{3}Z$/, 'Z');
  const card = el('article', {
    class: 'note-card is-entering is-pinned-false', id: uid('note'), dataset: {
      noteId: uid('local'), visibility, pinned: '0', owned: '1', raw, tags: cardTags.join(' '), actionCount: '4', detailUrl: '', created: timeISO,
    },
  });
  card.style.setProperty('--i', '0');

  // Mirror the SSR avatar partial exactly, including the custom avatar image:
  // a freshly published card must not fall back to the initial until reload.
  const avatar = el('span', {
    class: 'avatar avatar--sm' + (v.avatarUrl ? ' avatar--img' : ''),
    style: `--avatar-color: ${v.color || '#6750A4'}`, 'aria-hidden': 'true',
  },
    v.avatarUrl ? el('img', {
      class: 'avatar__img', src: v.avatarUrl, alt: '', width: '48', height: '48', loading: 'lazy', decoding: 'async',
    }) : null,
    el('span', { class: 'avatar__initial', text: v.initial || '?' })
  );

  // v3.27 #57: TWO-LINE head (same shape as SSR cards). Line 1 = name +
  // title/badge + @handle; line 2 = time + visibility + pin. Right = one ⋮.
  const titleChip = v.titleName ? titleChipNode({ name: v.titleName, color: v.titleColor }) : null;
  if (titleChip && v.titleIcon) {
    const icon = chipIconNode(v.titleIcon, 'title-chip__icon');
    if (icon) titleChip.insertBefore(icon, titleChip.firstChild);
  }
  const badgeChip = v.badgeName ? badgeChipNode({ name: v.badgeName, color: v.badgeColor, icon: v.badgeIcon }) : null;
  const nameLine = el('div', { class: 'note-card__meta-line note-card__meta-line--name' },
    el('a', { class: 'note-card__name', href: '/u/' + encodeURIComponent(v.username || ''), text: v.displayName || v.username || '' }),
    titleChip,
    badgeChip,
    el('span', { class: 'note-card__handle', text: '@' + (v.username || '') })
  );
  const subLine = el('div', { class: 'note-card__meta-line note-card__meta-line--sub' },
    el('a', { class: 'note-card__time', href: '#', title: now.toLocaleString() }, el('time', { datetime: timeISO, text: '刚刚' })),
    // v0.23.2: match SSR cards — public is the default and shows no visibility chip.
    visibility !== 'public' ? el('span', { class: `vis-tag vis-tag--${visibility}`, title: vis.label, html: `${svgIcon(vis.icon, 'icon icon--xs')}<span>${vis.label}</span>` }) : null,
    el('a', { class: 'pin-tag pin-tag--marker', href: '#', title: '已置顶', 'aria-label': '已置顶，打开笔记', hidden: true, html: `${svgIcon('pin_fill', 'icon icon--xs')}<span>置顶</span>` })
  );
  const moreId = 'note-menu-' + card.id;
  const menu = el('div', { class: 'menu note-card__menu', id: moreId, dataset: { noteMenu: '' }, role: 'menu', hidden: true },
    el('button', { type: 'button', class: 'menu__item', role: 'menuitem', dataset: { action: 'copy', url: '#' }, html: `${svgIcon('link', 'icon icon--sm')}<span>复制链接</span>` }),
    el('button', { type: 'button', class: 'menu__item', role: 'menuitem', dataset: { action: 'edit' }, html: `${svgIcon('edit', 'icon icon--sm')}<span>编辑</span>` }),
    el('button', { type: 'button', class: 'menu__item', role: 'menuitem', dataset: { action: 'pin' }, 'aria-pressed': 'false', html: `<span class="pin-ico">${svgIcon('pin', 'icon icon--sm')}</span><span class="menu__label">置顶</span>` }),
    el('button', { type: 'button', class: 'menu__item menu__item--danger', role: 'menuitem', dataset: { action: 'delete' }, html: `${svgIcon('delete', 'icon icon--sm')}<span>删除</span>` })
  );
  const head = el('header', { class: 'note-card__head' },
    el('div', { class: 'note-card__author' },
      el('a', { class: 'note-card__avatar-link', href: '/u/' + encodeURIComponent(v.username || ''), 'aria-label': `查看 ${v.displayName || v.username || ''} 的主页` }, avatar),
      el('div', { class: 'note-card__meta' }, nameLine, subLine)
    ),
    el('div', { class: 'note-card__actions' },
      el('div', { class: 'note-card__more-wrap' },
        el('button', { type: 'button', class: 'icon-btn icon-btn--sm note-card__more', dataset: { noteMore: '' }, 'aria-label': '更多操作', 'aria-haspopup': 'menu', 'aria-expanded': 'false', 'aria-controls': moreId, html: svgIcon('more_vert') }),
        menu
      )
    )
  );

  const content = el('div', { class: 'note-card__content markdown-body', dataset: { noteContent: '' } });
  content.innerHTML = html;
  const bodyWrap = el('div', { class: 'note-card__body', dataset: { noteBody: '' } }, content);
  card.append(head, bodyWrap);
  // M3: media sits between the body and tags, matching the SSR card order.
  if (images && images.length) card.appendChild(buildCardMedia(images));

  syncCardTags(card, cardTags);
  const reactions = el('div', { class: 'reactions', dataset: { reactions: '' } },
    el('button', { type: 'button', class: 'reaction-add', dataset: { action: 'add-reaction' }, 'aria-label': '添加表情反应', title: '添加表情反应', html: svgIcon('add_reaction') })
  );
  card.appendChild(el('footer', { class: 'note-card__foot' }, reactions));
  return card;
}

function makeFoldable(card) {
  const body = $('[data-note-body]', card);
  const raw = card.dataset.raw || '';
  if (!body) return;
  const lines = raw.split('\n').filter((l) => l.trim() !== '').length;
  const chars = Array.from(raw).length;
  const oldBtn = $('.note-card__fold-btn', body);
  if (oldBtn) oldBtn.remove();
  body.classList.remove('is-foldable', 'is-expanded');
  if (lines > 12 || chars > 600) {
    body.classList.add('is-foldable');
    const btn = el('button', { type: 'button', class: 'note-card__fold-btn', dataset: { action: 'fold' }, 'aria-expanded': 'false', 'aria-label': '展开全文', title: '展开全文', html: svgIcon('expand_more', 'icon icon--sm') });
    body.appendChild(btn);
  }
}

function syncCardTags(card, tags) {
  if (!card) return;
  tags = Array.isArray(tags) ? tags : extractTags(String(tags || ''));
  let box = $('.note-card__tags', card);
  if (!tags.length) {
    if (box) box.remove();
    return;
  }
  if (!box) {
    box = el('div', { class: 'note-card__tags' });
    const foot = $('.note-card__foot', card);
    if (foot) card.insertBefore(box, foot);
    else card.appendChild(box);
  }
  box.textContent = '';
  tags.forEach((t) => {
    const link = el('a', { class: 'tag-chip', href: '/search?tag=' + encodeURIComponent(t), html: `${svgIcon('tag', 'icon icon--xs')}<span></span>` });
    link.querySelector('span').textContent = t;
    box.appendChild(link);
  });
}

function setCardVisibility(card, visibility) {
  if (!card) return;
  const vis = visMeta[visibility] || visMeta.public;
  card.dataset.visibility = visibility;
  const tag = $('.vis-tag', card);
  // v0.23.2: SSR only renders visibility chips for login/private; keep the
  // optimistic card and post-edit card consistent (remove the chip for public).
  if (visibility === 'public') {
    if (tag) tag.remove();
    return;
  }
  let chip = tag;
  if (!chip) {
    const subLine = $('.note-card__meta-line--sub', card);
    chip = el('span', { class: `vis-tag vis-tag--${visibility}` });
    if (subLine) {
      const marker = $('.pin-tag--marker', subLine);
      subLine.insertBefore(chip, marker || null);
    } else {
      card.appendChild(chip);
    }
  }
  chip.className = `vis-tag vis-tag--${visibility}`;
  chip.title = vis.label;
  chip.innerHTML = `${svgIcon(vis.icon, 'icon icon--xs')}<span></span>`;
  const label = chip.querySelector('span');
  if (label) label.textContent = vis.label;
}

function cancelInlineEditor(card) {
  if (!card) return;
  const ed = $('[data-editor]', card);
  if (ed) clearDraft(ed);
  const slot = $('.editor-slot', card);
  if (slot) slot.remove();
  card.classList.remove('is-editing');
}

function openInlineEditor(card) {
  if (!card || card.classList.contains('is-editing')) return;
  $$('.note-card.is-editing').forEach((c) => { if (c !== card) cancelInlineEditor(c); });
  const tpl = document.getElementById('inline-editor-template');
  if (!tpl) return;
  const frag = tpl.content.cloneNode(true);
  const editor = frag.querySelector('[data-editor]');
  if (!editor) return;
  editor.dataset.mode = 'inline';
  const slot = el('div', { class: 'editor-slot' }, editor);
  card.appendChild(slot);
  card.classList.add('is-editing');
  const st = editorState(editor);
  st.editingCard = card;
  setPublishState($('[data-publish]', editor), 'idle');
  const ta = $('[data-editor-input]', editor);
  ta.value = card.dataset.raw || '';
  setEditorTags(editor, JottyCore.parseTagsAttr(card.dataset.tags || ''));
  const vis = card.dataset.visibility || 'public';
  const cancelBtn = $('[data-editor-cancel]', editor);
  if (cancelBtn) cancelBtn.hidden = false;
  setEditorVisibility(editor, vis);
  // M5 offline draft: a saved per-memo draft wins over the card's server text.
  const savedDraft = readDraft(editor);
  if (savedDraft && ((savedDraft.content && savedDraft.content.trim()) || (Array.isArray(savedDraft.tags) && savedDraft.tags.length))) {
    if (savedDraft.content) ta.value = savedDraft.content;
    if (savedDraft.vis) setEditorVisibility(editor, savedDraft.vis);
    if (Array.isArray(savedDraft.tags)) setEditorTags(editor, savedDraft.tags);
    draftLabel(editor, '已恢复未保存的草稿');
    cancelBtn && (cancelBtn.hidden = false);
  }
  updateCharCount(editor);
  autosizeTextarea(ta);
  editor.classList.remove('is-collapsed');
  requestAnimationFrame(() => {
    ta.focus();
    try { ta.setSelectionRange(ta.value.length, ta.value.length); } catch (e) { /* ignore */ }
  });
}

function closeInlineEditor(editor) {
  const st = editorState(editor);
  const card = st.editingCard || editor.closest('.note-card');
  if (card) cancelInlineEditor(card);
  st.editingCard = null;
}

async function publishEditor(editor) {
  const ta = $('[data-editor-input]', editor);
  const btn = $('[data-publish]', editor);
  if (!ta || !btn || btn.disabled) return;
  const content = ta.value.trim();
  if (!content) {
    editor.classList.remove('is-shake');
    void editor.offsetWidth;
    editor.classList.add('is-shake');
    toast('写点什么再发布吧', 'warning');
    ta.focus();
    return;
  }
  if (Array.from(content).length > 10000) {
    toast('正文不能超过 10000 个字符', 'error');
    return;
  }
  const tagInput = $('[data-tag-input]', editor);
  if (tagInput && tagInput.value.trim()) {
    addEditorTags(editor, tagInput.value);
    tagInput.value = '';
  }
  const st = editorState(editor);
  const tags = (st.tags || []).slice();
  closeTagPop(editor);
  hideTagSuggest(editor);
  setPublishState(btn, 'loading');
  try {
    const html = await fetchPreview(content);
    await new Promise((resolve) => setTimeout(resolve, reduceMotion() ? 120 : 420));
    const noteId = st.editingCard ? st.editingCard.dataset.noteId : null;
    const isReal = isRealNote(st.editingCard);
    // M3: only successfully uploaded images (with a server key) are bound.
    const imageKeys = editorImages.filter((im) => im.key).map((im) => im.key);
    // M2: real notes persist; locally-created demo cards keep preview-only behaviour.
    if (isReal) {
      try {
        await memoPOST('/memo/' + encodeURIComponent(noteId) + '/edit', { content, visibility: st.vis || 'public', imageKeys, tags });
      } catch (err) {
        setPublishState(btn, 'idle');
        toast(navigator.onLine === false ? '当前离线：草稿已保存在本机，联网后再保存' : (err.message || '保存失败，请稍后重试'), 'error');
        return;
      }
    }
    if (st.editingCard) {
      const card = st.editingCard;
      const contentEl = $('[data-note-content]', card);
      if (contentEl) contentEl.innerHTML = html;
      card.dataset.raw = content;
      card.dataset.tags = tags.join(' ');
      const timeEl = $('.note-card__time time', card);
      if (timeEl) { timeEl.textContent = '刚刚'; timeEl.setAttribute('datetime', new Date().toISOString()); }
      // Keep the card's visibility badge and tag chips in sync with the edit
      // immediately (previously only the data attribute changed until reload).
      setCardVisibility(card, st.vis || 'public');
      syncCardTags(card, tags);
      makeFoldable(card);
      setPublishState(btn, 'success');
      await new Promise((resolve) => setTimeout(resolve, reduceMotion() ? 80 : 560));
      closeInlineEditor(editor);
      setPublishState(btn, 'idle');
      toast(isReal ? '已保存' : '演示模式：编辑已在页面预览，刷新后不会保存', isReal ? 'success' : 'info');
      return;
    }
    // M2: persist the new note first so the card can carry its real id.
    let saved = null;
    if (boot.viewer) {
      try {
        saved = await memoPOST('/memo/new', { content, visibility: st.vis || 'public', imageKeys, tags });
      } catch (err) {
        setPublishState(btn, 'idle');
        toast(navigator.onLine === false ? '当前离线：草稿已保存在本机，联网后再发布' : (err.message || '发布失败，请稍后重试'), 'error');
        return;
      }
    }
    // New note: insert optimistic preview card at the top of today's group.
    setEditorVisibility(editor, st.vis || 'public');
    const card = buildLocalCard(html, content, st.vis || 'public', editorImages.filter((im) => im.key), tags);
    if (saved && saved.id) {
      card.dataset.noteId = String(saved.id);
      card.id = 'note-' + saved.id;
      card.dataset.detailUrl = '/m/' + saved.id;
      const ta = $('.note-card__time', card);
      if (ta) { ta.href = '/m/' + saved.id; }
      const copyBtn = $('[data-action="copy"]', card);
      if (copyBtn) copyBtn.dataset.url = '/m/' + saved.id;
      const marker = $('.pin-tag--marker', card);
      if (marker) marker.href = '/m/' + saved.id;
    }
    const timeline = document.getElementById('timeline');
    if (timeline) {
      const empty = $('.empty-state', timeline);
      if (empty) empty.remove();
      let group = $$('.tl-group', timeline)[0];
      const todayLabelEl = group ? $('.tl-group__label', group) : null;
      if (!group || !todayLabelEl || todayLabelEl.textContent.trim() !== '今天') {
        const now = new Date();
        const weekday = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'][now.getDay()];
        const newGroup = el('section', { class: 'tl-group', dataset: { dateGroup: 'today' } },
          el('h2', { class: 'tl-group__head' },
            el('span', { class: 'tl-group__label', text: '今天' }),
            el('span', { class: 'tl-group__weekday', text: weekday })
          ),
          el('div', { class: 'tl-group__notes' })
        );
        const firstGroup = $('.tl-group', timeline);
        if (firstGroup) timeline.insertBefore(newGroup, firstGroup);
        else timeline.insertBefore(newGroup, $('.timeline__end', timeline) || null);
        group = newGroup;
      }
      const notesBox = $('.tl-group__notes', group);
      if (notesBox) notesBox.insertBefore(card, notesBox.firstChild);
      // v3.28 #58: park this fresh card's ⋮ menu under <body> too, so it is
      // positioned against the viewport (not the card's contain/transform box).
      portalNoteMenus(card);
      if (reduceMotion()) card.classList.remove('is-entering');
      else {
        card.addEventListener('animationend', () => card.classList.remove('is-entering'), { once: true });
        setTimeout(() => card.classList.remove('is-entering'), 900);
      }
      editor.classList.remove('is-shake');
    }
    setPublishState(btn, 'success');
    await new Promise((resolve) => setTimeout(resolve, reduceMotion() ? 80 : 620));
    resetEditorAfterPublish(editor);
    setPublishState(btn, 'idle');
    const real = isRealNote(card);
    toast(real ? '笔记已发布' : '演示模式：已在新卡片中预览，刷新后不会保存', real ? 'success' : 'info');
  } catch (err) {
    setPublishState(btn, 'idle');
    toast(navigator.onLine === false ? '当前离线：草稿已保存在本机，联网后再发布' : (err.message || '发布失败，请稍后重试'), 'error');
  }
}

let editorsMqBound = false;
function initEditors() {
  $$('[data-editor]').forEach((editor) => {
    if (!bindOnce(editor, 'Editor')) return;
    if (editor.dataset.mode !== 'inline') editor.classList.toggle('is-collapsed', isMobile());
    // M5 offline draft: restore a previously saved local draft into a fresh
    // (empty) editor and reflect the offline state in the title-row label.
    const ta0 = $('[data-editor-input]', editor);
    if (ta0 && !ta0.value.trim()) {
      const d = readDraft(editor);
      if (d && ((d.content && d.content.trim()) || (Array.isArray(d.tags) && d.tags.length))) {
        if (d.content) ta0.value = d.content;
        if (d.vis) setEditorVisibility(editor, d.vis);
        if (Array.isArray(d.tags) && d.tags.length) setEditorTags(editor, d.tags);
        draftLabel(editor, '已恢复上次草稿');
      } else {
        draftLabel(editor);
      }
    }
    renderEditorTags(editor);
    updateCharCount(editor);
    const ta = $('[data-editor-input]', editor);
    if (ta) { autosizeTextarea(ta); updateFormatState(editor); }
  });
  if (window.matchMedia && !editorsMqBound) {
    editorsMqBound = true;
    const mq = window.matchMedia('(max-width: 599px)');
    const onChange = () => {
      if (!mq.matches) $$('[data-editor]').forEach((e) => e.classList.remove('is-collapsed'));
    };
    if (mq.addEventListener) mq.addEventListener('change', onChange);
    else if (mq.addListener) mq.addListener(onChange);
  }
}

/* v3.21 #52 image button + v3.25/3.26 #56 removability + M3 real upload.
   Each entry: { key, preview, url, mediumUrl, fullUrl, isGif, uploading }.
   Guests get local preview only; logged-in users upload immediately so a
   publish can bind the returned keys. */
const MAX_EDITOR_IMAGES = 4;
let editorImages = [];
function renderEditorImages(editor) {
  const box = $('[data-editor-images]', editor);
  if (!box) return;
  box.innerHTML = '';
  editorImages.forEach((im, i) => {
    const remove = el('button', {
      type: 'button', class: 'editor__image-remove', dataset: { editorImageRemove: String(i) },
      'aria-label': `删除第 ${i + 1} 张图片`, title: '删除图片', html: svgIcon('close', 'icon icon--sm'),
    });
    const img = el('img', { src: im.preview, alt: '图片预览', loading: 'lazy', decoding: 'async' });
    const fig = el('figure', {
      class: 'editor__image' + (im.uploading ? ' is-uploading' : ''),
      dataset: { editorImageKey: im.key || '' },
    }, img, remove);
    if (im.uploading) fig.appendChild(el('span', { class: 'editor__image-progress', 'aria-hidden': 'true' }));
    if (im.isGif) fig.appendChild(el('span', { class: 'editor__image-gif', 'aria-hidden': 'true', text: 'GIF' }));
    box.appendChild(fig);
  });
  box.hidden = editorImages.length === 0;
}
function clearEditorImages(editor) {
  // Uploaded images that were never published are left to the server's 24h
  // pending reaper; here we only release local object URLs.
  editorImages.forEach((im) => { if (im.local) { try { URL.revokeObjectURL(im.preview); } catch (e) {} } });
  editorImages = [];
  renderEditorImages(editor);
}
// #56 — 120ms shrink/fade before releasing the slot (instant in reduced motion).
// If an uploaded image is removed before publishing, tell the server so files
// and quota are released immediately.
function removeEditorImage(editor, index, tile) {
  if (index < 0 || index >= editorImages.length) return;
  const finish = async () => {
    const im = editorImages[index];
    editorImages.splice(index, 1);
    renderEditorImages(editor);
    if (im && im.key && boot.viewer) {
      try { await memoPOST('/media/' + encodeURIComponent(im.key) + '/delete', {}); } catch (e) { /* reaper is the backstop */ }
    } else if (im && im.local) {
      try { URL.revokeObjectURL(im.preview); } catch (e) {}
    }
    const box = $('[data-editor-images]', editor);
    if (box) {
      const btn = $('[data-editor-image]', editor);
      const next = box.querySelectorAll('.editor__image-remove')[Math.min(index, editorImages.length - 1)];
      const target = next || btn;
      if (target && target.focus) target.focus();
    }
  };
  if (reduceMotion() || !tile) { finish(); return; }
  tile.classList.add('is-removing');
  let done = false;
  const once = () => { if (done) return; done = true; finish(); };
  tile.addEventListener('transitionend', once, { once: true });
  setTimeout(once, 170);
}

// Front-end pre-compression: long edge ≤2048, WebP target ≤1.5MB (GIF ≤5MB
// kept as-is so animation survives). Falls back to the original blob on any
// browser that cannot encode WebP; the server validates again regardless.
async function compressImageFile(file) {
  if (file.type === 'image/gif') return file;
  try {
    const bitmap = await createImageBitmap(file);
    const long = Math.max(bitmap.width, bitmap.height);
    const scale = long > 2048 ? 2048 / long : 1;
    const w = Math.max(1, Math.round(bitmap.width * scale));
    const h = Math.max(1, Math.round(bitmap.height * scale));
    const canvas = document.createElement('canvas');
    canvas.width = w; canvas.height = h;
    const ctx = canvas.getContext('2d');
    ctx.drawImage(bitmap, 0, 0, w, h);
    if (typeof bitmap.close === 'function') bitmap.close();
    let blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/webp', 0.82));
    if (!blob) return file;
    let q = 0.82;
    while (blob.size > 1.5 * 1024 * 1024 && q > 0.5) {
      q -= 0.12;
      blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/webp', q));
    }
    if (blob.size > 10 * 1024 * 1024) return file;
    return new File([blob], (file.name || 'image').replace(/\.[^.]+$/, '') + '.webp', { type: 'image/webp' });
  } catch (e) {
    return file;
  }
}

async function uploadEditorFiles(editor, files) {
  const room = MAX_EDITOR_IMAGES - editorImages.length;
  const picked = Array.from(files).filter((f) => f && f.type.startsWith('image/')).slice(0, Math.max(0, room));
  if (!picked.length) {
    if (editorImages.length >= MAX_EDITOR_IMAGES) toast(`最多添加 ${MAX_EDITOR_IMAGES} 张图片`, 'warning', 2000);
    return;
  }
  // Local preview with object URLs first (no blank frame), then swap to the
  // server thumb when the upload completes.
  const placeholders = picked.map((file) => ({
    key: '', local: true, file: file, preview: URL.createObjectURL(file), url: '', mediumUrl: '',
    fullUrl: '', isGif: file.type === 'image/gif', uploading: true,
  }));
  editorImages = editorImages.concat(placeholders);
  renderEditorImages(editor);
  if (!boot.viewer) {
    // M1 preview site: local preview only, no persistence (SPEC §7 M1).
    placeholders.forEach((p) => { p.uploading = false; });
    renderEditorImages(editor);
    toast('演示模式：图片仅在本页预览，不会上传', 'info');
    return;
  }
  const visibility = $('[data-editor-visibility]', editor)?.value || 'public';
  for (const ph of placeholders) {
    try {
      const file = await compressImageFile(ph.file);
      const form = new FormData();
      form.append('images', file, file.name || 'image.webp');
      if (visibility !== 'public') form.append('visibility', visibility);
      const res = await fetch('/media/upload', {
        method: 'POST', credentials: 'same-origin',
        headers: { 'X-CSRF-Token': boot.csrf || '' }, body: form,
      });
      let data = null;
      try { data = await res.json(); } catch (e) { /* ignore */ }
      if (!res.ok || !data || !data.ok || !data.images || !data.images.length) {
        throw new Error((data && data.message) || `上传失败（${res.status}）`);
      }
      const im = data.images[0];
      if (ph.local) { try { URL.revokeObjectURL(ph.preview); } catch (e) {} }
      ph.local = false; ph.uploading = false; ph.key = im.key;
      ph.preview = im.url; ph.url = im.url; ph.mediumUrl = im.mediumUrl;
      ph.fullUrl = im.fullUrl; ph.isGif = !!im.isGif;
      // Keep the server-reported geometry + placeholder colour so a freshly
      // published card can render the same media grid as SSR (no refresh).
      ph.width = im.width; ph.height = im.height; ph.color = im.color;
      renderEditorImages(editor);
    } catch (err) {
      const idx = editorImages.indexOf(ph);
      if (idx >= 0) editorImages.splice(idx, 1);
      if (ph.local) { try { URL.revokeObjectURL(ph.preview); } catch (e) {} }
      renderEditorImages(editor);
      toast(err.message || '图片上传失败', 'error');
    }
  }
}

document.addEventListener('change', (e) => {
  const file = e.target.closest?.('[data-editor-file]');
  if (!file || !file.files) return;
  const editor = file.closest('[data-editor]');
  if (!editor) return;
  const room = MAX_EDITOR_IMAGES - editorImages.length;
  const picked = Array.from(file.files).filter((f) => f.type.startsWith('image/')).slice(0, Math.max(0, room));
  if (picked.length) {
    uploadEditorFiles(editor, picked);
  } else if (editorImages.length >= MAX_EDITOR_IMAGES) {
    toast(`最多添加 ${MAX_EDITOR_IMAGES} 张图片`, 'warning', 2000);
  }
  file.value = '';
});

// M3: paste & drag-drop into the editor share the same upload path.
document.addEventListener('paste', (e) => {
  const ta = e.target.closest?.('[data-editor-input]');
  if (!ta) return;
  const editor = ta.closest('[data-editor]');
  if (!editor || !e.clipboardData || !e.clipboardData.files) return;
  const files = Array.from(e.clipboardData.files).filter((f) => f.type.startsWith('image/'));
  if (!files.length) return;
  e.preventDefault();
  uploadEditorFiles(editor, files);
});
document.addEventListener('dragover', (e) => {
  const editor = e.target.closest?.('[data-editor]');
  if (editor && e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) e.preventDefault();
});
document.addEventListener('drop', (e) => {
  const editor = e.target.closest?.('[data-editor]');
  if (!editor || !e.dataTransfer || !e.dataTransfer.files) return;
  const files = Array.from(e.dataTransfer.files).filter((f) => f.type.startsWith('image/'));
  if (!files.length) return;
  e.preventDefault();
  uploadEditorFiles(editor, files);
});

// Delegated editor events
document.addEventListener('input', (e) => {
  const tagInput = e.target.closest?.('[data-tag-input]');
  if (tagInput) {
    const editor = tagInput.closest('[data-editor]');
    if (!editor) return;
    const val = tagInput.value;
    if (/[\s,，、;；]/.test(val)) {
      const parts = JottyCore.splitTagInput(val);
      if (parts.length) addEditorTags(editor, parts);
      tagInput.value = '';
      hideTagSuggest(editor);
    } else {
      updateTagFieldSuggest(editor);
    }
    return;
  }
  const ta = e.target.closest?.('[data-editor-input]');
  if (!ta) return;
  const editor = ta.closest('[data-editor]');
  if (!editor) return;
  updateCharCount(editor);
  autosizeTextarea(ta);
  updateFormatState(editor);
  writeDraft(editor);
  draftLabel(editor);
});

document.addEventListener('keyup', (e) => {
  const ta = e.target.closest?.('[data-editor-input]');
  if (ta) updateFormatState(ta.closest('[data-editor]'));
});
document.addEventListener('selectionchange', () => {
  const ae = document.activeElement;
  if (ae && ae.matches?.('[data-editor-input]')) {
    const editor = ae.closest('[data-editor]');
    if (editor) updateFormatState(editor);
  }
});

document.addEventListener('keydown', (e) => {
  const tagInput = e.target.closest?.('[data-tag-input]');
  if (!tagInput) return;
  const editor = tagInput.closest('[data-editor]');
  if (!editor) return;
  if (e.isComposing) return;
  if (e.key === 'Enter' || e.key === ',' || e.key === '，' || e.key === ' ' || e.key === ';' || e.key === '；') {
    e.preventDefault();
    const val = tagInput.value;
    if (val.trim()) addEditorTags(editor, val);
    tagInput.value = '';
    hideTagSuggest(editor);
    return;
  }
  if (e.key === 'Backspace' && !tagInput.value) {
    const tags = editorState(editor).tags || [];
    if (tags.length) { e.preventDefault(); removeEditorTag(editor, tags.length - 1); }
    return;
  }
  if (e.key === 'Escape') {
    const box = $('[data-tag-suggest]', editor);
    if (box && !box.hidden) { hideTagSuggest(editor); return; }
    const toggle = $('[data-tag-toggle]', editor);
    closeTagPop(editor);
    if (toggle) toggle.focus();
  }
});

document.addEventListener('focusin', (e) => {
  const tagInput = e.target.closest?.('[data-tag-input]');
  if (!tagInput) return;
  const editor = tagInput.closest('[data-editor]');
  if (editor) updateTagFieldSuggest(editor);
});

document.addEventListener('focusout', (e) => {
  const tagInput = e.target.closest?.('[data-tag-input]');
  if (!tagInput) return;
  const editor = tagInput.closest('[data-editor]');
  if (!editor) return;
  if (tagInput.value.trim()) {
    addEditorTags(editor, tagInput.value);
    tagInput.value = '';
  }
  hideTagSuggest(editor);
});

// Keep focus in the tag input while clicking a suggestion item.
document.addEventListener('mousedown', (e) => {
  if (e.target.closest?.('[data-tag-suggest]')) e.preventDefault();
});

document.addEventListener('click', (e) => {
  const target = e.target;
  if (!(target instanceof Element)) return;

  const editor = target.closest('[data-editor]');
  if (editor) {
    if (!target.closest('[data-editor-tags]')) closeTagPop(editor);
    const tagToggle = target.closest('[data-tag-toggle]');
    if (tagToggle) {
      const pop = $('[data-tag-pop]', editor);
      if (pop) setTagPopOpen(editor, pop.hidden);
      return;
    }
    const fieldSuggest = target.closest('[data-tag-suggest-pick]');
    if (fieldSuggest) {
      const input = $('[data-tag-input]', editor);
      addEditorTags(editor, fieldSuggest.dataset.tagSuggestPick || '');
      if (input) { input.value = ''; input.focus(); }
      hideTagSuggest(editor);
      return;
    }
    const tagRemove = target.closest('[data-tag-remove]');
    if (tagRemove) {
      removeEditorTag(editor, Number(tagRemove.dataset.tagRemove));
      const input = $('[data-tag-input]', editor);
      if (input) input.focus();
      return;
    }
    // #56 — remove a preview image (mouse / keyboard both fire `click`).
    const rmBtn = target.closest('[data-editor-image-remove]');
    if (rmBtn) {
      e.preventDefault();
      const tile = rmBtn.closest('.editor__image');
      removeEditorImage(editor, Number(rmBtn.dataset.editorImageRemove), tile);
      return;
    }
    if (target.closest('[data-editor-expand]')) {
      editor.classList.remove('is-collapsed');
      const ta = $('[data-editor-input]', editor);
      if (ta) requestAnimationFrame(() => ta.focus());
      return;
    }
    if (target.closest('[data-editor-collapse]')) {
      if (editor.dataset.mode === 'inline') { closeInlineEditor(editor); return; }
      editor.classList.add('is-collapsed');
      return;
    }
    const tabBtn = target.closest('[data-editor-tab]');
    if (tabBtn) { switchEditorTab(editor, tabBtn.dataset.editorTab); return; }

    // v3.38: heading level picker + mobile "more formats" popover
    const headingBtn = target.closest('[data-heading-btn]');
    const headingMenu = $('[data-heading-menu]', editor);
    const tbMoreBtn = target.closest('[data-toolbar-more]');
    const tbMoreMenu = $('[data-toolbar-more-menu]', editor);
    if (headingBtn && headingMenu) {
      const willOpen = headingMenu.hidden;
      closeAllMenus(headingMenu);
      headingMenu.hidden = !willOpen;
      headingBtn.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
      if (willOpen) { updateFormatState(editor); positionToolbarMenu(headingMenu, headingBtn); }
      return;
    }
    const headingPick = target.closest('[data-heading-pick]');
    if (headingPick && headingMenu && editor.contains(headingPick)) {
      const ta = $('[data-editor-input]', editor);
      if (ta) applyHeading(ta, Number(headingPick.dataset.headingPick) || 0);
      headingMenu.hidden = true;
      const hb = $('[data-heading-btn]', editor);
      if (hb) hb.setAttribute('aria-expanded', 'false');
      return;
    }
    if (tbMoreBtn && tbMoreMenu) {
      const willOpen = tbMoreMenu.hidden;
      closeAllMenus(tbMoreMenu);
      tbMoreMenu.hidden = !willOpen;
      tbMoreBtn.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
      if (willOpen) { updateFormatState(editor); positionToolbarMenu(tbMoreMenu, tbMoreBtn); }
      return;
    }
    const fmtBtn = target.closest('[data-fmt]');
    if (fmtBtn) {
      applyFormat(editor, fmtBtn.dataset.fmt);
      const inMore = fmtBtn.closest('[data-toolbar-more-menu]');
      if (inMore) {
        inMore.hidden = true;
        const mb = $('[data-toolbar-more]', editor);
        if (mb) mb.setAttribute('aria-expanded', 'false');
      }
      return;
    }

    // v3.21 #52: image button — local preview + demo toast (M1, max 4).
    if (target.closest('[data-editor-image]')) {
      const file = $('[data-editor-file]', editor);
      if (file) file.click();
      return;
    }

    // Visibility picker
    const visBtn = target.closest('[data-vis-btn]');
    const visMenu = $('[data-vis-menu]', editor);
    if (visBtn && visMenu) {
      const willOpen = visMenu.hidden;
      visMenu.hidden = !willOpen;
      visBtn.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
      closeAllMenus(visMenu);
      if (willOpen) positionVisMenu(editor);
      return;
    }
    const visItem = target.closest('[data-vis]');
    if (visItem && visMenu && editor.contains(visItem)) {
      setEditorVisibility(editor, visItem.dataset.vis);
      visMenu.hidden = true;
      const vb = $('[data-vis-btn]', editor);
      if (vb) { vb.setAttribute('aria-expanded', 'false'); vb.focus(); }
      return;
    }

    // More menu
    const moreBtn = target.closest('[data-editor-more]');
    const moreMenu = $('[data-more-menu]', editor);
    if (moreBtn && moreMenu) {
      const willOpen = moreMenu.hidden;
      moreMenu.hidden = !willOpen;
      moreBtn.setAttribute('aria-expanded', willOpen ? 'true' : 'false');
      closeAllMenus(moreMenu);
      return;
    }
    if (target.closest('[data-editor-discard]')) {
      const ta = $('[data-editor-input]', editor);
      if (ta) { ta.value = ''; ta.style.height = ''; }
      if (moreMenu) moreMenu.hidden = true;
      const mb = $('[data-editor-more]', editor);
      if (mb) mb.setAttribute('aria-expanded', 'false');
      if (editor.dataset.mode === 'inline') { closeInlineEditor(editor); }
      else {
        resetEditorAfterPublish(editor);
        editor.classList.add('is-collapsed');
      }
      toast('已丢弃草稿', 'info', 1800);
      return;
    }
    if (target.closest('[data-editor-cancel]')) {
      closeInlineEditor(editor);
      return;
    }
    if (target.closest('[data-publish]')) {
      publishEditor(editor);
      return;
    }
    // click inside editor but outside menus closes open menus
    if (!target.closest('.vis-picker') && visMenu && !visMenu.hidden) {
      visMenu.hidden = true;
      const vb = $('[data-vis-btn]', editor);
      if (vb) vb.setAttribute('aria-expanded', 'false');
    }
    if (!target.closest('.more-wrap') && moreMenu && !moreMenu.hidden) {
      moreMenu.hidden = true;
      const mb = $('[data-editor-more]', editor);
      if (mb) mb.setAttribute('aria-expanded', 'false');
    }
    if (!target.closest('[data-toolbar-more-menu]') && !target.closest('[data-toolbar-more]') && tbMoreMenu && !tbMoreMenu.hidden) {
      tbMoreMenu.hidden = true;
      const tmb = $('[data-toolbar-more]', editor);
      if (tmb) tmb.setAttribute('aria-expanded', 'false');
    }
    if (!target.closest('[data-heading-menu]') && !target.closest('[data-heading-btn]') && headingMenu && !headingMenu.hidden) {
      headingMenu.hidden = true;
      const hb2 = $('[data-heading-btn]', editor);
      if (hb2) hb2.setAttribute('aria-expanded', 'false');
    }
    return;
  }

  // Outside click closes editor popovers
  if (!target.closest('[data-editor-tags]')) closeTagPops(null);
  if (!target.closest('.vis-picker')) {
    $$('[data-vis-menu]').forEach((m) => {
      if (!m.hidden) {
        m.hidden = true;
        const b = m.parentElement?.querySelector('[data-vis-btn]');
        if (b) b.setAttribute('aria-expanded', 'false');
      }
    });
  }
  if (!target.closest('.more-wrap')) {
    $$('[data-more-menu]').forEach((m) => {
      if (!m.hidden) {
        m.hidden = true;
        const b = m.closest('[data-editor]')?.querySelector('[data-editor-more]');
        if (b) b.setAttribute('aria-expanded', 'false');
      }
    });
  }
  if (!target.closest('[data-toolbar-more-menu]') && !target.closest('[data-toolbar-more]')) {
    $$('[data-toolbar-more-menu]').forEach((m) => {
      if (!m.hidden) {
        m.hidden = true;
        const b = m.closest('[data-editor]')?.querySelector('[data-toolbar-more]');
        if (b) b.setAttribute('aria-expanded', 'false');
      }
    });
  }
  if (!target.closest('[data-heading-menu]') && !target.closest('[data-heading-btn]')) {
    $$('[data-heading-menu]').forEach((m) => {
      if (!m.hidden) {
        m.hidden = true;
        const b = m.closest('[data-editor]')?.querySelector('[data-heading-btn]');
        if (b) b.setAttribute('aria-expanded', 'false');
      }
    });
  }
});

function closeAllMenus(except) {
  $$('[data-vis-menu], [data-more-menu], [data-toolbar-more-menu], [data-heading-menu]').forEach((m) => {
    if (m === except) return;
    if (!m.hidden) {
      m.hidden = true;
      const editor = m.closest('[data-editor]');
      if (editor) {
        ['[data-vis-btn]', '[data-editor-more]', '[data-toolbar-more]', '[data-heading-btn]'].forEach((sel) => {
          const b = $(sel, editor);
          if (b) b.setAttribute('aria-expanded', 'false');
        });
      }
    }
  });
}

window.addEventListener('resize', () => {
  $$('[data-tag-pop]').forEach((pop) => {
    if (pop.hidden) return;
    const editor = pop.closest('[data-editor]');
    if (editor) positionTagPop(editor);
  });
  $$('[data-vis-menu]').forEach((menu) => {
    if (menu.hidden) return;
    const editor = menu.closest('[data-editor]');
    if (editor) positionVisMenu(editor);
  });
  $$('[data-toolbar-more-menu], [data-heading-menu]').forEach((menu) => {
    if (menu.hidden) return;
    const editor = menu.closest('[data-editor]');
    if (!editor) return;
    const anchor = menu.matches('[data-heading-menu]') ? $('[data-heading-btn]', editor) : $('[data-toolbar-more]', editor);
    if (anchor) positionToolbarMenu(menu, anchor);
  });
});

/* v3.38: touch devices have no hover — long-press a toolbar button to see its
   label (the "more formats" menu already shows icon + text labels). */
let toolbarTipTimer = 0;
let toolbarTipEl = null;
function hideToolbarTip() {
  clearTimeout(toolbarTipTimer);
  toolbarTipTimer = 0;
  if (toolbarTipEl) { toolbarTipEl.remove(); toolbarTipEl = null; }
}
function showToolbarTip(btn) {
  const text = btn.getAttribute('aria-label') || btn.getAttribute('title') || '';
  if (!text) return;
  hideToolbarTip();
  toolbarTipEl = el('div', { class: 'toolbar-tip', role: 'tooltip', text });
  document.body.appendChild(toolbarTipEl);
  const r = btn.getBoundingClientRect();
  const tr = toolbarTipEl.getBoundingClientRect();
  const left = Math.min(Math.max(8, r.left + r.width / 2 - tr.width / 2), window.innerWidth - tr.width - 8);
  const top = Math.max(8, r.top - tr.height - 8);
  toolbarTipEl.style.left = `${Math.round(left)}px`;
  toolbarTipEl.style.top = `${Math.round(top)}px`;
}
document.addEventListener('touchstart', (e) => {
  const btn = e.target instanceof Element ? e.target.closest('[data-toolbar] .tool-btn') : null;
  if (!btn) { hideToolbarTip(); return; }
  hideToolbarTip();
  toolbarTipTimer = setTimeout(() => showToolbarTip(btn), 420);
}, { passive: true });
['touchend', 'touchcancel', 'touchmove', 'scroll'].forEach((evt) => {
  document.addEventListener(evt, hideToolbarTip, { passive: true });
});
