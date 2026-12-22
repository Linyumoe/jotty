'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const core = require('../../web/static/js/core.js');

test('extractTags: empty or missing text returns []', () => {
  assert.deepEqual(core.extractTags(''), []);
  assert.deepEqual(core.extractTags(null), []);
  assert.deepEqual(core.extractTags('没有标签的普通文字'), []);
});

test('extractTags: finds hashtags, dedupes and keeps order', () => {
  assert.deepEqual(core.extractTags('#生活 今天 #工作 和 #生活'), ['生活', '工作']);
  assert.deepEqual(core.extractTags('第一行 #alpha\n第二行 #beta #alpha'), ['alpha', 'beta']);
});

test('extractTags: only matches hashtags at start or after whitespace', () => {
  assert.deepEqual(core.extractTags('foo#bar #ok'), ['ok']);
  assert.deepEqual(core.extractTags('a#b #c#d'), ['c']);
});

test('extractTags: caps the result at 8 unique tags', () => {
  const text = '#a #b #c #d #e #f #g #h #i #j';
  assert.deepEqual(core.extractTags(text), ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h']);
});

test('isRealNoteCard: only numeric note ids without demo/local flags are real', () => {
  assert.equal(core.isRealNoteCard({ dataset: { noteId: '42', demo: '0' } }), true);
  assert.equal(core.isRealNoteCard({ dataset: { noteId: '42' } }), true);
  assert.equal(core.isRealNoteCard({ dataset: { noteId: '42', demo: '1' } }), false);
  assert.equal(core.isRealNoteCard({ dataset: { noteId: '42', localNote: '1' } }), false);
  assert.equal(core.isRealNoteCard({ dataset: { noteId: 'local-abc' } }), false);
  assert.equal(core.isRealNoteCard({ dataset: { noteId: '' } }), false);
  assert.equal(core.isRealNoteCard({ dataset: {} }), false);
});

test('isRealNoteCard: missing card or dataset is not real', () => {
  assert.equal(core.isRealNoteCard(null), false);
  assert.equal(core.isRealNoteCard(undefined), false);
  assert.equal(core.isRealNoteCard({}), false);
});

test('reconcileReactionResponse: server active/count override optimistic values', () => {
  assert.deepEqual(core.reconcileReactionResponse(true, 1, { active: true, count: 3 }), { active: true, count: 3 });
  assert.deepEqual(core.reconcileReactionResponse(true, 1, { active: false, count: 0 }), { active: false, count: 0 });
  assert.deepEqual(core.reconcileReactionResponse(false, 2, { active: true, count: 5 }), { active: true, count: 5 });
});

test('reconcileReactionResponse: missing or invalid response falls back to optimistic state', () => {
  assert.deepEqual(core.reconcileReactionResponse(true, '2', {}), { active: true, count: 2 });
  assert.deepEqual(core.reconcileReactionResponse(false, '1', null), { active: false, count: 1 });
  assert.deepEqual(core.reconcileReactionResponse(true, 'not-a-number', { active: 'yes', count: '3' }), { active: true, count: 0 });
  assert.deepEqual(core.reconcileReactionResponse(true, '-4', { count: Number.NaN }), { active: true, count: 0 });
});

test('reconcileReactionResponse: server zero count is preserved for pill removal', () => {
  const next = core.reconcileReactionResponse(false, '1', { active: false, count: 0 });
  assert.equal(next.count, 0);
  assert.equal(next.active, false);
});

test('splitTagInput: splits on whitespace and CJK/latin separators', () => {
  assert.deepEqual(core.splitTagInput('alpha beta'), ['alpha', 'beta']);
  assert.deepEqual(core.splitTagInput('a,b，c、d;e；f'), ['a', 'b', 'c', 'd', 'e', 'f']);
  assert.deepEqual(core.splitTagInput('  生活\t工作\n'), ['生活', '工作']);
  assert.deepEqual(core.splitTagInput(''), []);
  assert.deepEqual(core.splitTagInput(null), []);
});

test('normalizeTag: strips leading #, validates charset and length', () => {
  assert.equal(core.normalizeTag('  #生活 '), '生活');
  assert.equal(core.normalizeTag('##work_2026'), 'work_2026');
  assert.equal(core.normalizeTag('a/b-c_d'), 'a/b-c_d');
  assert.equal(core.normalizeTag(''), '');
  assert.equal(core.normalizeTag('#'), '');
  assert.equal(core.normalizeTag('has space'), '');
  assert.equal(core.normalizeTag('bad!tag'), '');
  assert.equal(core.normalizeTag('x'.repeat(30)), 'x'.repeat(30));
  assert.equal(core.normalizeTag('x'.repeat(31)), '');
});

test('mergeTags: dedupes case-insensitively, rejects invalid, reports counts', () => {
  const res = core.mergeTags(['Alpha'], 'alpha beta #BETA bad! #gamma', 10);
  assert.deepEqual(res.tags, ['Alpha', 'beta', 'gamma']);
  assert.equal(res.added, 2);
  assert.equal(res.duplicate, 2);
  assert.equal(res.rejected, 1);
  assert.equal(res.full, 0);
});

test('mergeTags: respects max limit and flags overflow', () => {
  const res = core.mergeTags(['a', 'b'], ['c', 'd', 'e'], 3);
  assert.deepEqual(res.tags, ['a', 'b', 'c']);
  assert.equal(res.added, 1);
  assert.equal(res.full, 2);
  const keep = core.mergeTags(['x'], [], 10);
  assert.deepEqual(keep.tags, ['x']);
  assert.equal(keep.added, 0);
});

test('parseTagsAttr: parses space separated data-tags attribute safely', () => {
  assert.deepEqual(core.parseTagsAttr('quality batch3'), ['quality', 'batch3']);
  assert.deepEqual(core.parseTagsAttr('#生活  工作'), ['生活', '工作']);
  assert.deepEqual(core.parseTagsAttr('bad! good'), ['good']);
  assert.deepEqual(core.parseTagsAttr(''), []);
  assert.deepEqual(core.parseTagsAttr(undefined), []);
});

test('commentCharCount: counts code points (CJK / emoji = 1), null-safe', () => {
  assert.equal(core.commentCharCount(''), 0);
  assert.equal(core.commentCharCount(null), 0);
  assert.equal(core.commentCharCount(undefined), 0);
  assert.equal(core.commentCharCount('hello'), 5);
  assert.equal(core.commentCharCount('你好世界'), 4);
  assert.equal(core.commentCharCount('好🙂a'), 3);
  assert.equal(core.commentCharCount('𠮷'), 1);
  assert.equal(core.commentCharCount('x'.repeat(500)), 500);
});
