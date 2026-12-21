/* Split from app-pages.js (behaviour-equivalent refactor); shares the app global scope. */
'use strict';

// Row whose badge/title dialog was opened. Module-level so the document-level
// dialog delegate below can reach it even when a pjax morph replaces the dialog
// node and initAdminMembers() short-circuits on bindOnce.
let membersActiveRow = null;
let membersDialogDocBound = false;

function bindMemberDialogsOnce() {
  if (membersDialogDocBound) return;
  membersDialogDocBound = true;
  document.addEventListener('click', (e) => {
    const t = e.target;
    if (!(t instanceof Element)) return;
    // Close buttons / backdrop clicks for both member dialogs.
    if (t.closest('[data-dialog-close]')) {
      const d = t.closest('dialog');
      if (d && (d.hasAttribute('data-member-titles-dialog') || d.hasAttribute('data-member-badges-dialog'))) d.close();
      return;
    }
    if (t.matches('[data-member-titles-dialog], [data-member-badges-dialog]')) { t.close(); return; }
    const save = t.closest('[data-member-titles-save], [data-member-badges-save]');
    if (!save) return;
    const isTitle = save.hasAttribute('data-member-titles-save');
    const dialog = save.closest(isTitle ? '[data-member-titles-dialog]' : '[data-member-badges-dialog]');
    if (!dialog || !membersActiveRow) return;
    const wearSel = isTitle ? '[data-title-wear-pick]:checked' : '[data-badge-wear-pick]:checked';
    const grantSel = isTitle ? '[data-title-grant]' : '[data-badge-grant]';
    const wear = $(wearSel, dialog);
    const wearId = wear ? wear.value : '0';
    const granted = $$(grantSel, dialog).filter((cb) => cb.checked).map((cb) => cb.value);
    if (wearId !== '0' && !granted.includes(wearId)) granted.push(wearId);
    dialog.close();
    submitHiddenForm('member-action-form', isTitle
      ? { action: 'titles', user_id: membersActiveRow.dataset.userId, granted: granted.join(','), title_id: wearId }
      : { action: 'badges', user_id: membersActiveRow.dataset.userId, granted: granted.join(','), badge_id: wearId });
  });
}

function initAdminMembers() {
  const root = $('[data-members-root]');
  if (!root || !bindOnce(root, 'Members')) return;
  bindMemberDialogsOnce();
  // Dialogs live outside [data-members-root]. pjax morph may keep the root
  // (so bindOnce short-circuits) while replacing a dialog node because its
  // badge/title options changed — a captured reference then points at a node
  // detached from the document and showModal() throws "element is not in a
  // Document" (the button looks dead). Resolve dialogs at click time instead.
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
    membersActiveRow = row;

    if (action === 'quota') {
      if (row.dataset.owner === '1') return;
      const current = $('.quota-cell__text', row)?.textContent || '';
      const val = await promptDialog({
        title: '调整图片配额',
        message: `为 ${display}（@${username}）设置图片配额（MB），留空恢复默认。当前：${current}`,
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
      const titlesDialog = $('[data-member-titles-dialog]');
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
      if (!titlesDialog.isConnected) document.body.appendChild(titlesDialog);
      titlesDialog.showModal();
      return;
    }

    if (action === 'badges') {
      const badgesDialog = $('[data-member-badges-dialog]');
      if (!badgesDialog || !activeRow) return;
      const nameEl = $('[data-member-badges-name]', badgesDialog);
      if (nameEl) nameEl.textContent = `${display}（@${username}）`;
      const granted = new Set((row.dataset.badgeGranted || '').split(',').filter(Boolean));
      const currentBadge = row.dataset.badgeId || '0';
      const isOwnerRow = row.dataset.owner === '1';
      $$('[data-badge-grant]', badgesDialog).forEach((cb) => { cb.checked = granted.has(cb.value); });
      $$('[data-badge-wear-pick]', badgesDialog).forEach((r) => { r.checked = r.value === currentBadge; });
      // v0.27.0: the system badge「站长」row is only visible on the owner's
      // own row, where it is always held (checkbox checked + locked).
      $$('[data-badge-row]', badgesDialog).forEach((br) => {
        if (br.dataset.badgeSystem !== '1') return;
        br.hidden = !isOwnerRow;
        const cb = $('[data-badge-grant]', br);
        if (cb) { cb.checked = isOwnerRow; cb.disabled = isOwnerRow; }
      });
      if (!$('[data-badge-wear-pick]:checked', badgesDialog)) {
        const noneRadio = $('[data-badge-wear-pick][value="0"]', badgesDialog);
        if (noneRadio) noneRadio.checked = true;
      }
      if (!badgesDialog.isConnected) document.body.appendChild(badgesDialog);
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
      message = `将为 ${display}（@${username}）生成临时密码并退出其全部会话，下次登录需改密。`;
      confirmText = '重置密码';
      formAction = 'reset_password';
    } else if (action === 'toggle-status') {
      const disabled = row.dataset.status !== 'active';
      title = disabled ? '启用该成员？' : '禁用该成员？';
      message = disabled
        ? `启用后 ${display}（@${username}）可重新登录。`
        : `禁用后 ${display}（@${username}）将被退出登录且无法登录，数据保留。`;
      confirmText = disabled ? '启用成员' : '禁用成员';
      formAction = disabled ? 'enable' : 'disable';
    } else if (action === 'delete') {
      title = '删除该成员？';
      message = `将永久删除 ${display}（@${username}）及其全部笔记、图片、头像、反应、授予与会话。`;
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
      message: `将头衔「${name}」授予全部成员？已持有的会跳过，不改变当前佩戴。`,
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
      else if (/[<>\u0000-\u001F\u007F]/.test(name) || zeroWidthRe.test(name)) err = '名称包含不支持的字符';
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
  const { editDialog, deleteDialog, nameInput, nameError, nameHint, preselectColor, preselectIcon, setEditingId } = badgeCtx;
  const target = e.target;
  if (!(target instanceof Element)) return;
  const openBtn = target.closest('[data-badge-open]');
  if (!openBtn) return;
  const mode = openBtn.dataset.badgeOpen;
  const card = openBtn.closest('[data-badge-card]');
  if (mode === 'create' || mode === 'edit') {
    if (!editDialog) return;
    const id = mode === 'edit' ? (openBtn.dataset.badgeId || card?.dataset.badgeId || '') : '';
    const isSystem = mode === 'edit' && (openBtn.dataset.badgeSystem === '1' || card?.dataset.badgeSystem === '1');
    setEditingId(id);
    const heading = $('[data-badge-edit-title]', editDialog);
    if (heading) heading.textContent = isSystem ? '编辑系统徽标' : (mode === 'edit' ? '编辑徽标' : '新建徽标');
    if (nameError) nameError.hidden = true;
    nameInput.classList.remove('is-invalid');
    // v0.27.0: the system badge「站长」cannot be renamed; only color/icon.
    nameInput.readOnly = isSystem;
    if (nameHint) nameHint.hidden = !isSystem;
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
      message: `将徽标「${name}」授予全部成员？已持有的会跳过，不改变当前佩戴。`,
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
  const nameHint = editDialog ? $('[data-badge-name-hint]', editDialog) : null;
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
    editDialog, deleteDialog, nameInput, nameError, nameHint, preselectColor, preselectIcon,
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
      else if (/[<>\u0000-\u001F\u007F]/.test(name) || zeroWidthRe.test(name)) err = '名称包含不支持的字符';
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


// v3.42: preset persona cards on /admin/ai prefill the create form; everything
// stays editable before submit.
function initAdminAI() {
  // persona avatar: MD-style "选择图片" button opens the hidden native file
  // input; the selected file name is echoed back so the button stays a real
  // <button> (keyboard accessible) while the native picker is no longer shown.
  $$('[data-ai-avatar-form]').forEach((form) => {
    const input = $('[data-ai-avatar-input]', form);
    const pick = $('[data-ai-avatar-pick]', form);
    const name = $('[data-ai-avatar-name]', form);
    if (!input || !pick) return;
    if (bindOnce(pick, 'AIAvatarPick')) {
      pick.addEventListener('click', () => input.click());
    }
    if (bindOnce(input, 'AIAvatarInput')) {
      input.addEventListener('change', () => {
        const file = input.files && input.files[0];
        if (name) {
          name.textContent = file ? file.name : '';
          name.hidden = !file;
        }
      });
    }
  });

  const root = $('[data-ai-presets]');
  if (!root || !bindOnce(root, 'AIPresets')) return;
  root.addEventListener('click', (e) => {
    const btn = e.target.closest('[data-ai-preset]');
    if (!btn) return;
    const form = $('[data-ai-create-form]');
    if (!form) return;
    const details = form.closest('details');
    if (details) details.open = true;
    const fill = (name, value) => {
      const el = form.querySelector('input[name="' + name + '"], textarea[name="' + name + '"]');
      if (el) el.value = value || '';
    };
    fill('username', btn.dataset.username);
    fill('display_name', btn.dataset.displayName);
    fill('temperature', btn.dataset.temperature);
    fill('max_tokens', btn.dataset.maxTokens);
    fill('daily_limit', btn.dataset.dailyLimit);
    fill('reply_limit', btn.dataset.replyLimit);
    fill('prompt', btn.dataset.prompt);
    root.querySelectorAll('[data-ai-preset]').forEach((b) => b.classList.toggle('is-active', b === btn));
    form.scrollIntoView({ behavior: 'smooth', block: 'start' });
    const promptEl = form.querySelector('textarea[name="prompt"]');
    if (promptEl) promptEl.focus({ preventScroll: true });
  });
}
