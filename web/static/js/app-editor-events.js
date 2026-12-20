/* Split from app-editor.js (behaviour-equivalent refactor); shares the app global scope. */
'use strict';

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
