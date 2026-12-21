import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { findPost, parseJSON, parseThreadsUrl, toPost } from '../src/extractors/threads-parse.js';

// Fixtures are real public posts, trimmed to the fields the parser reads, with
// their signed link parameters replaced by "sig=test".
function fixture(name: string): unknown {
  return JSON.parse(readFileSync(new URL(`../../test/fixtures/${name}.json`, import.meta.url), 'utf8'));
}

function parse(name: string, code: string) {
  const raw = findPost(fixture(name), code);
  assert.ok(raw, `post ${code} not found in ${name}`);
  return toPost(raw);
}

test('parseThreadsUrl accepts post links and rebuilds them on threads.com', () => {
  for (const [input, code] of [
    ['https://www.threads.com/@zuck/post/DIE2cjxy0hO', 'DIE2cjxy0hO'],
    ['https://threads.net/@some.user_1/post/Dg0aShEEuzX/?xmt=abc&slof=1', 'Dg0aShEEuzX'],
    ['http://www.threads.net/@nasa/post/DgqUeutEh_9', 'DgqUeutEh_9'],
  ]) {
    const target = parseThreadsUrl(input);
    assert.ok(target, input);
    assert.equal(target.code, code);
    assert.match(target.url, /^https:\/\/www\.threads\.com\/@[\w.]+\/post\/[\w-]+$/);
  }
});

test('parseThreadsUrl rejects other links', () => {
  for (const input of [
    'https://www.threads.com/@zuck',
    'https://evil.com/@zuck/post/DIE2cjxy0hO',
    'https://threads.com.evil.com/@zuck/post/DIE2cjxy0hO',
    'https://user@threads.com/@zuck/post/DIE2cjxy0hO',
    'https://threads.com:8443/@zuck/post/DIE2cjxy0hO',
    'file:///etc/passwd',
    'not a url',
  ]) {
    assert.equal(parseThreadsUrl(input), null, input);
  }
});

test('text post has text and no media', () => {
  assert.deepEqual(parse('text', 'DIE2cjxy0hO'), { author: 'zuck', text: 'New drop: llama.com/4', items: [] });
});

test('photo post gives the largest image, not the feed post next to it', () => {
  const post = parse('photo', 'DgfgliqGxvH');
  assert.equal(post.author, 'zuck');
  assert.equal(post.text, 'Big Muse guy 😂');
  assert.equal(post.items.length, 1);
  assert.equal(post.items[0].type, 'photo');
  assert.match(post.items[0].url, /cdninstagram\.com/);
  // The uncropped 1080x1920 original, which has no resize parameter.
  assert.doesNotMatch(post.items[0].url, /dst-webp_/);
});

test('video post gives the video file, not its preview image', () => {
  const post = parse('video', 'Dg9Uly6jYFM');
  assert.equal(post.items.length, 1);
  assert.equal(post.items[0].type, 'video');
});

test('mixed carousel keeps post order and types', () => {
  const post = parse('carousel-mixed', 'Dg0aShEEuzX');
  assert.deepEqual(post.items.map((item) => item.type), ['photo', 'video', 'video', 'video', 'video']);
  assert.match(post.text, /^Spotlight:/);
});

test('findPost ignores other posts and missing codes', () => {
  assert.equal(findPost(fixture('photo'), 'NOPE'), null);
  assert.equal(findPost(fixture('photo'), 'OTHERPOST01')?.caption?.text, 'not this one');
});

test('parseJSON drops the for (;;); guard', () => {
  assert.deepEqual(parseJSON('for (;;);{"a":1}'), { a: 1 });
});
