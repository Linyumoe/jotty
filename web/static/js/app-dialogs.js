/* Split from app-notes.js (behaviour-equivalent refactor); shares the app global scope. */
'use strict';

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
