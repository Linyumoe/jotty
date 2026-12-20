/* Split from app-pages.js (behaviour-equivalent refactor); shares the app global scope. */
'use strict';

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
      message: '彻底删除后不可恢复，笔记、反应与图片文件会立即清理。',
      confirmText: '彻底删除',
      danger: true,
    } : {
      title: '恢复这条笔记？',
      message: '恢复后笔记会重新出现在时间线与主页。',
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
  // v3.38: 令牌创建/吊销表单走 pjax 表单模式，保存后由服务端片段原地更新并弹 Toast；
  // 这里只负责空名称的即时校验，避免无效提交。
  const list = $('[data-token-list]');
  const revokeForm = document.getElementById('token-revoke-form');
  if (list && bindOnce(list, 'TokenList')) {
    list.addEventListener('click', async (e) => {
      const btn = e.target.closest('[data-token-revoke]');
      if (!btn || !revokeForm) return;
      const name = btn.dataset.tokenName || '';
      const ok = await confirmDialog({
        title: '吊销这个 API 令牌？',
        message: `吊销后使用令牌「${name}」的调用会立即失败，且无法恢复。`,
        confirmText: '吊销令牌',
        danger: true,
      });
      if (!ok) return;
      revokeForm.action = '/settings/tokens/' + encodeURIComponent(btn.dataset.tokenRevoke) + '/revoke';
      if (!pjaxSubmitForm(revokeForm)) revokeForm.submit();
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
