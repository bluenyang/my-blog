// 가져온 글의 HTML을 지금 사이트의 글과 비교한다. 다른 곳이 있으면 1, 입력이 잘못됐으면 2로 끝난다.
//   node script/compare-render.mjs https://blog.example.com < posts.ndjson
//
// posts.ndjson은 한 줄에 글 하나다: {"number", "slug", "publishedAt", "html"}
//   psql "$BLOGD_DATABASE_URL" -tAc "SELECT json_build_object('number', p.number, 'slug', p.slug,
//     'publishedAt', p.published_at, 'html', p.content_html) FROM posts p JOIN blogs b ON b.id = p.blog_id
//     WHERE b.slug = 'example' AND p.status = 'published' AND p.visibility = 'public' ORDER BY p.number" > posts.ndjson
//
// 제목의 id는 사이트와 만드는 규칙이 달라 수만 세고 다른 곳으로 치지 않는다.
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const CONCURRENCY = 4;
const VOID = new Set(['area', 'br', 'col', 'hr', 'img', 'input', 'link', 'meta', 'source', 'wbr']);
const CALLOUTS = new Set(['note', 'tip', 'important', 'warning', 'caution']);
const ENTITIES = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", nbsp: '\u00a0' };

const decode = (text) =>
  text.replace(/&(?:#x([\da-f]+)|#(\d+)|(\w+));/gi, (all, hex, dec, name) => {
    if (hex) return String.fromCodePoint(Number.parseInt(hex, 16));
    if (dec) return String.fromCodePoint(Number(dec));
    return ENTITIES[name] ?? all;
  });

/** 두 쪽 모두 렌더러가 만든 올바른 HTML이라 태그의 짝만 맞추면 된다. */
export function parse(html) {
  const root = { tag: '#root', attrs: {}, children: [] };
  const stack = [root];
  const token =
    /<!--[\s\S]*?-->|<(\/?)([a-z][\w-]*)((?:\s+[^\s=>/]+(?:="[^"]*")?)*)\s*(\/?)>|([^<]+|<)/gi;
  for (const [, close, name, attributes, selfClose, text] of html.matchAll(token)) {
    const parent = stack.at(-1);
    if (text !== undefined) {
      parent.children.push(decode(text));
    } else if (name && close) {
      const open = stack.findLastIndex((node) => node.tag === name.toLowerCase());
      if (open > 0) stack.length = open;
    } else if (name) {
      const attrs = {};
      for (const [, key, value] of attributes.matchAll(/([^\s=]+)(?:="([^"]*)")?/g)) {
        attrs[key] = decode(value ?? '');
      }
      const node = { tag: name.toLowerCase(), attrs, children: [] };
      parent.children.push(node);
      if (!selfClose && !VOID.has(node.tag)) stack.push(node);
    }
  }
  return root;
}

const isNode = (child) => typeof child !== 'string';
const elements = (node) => node.children.filter(isNode);
const text = (node) => node.children.map((c) => (isNode(c) ? text(c) : c)).join('');
const squash = (value) => value.replace(/\s+/g, '');

/** 본문에서 비교할 것을 뽑는다. 지금 사이트가 덧붙이는 것(아이콘, 복사 버튼, 이미지 설명)은 뺀다. */
export function outline(body) {
  const out = { headings: [], code: [], tables: [], images: [], links: [], callouts: [], text: '' };
  const visit = (node) => {
    for (const child of node.children) {
      if (!isNode(child)) {
        out.text += child;
        continue;
      }
      const { tag, attrs } = child;
      if (tag === 'svg' || tag === 'button' || tag === 'figcaption') continue;
      const inner = elements(child);
      // 지금 사이트의 콜아웃 머리: 아이콘과 이름
      const label = text(child).trim().toLowerCase();
      if (tag === 'div' && inner.length === 2 && inner[0].tag === 'svg' && CALLOUTS.has(label)) {
        out.callouts.push(label);
        continue;
      }
      if (attrs['data-callout'] !== undefined) out.callouts.push(attrs['data-callout']);
      // 지금 사이트의 코드 블록: 언어 이름(없으면 text)이 든 머리와 pre
      if (tag === 'div' && inner.length === 2 && inner[1].tag === 'pre') {
        const lang = text(inner[0]).trim();
        out.code.push({ lang, text: text(inner[1]).trimEnd() });
        continue;
      }
      if (tag === 'pre') {
        out.code.push({ lang: attrs['data-lang'] ?? 'text', text: text(child).trimEnd() });
        continue;
      }
      if (/^h[1-6]$/.test(tag)) {
        const title = {
          ...child,
          children: child.children.filter((c) => !isNode(c) || c.tag !== 'button'),
        };
        const withoutButton = (n) =>
          n.children
            .map((c) => (!isNode(c) ? c : c.tag === 'button' ? '' : withoutButton(c)))
            .join('');
        out.headings.push({ level: tag, id: attrs.id ?? '', text: squash(withoutButton(title)) });
      }
      if (tag === 'table') out.tables.push(squash(text(child)));
      if (tag === 'img')
        out.images.push(attrs.alt === '게시글 이미지' ? '' : squash(attrs.alt ?? ''));
      if (tag === 'a') out.links.push(attrs.href ?? '');
      visit(child);
    }
  };
  visit(body);
  out.text = squash(out.text);
  return out;
}

/** 글 페이지에서 본문만 고른다. 본문은 목차와 시리즈 상자 뒤, main의 마지막에 있다. */
export function liveBody(html) {
  const start = html.search(/<main class="w-full min-w-0/);
  const end = html.indexOf('</main>', start);
  if (start < 0 || end < 0) throw new Error('글 본문을 찾지 못했다');
  return elements(elements(parse(html.slice(start, end)))[0]).at(-1);
}

const longDate = new Intl.DateTimeFormat('en-GB', {
  year: 'numeric',
  month: 'long',
  day: 'numeric',
  weekday: 'long',
  timeZone: 'Asia/Seoul',
});
const words = (value) => value.replaceAll(',', '').split(/\s+/).filter(Boolean).join(' ');

function firstDifference(a, b) {
  let at = 0;
  while (at < a.length && a[at] === b[at]) at++;
  const around = (value) => JSON.stringify(value.slice(Math.max(0, at - 15), at + 25));
  return `사이트 ${around(a)} / 우리 ${around(b)}`;
}

const show = (value) => JSON.stringify(value.length > 80 ? `${value.slice(0, 80)}…` : value);

/** 글자가 다른 곳을 모두 찾는다. 다른 뒤로 10자가 다시 같아지는 가장 가까운 자리에서 이어 비교한다. */
function textDifferences(a, b) {
  const found = [];
  let [i, j] = [0, 0];
  const resume = () => {
    for (let skip = 1; skip < 2000; skip++) {
      for (let x = 0; x <= skip; x++) {
        const next = a.slice(i + x, i + x + 10);
        if (next === b.slice(j + skip - x, j + skip - x + 10)) return [x, skip - x];
      }
    }
    return [a.length - i, b.length - j];
  };
  while (i < a.length || j < b.length) {
    if (a[i] === b[j]) {
      i++;
      j++;
      continue;
    }
    const [x, y] = resume();
    const before = a.slice(Math.max(0, i - 12), i);
    found.push(
      `…${before} 뒤: 사이트 ${show(a.slice(i, i + x))} / 우리 ${show(b.slice(j, j + y))}`,
    );
    i += x;
    j += y;
  }
  return found;
}

const plain = (value) => value.replaceAll('**', '');
const countStars = (value) => value.split('**').length - 1;

/** 다른 곳을 { kind, detail }로 준다. */
export function compare(live, ours) {
  const differences = [];
  const add = (kind, detail) => differences.push({ kind, detail });
  const lists = {
    제목: (o) => o.headings.map((h) => `${h.level} ${h.text}`),
    '코드 언어': (o) => o.code.map((c) => c.lang.toLowerCase()),
    '코드 내용': (o) => o.code.map((c) => c.text),
    표: (o) => o.tables,
    이미지: (o) => o.images,
    링크: (o) => o.links,
    콜아웃: (o) => o.callouts,
  };
  for (const [kind, pick] of Object.entries(lists)) {
    const [a, b] = [pick(live), pick(ours)];
    if (a.length !== b.length) {
      add(`${kind} 수`, `사이트 ${a.length}개, 우리 ${b.length}개`);
      continue;
    }
    a.forEach((value, i) => {
      if (value !== b[i]) add(kind, `${i + 1}번째: ${firstDifference(value, b[i])}`);
    });
  }
  if (live.text !== ours.text) {
    if (plain(live.text) === plain(ours.text)) {
      add(
        '강조',
        `글자로 남은 **: 사이트 ${countStars(live.text)}개, 우리 ${countStars(ours.text)}개`,
      );
    } else {
      for (const detail of textDifferences(plain(live.text), plain(ours.text))) add('글자', detail);
    }
  }
  return differences;
}

async function get(url) {
  for (let attempt = 1; ; attempt++) {
    try {
      const response = await fetch(url, { signal: AbortSignal.timeout(30_000) });
      if (!response.ok) throw new Error(`${response.status} ${url}`);
      return await response.text();
    } catch (error) {
      if (attempt === 3) throw error;
      await new Promise((resolve) => {
        setTimeout(resolve, attempt * 1000);
      });
    }
  }
}

/** 비교하지 않은 글이 있는데 같다고 끝나지 않게, 비었거나 번호가 겹치는 입력은 거절한다. */
export function readPosts(input) {
  const posts = input
    .split('\n')
    .filter((line) => line.trim())
    .map((line) => JSON.parse(line));
  if (posts.length === 0) throw new Error('입력에 글이 없다');
  const seen = new Set();
  for (const { number } of posts) {
    if (seen.has(number))
      throw new Error(`${number}번 글이 두 번 나온다. 블로그 하나만 골랐는지 본다`);
    seen.add(number);
  }
  return posts;
}

async function main() {
  const site = process.argv[2]?.replace(/\/+$/, '');
  if (!site) {
    console.error('usage: node script/compare-render.mjs <사이트 주소> < posts.ndjson');
    return 2;
  }
  let posts;
  try {
    posts = readPosts(readFileSync(0, 'utf8'));
  } catch (error) {
    console.error(error.message);
    return 2;
  }
  const results = new Map();
  const queue = [...posts];
  const worker = async () => {
    for (let post = queue.shift(); post; post = queue.shift()) {
      const page = await get(`${site}/posts/${post.number}-${encodeURIComponent(post.slug)}`);
      const [live, ours] = [outline(liveBody(page)), outline(parse(post.html))];
      const differences = compare(live, ours);
      const shown = words(
        decode(page.match(/<time datetime="[^"]*"[^>]*>([^<]*)<\/time>/)?.[1] ?? ''),
      );
      const date = words(longDate.format(new Date(post.publishedAt)));
      if (shown !== date)
        differences.unshift({ kind: '날짜', detail: `사이트 ${shown} / 우리 ${date}` });
      const ids = ours.headings.filter((h, i) => h.id !== live.headings[i]?.id).length;
      results.set(post.number, { live, ours, differences, ids });
    }
  };
  await Promise.all(Array.from({ length: CONCURRENCY }, worker));

  const totals = (side) =>
    ['headings', 'code', 'tables', 'images', 'links', 'callouts'].map((key) =>
      [...results.values()].reduce((sum, result) => sum + result[side][key].length, 0),
    );
  const lines = [`글 ${posts.length}편`, '제목, 코드, 표, 이미지, 링크, 콜아웃'];
  lines.push(`  사이트 ${totals('live').join(', ')}`, `  우리   ${totals('ours').join(', ')}`);
  let different = 0;
  let ids = 0;
  for (const post of posts) {
    const result = results.get(post.number);
    ids += result.ids;
    if (result.differences.length === 0) continue;
    different++;
    lines.push(`\n${post.number}번`, ...result.differences.map((d) => `  ${d.kind}: ${d.detail}`));
  }
  lines.push(
    '',
    `다른 글 ${different}편, 제목 id가 다른 곳 ${ids}개 (전체 ${totals('ours')[0]}개)`,
  );
  process.stdout.write(`${lines.join('\n')}\n`);
  return different > 0 ? 1 : 0;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  process.exitCode = await main();
}
