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

  return { extractTags: extractTags, isRealNoteCard: isRealNoteCard, reconcileReactionResponse: reconcileReactionResponse };
});
