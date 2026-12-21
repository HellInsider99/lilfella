import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { findStory, parseFacebookUrl, toPost } from '../src/extractors/facebook-parse.js';

// Fixtures are real public posts, trimmed to the fields the parser reads, with
// their signed link parameters replaced by "sig=test". Each is a list of the
// documents a page loads, including a decoy post the parser must skip.
function documents(name: string): unknown[] {
  return JSON.parse(readFileSync(new URL(`../../test/fixtures/${name}.json`, import.meta.url), 'utf8'));
}

function parse(name: string) {
  const story = findStory(documents(name));
  assert.ok(story, `no story found in ${name}`);
  return toPost(story);
}

test('parseFacebookUrl accepts post, video, reel and share links', () => {
  for (const [input, want] of [
    ['https://www.facebook.com/share/p/19RfrHAvRJ/', 'https://www.facebook.com/share/p/19RfrHAvRJ/'],
    ['https://www.facebook.com/share/r/1FWuxMpCu9/', 'https://www.facebook.com/share/r/1FWuxMpCu9/'],
    ['https://www.facebook.com/share/1MXJReXCCd/', 'https://www.facebook.com/share/1MXJReXCCd/'],
    ['https://m.facebook.com/reel/2696050807513524', 'https://www.facebook.com/reel/2696050807513524'],
    ['https://facebook.com/NASA/posts/pfbid029kdEoy?__cft__=x#top', 'https://www.facebook.com/NASA/posts/pfbid029kdEoy?__cft__=x'],
    ['https://www.facebook.com/NASA/videos/whats-up/1196498732708107/', 'https://www.facebook.com/NASA/videos/whats-up/1196498732708107/'],
    ['https://www.facebook.com/watch/?v=1196498732708107', 'https://www.facebook.com/watch/?v=1196498732708107'],
    ['https://www.facebook.com/story.php?story_fbid=1&id=2', 'https://www.facebook.com/story.php?story_fbid=1&id=2'],
    ['https://www.facebook.com/photo/?fbid=1726643318831037&set=a.4', 'https://www.facebook.com/photo/?fbid=1726643318831037&set=a.4'],
    ['https://www.facebook.com/groups/123/posts/456/', 'https://www.facebook.com/groups/123/posts/456/'],
    ['https://fb.watch/abc_DEF1/', 'https://fb.watch/abc_DEF1/'],
  ]) {
    assert.equal(parseFacebookUrl(input), want, input);
  }
});

test('parseFacebookUrl rejects other links', () => {
  for (const input of [
    'https://www.facebook.com/NASA',
    'https://www.facebook.com/login/',
    'https://facebook.com.evil.com/share/p/19RfrHAvRJ/',
    'https://user@www.facebook.com/share/p/19RfrHAvRJ/',
    'https://www.facebook.com:8443/reel/1',
    'https://fb.watch/a/b',
    'javascript:alert(1)',
  ]) {
    assert.equal(parseFacebookUrl(input), null, input);
  }
});

test('post with several photos keeps them all, in order, and skips the decoy', () => {
  const post = parse('facebook-post-photos');
  assert.equal(post.author, 'МХП-Урожайна країна');
  assert.match(post.text, /^🚌 Роменська громада/);
  assert.equal(post.items.length, 5);
  assert.ok(post.items.every((item) => item.type === 'photo' && /fbcdn\.net/.test(item.url) && !item.url.includes('decoy')));
});

test('post with one photo', () => {
  const post = parse('facebook-post-photo');
  assert.match(post.text, /^Як Харків може собі дозволити/);
  assert.equal(post.items.length, 1);
  assert.equal(post.items[0].type, 'photo');
});

test('text-only post has text and no media', () => {
  const post = parse('facebook-post-text');
  assert.match(post.text, /^Як Tabletki\.ua роблять ліки дорожчими/);
  assert.deepEqual(post.items, []);
});

test('reel gives its HD video, not the suggested reels', () => {
  const post = parse('facebook-reel');
  assert.match(post.text, /^Укрпошта взяли приклад/);
  assert.equal(post.items.length, 1);
  assert.equal(post.items[0].type, 'video');
  assert.match(post.items[0].url, /\/m366\//); // m366 is the HD file, m412 the SD one
});

test('video page takes the text whose id matches the video', () => {
  const post = parse('facebook-video');
  assert.match(post.text, /^As December arrives/);
  assert.equal(post.items.length, 1);
  assert.equal(post.items[0].type, 'video');
});

test('photo page takes the photo of the page URL, not the prefetched next one', () => {
  const story = findStory(documents('facebook-photo-page'), '1726643318831037');
  assert.ok(story);
  const post = toPost(story);
  assert.match(post.text, /^The longest night for some/);
  assert.equal(post.items.length, 1);
  assert.equal(post.items[0].type, 'photo');
  assert.equal(findStory(documents('facebook-photo-page'), '404'), null);
});

test('findStory returns null when the page has no post', () => {
  assert.equal(findStory([{ data: { viewer: {} } }]), null);
});
