/* Split from app-editor.js (behaviour-equivalent refactor); shares the app global scope. */
'use strict';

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
    el('a', { class: 'menu__item', role: 'menuitem', href: '#', dataset: { action: 'comments' }, html: `${svgIcon('reaction', 'icon icon--sm')}<span>查看评论</span>` }),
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
      const commentsLink = $('[data-action="comments"]', card);
      if (commentsLink) commentsLink.href = '/m/' + saved.id + '#comments';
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
