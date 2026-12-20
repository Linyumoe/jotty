/* Split from app-editor.js (behaviour-equivalent refactor); shares the app global scope. */
'use strict';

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
