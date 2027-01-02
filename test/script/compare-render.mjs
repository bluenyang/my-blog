// script/compare-render.mjs가 지금 사이트의 장식은 무시하고 본문이 다른 곳은 찾는지 확인한다.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

import { compare, liveBody, outline, parse, readPosts } from '../../script/compare-render.mjs';

// 지금 사이트처럼 아이콘, 복사 버튼, 이미지 설명, 코드와 콜아웃의 머리가 붙어 있다
const page = (body) => `<main class="x">다른 main</main>
<main class="w-full min-w-0 flex-1"><div><details><h2>목차</h2></details></div><!----><div>${body}</div></main>`;
const live = (body) => outline(liveBody(page(body)));
const ours = (body) => outline(parse(body));
const kinds = (a, b) => compare(live(a), ours(b)).map((difference) => difference.kind);

const liveBase = `<h2 id="_1"><span><!--[-->첫 걸음<!--]--><button><svg></svg></button></span></h2>
<div><div><svg></svg><span>Note</span></div>참고 &amp; 주의</div>
<figure><div><img src="https://directus.example.com/a" alt="넓은  그림"></div><figcaption>넓은  그림</figcaption></figure>
<div><div><div><svg></svg><span>go</span></div><button></button></div><pre><code><span>a &lt; b</span>
</code></pre></div>`;
const oursBase = `<h2 id="첫-걸음">첫 걸음</h2>
<aside data-callout="note"><p>참고 &amp; 주의</p></aside>
<img src="https://media.example.com/a.webp" alt="넓은 그림" width="2" height="1"/>
<pre data-lang="go"><code>a &lt; b
</code></pre>`;

assert.deepEqual(kinds(liveBase, oursBase), []);
assert.equal(ours(oursBase).code[0].text, 'a < b');
assert.deepEqual(kinds(liveBase, oursBase.replace('첫 걸음</h2>', '다른 제목</h2>')), [
  '제목',
  '글자',
]);
assert.deepEqual(kinds(liveBase, oursBase.replace('a &lt; b', 'a')), ['코드 내용']);
assert.deepEqual(kinds(liveBase, oursBase.replace(/<img[^>]*>/, '')), ['이미지 수']);
assert.deepEqual(kinds('<p>**굵게**를</p>', '<p><strong>굵게</strong>를</p>'), ['강조']);

// 잘못된 입력을 "다른 글 0편"으로 끝내지 않는다. 사이트에는 묻지 않고 끝난다
assert.deepEqual(readPosts('{"number":1}\n{"number":2}\n'), [{ number: 1 }, { number: 2 }]);
assert.throws(() => readPosts('{"number":1}\n{"number":2}\n{"number":1}\n'), /1번 글이 두 번/);
const script = fileURLToPath(new URL('../../script/compare-render.mjs', import.meta.url));
for (const input of ['', '\n \n', '{"number":1}\n{"number":1}\n', '{"number":']) {
  const run = spawnSync(process.execPath, [script, 'http://127.0.0.1:1'], {
    input,
    encoding: 'utf8',
  });
  assert.equal(run.status, 2, `${JSON.stringify(input)}: ${run.stderr}`);
  assert.equal(run.stdout, '');
}
