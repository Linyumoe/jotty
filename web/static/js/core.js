/* Jotty (小记) — pure front-end logic shared by the browser module and the
 * node:test unit tests. Loaded as a classic script before app.js and exposed
 * as window.JottyCore; also exported via CommonJS when required from Node.
 * Keep this file free of DOM/window access so tests need no browser.
 */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.JottyCore = api;
})(typeof globalThis !== 'undefined' ? globalThis : this, function () {
  'use strict';

  // Extract at most 8 unique hashtags (#tag) from plain note text.
  function extractTags(text) {
    const out = [];
    const re = /(?:^|\s)#([^\s#]{1,30})/g;
    let m;
    while ((m = re.exec(String(text || '')))) {
      if (!out.includes(m[1])) out.push(m[1]);
    }
    return out.slice(0, 8);
  }

  // A card is a persisted real note only when it is not flagged as a
  // demo/local card and carries a numeric server note id (single source of
  // truth for the real-vs-demo branch in app.js).
  function isRealNoteCard(card) {
    if (!card || !card.dataset) return false;
    const d = card.dataset;
    if (d.demo === '1' || d.localNote) return false;
    return !!(d.noteId && /^\d+$/.test(String(d.noteId)));
  }

  // Reconcile a reaction toggle response with the optimistic UI state.
  // The server's active/count win when present and valid; otherwise keep the
  // optimistic values so older responses without a body still work.
  function reconcileReactionResponse(active, currentCount, data) {
    const nextActive = data && typeof data.active === 'boolean' ? data.active : !!active;
    let fallbackCount = parseInt(currentCount, 10);
    if (!Number.isFinite(fallbackCount) || fallbackCount < 0) fallbackCount = 0;
    const nextCount = data && typeof data.count === 'number' && Number.isFinite(data.count)
      ? data.count
      : fallbackCount;
    return { active: nextActive, count: nextCount };
  }

  // Editor tag field helpers (v0.22.0): independent tags are NOT typed into
  // the note body anymore; they live in a dedicated input rendered as chips.
  // Split raw input on whitespace / commas / semicolons (including full-width).
  function splitTagInput(raw) {
    return String(raw || '').split(/[\s,，、;；]+/).map((t) => t.trim()).filter(Boolean);
  }

  // Normalise one tag: strip leading '#' and whitespace, validate 1–30 chars
  // of letters / digits (incl. CJK) / _ - /. Returns '' when invalid.
  function normalizeTag(raw) {
    let t = String(raw || '').trim();
    while (t.startsWith('#')) t = t.slice(1).trim();
    if (!t) return '';
    if (!/^[\p{L}\p{N}_/-]{1,30}$/u.test(t)) return '';
    return t;
  }

  // Merge incoming raw tags into the existing list (case-insensitive dedupe,
  // capped at max). Returns { tags, added, rejected, duplicate, full }.
  function mergeTags(existing, incoming, max) {
    const limit = typeof max === 'number' && max > 0 ? max : 10;
    const tags = Array.isArray(existing) ? existing.slice() : [];
    const seen = new Set(tags.map((t) => String(t).toLowerCase()));
    const list = Array.isArray(incoming) ? incoming : splitTagInput(incoming);
    let added = 0;
    let duplicate = 0;
    let rejected = 0;
    let full = 0;
    for (const raw of list) {
      const t = normalizeTag(raw);
      if (!t) { rejected++; continue; }
      const key = t.toLowerCase();
      if (seen.has(key)) { duplicate++; continue; }
      if (tags.length >= limit) { full++; continue; }
      seen.add(key);
      tags.push(t);
      added++;
    }
    return { tags: tags, added: added, duplicate: duplicate, rejected: rejected, full: full };
  }

  // Parse data-tags (space separated) into a clean tag array.
  function parseTagsAttr(raw) {
    return splitTagInput(raw).map(normalizeTag).filter(Boolean);
  }

  // Comment composer live counter (v3.64): count Unicode code points so CJK
  // and astral emoji each count as one character, matching the server's rune
  // limit (1–500 chars).
  function commentCharCount(text) {
    return Array.from(String(text == null ? '' : text)).length;
  }

  return {
    extractTags: extractTags,
    isRealNoteCard: isRealNoteCard,
    reconcileReactionResponse: reconcileReactionResponse,
    splitTagInput: splitTagInput,
    normalizeTag: normalizeTag,
    mergeTags: mergeTags,
    parseTagsAttr: parseTagsAttr,
    commentCharCount: commentCharCount,
  };
});
