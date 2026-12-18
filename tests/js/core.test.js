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
