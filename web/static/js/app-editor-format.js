/* Split from app-editor.js (behaviour-equivalent refactor); shares the app global scope. */
'use strict';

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
