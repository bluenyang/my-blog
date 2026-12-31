// 화면 명세(docs/design/screens)가 쓰는 데이터가 모델의 공개 항목에 있는지 확인한다.
//   node test/script/screens.mjs [명세 폴더]
import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';

const root = path.resolve(import.meta.dirname, '../..');
const specs = path.resolve(process.argv[2] ?? path.join(root, 'docs/design/screens'));

/** item def의 이름 → { parent, fields } */
function readItems(file) {
  const items = new Map();
  let current;
  for (const line of readFileSync(file, 'utf8').split('\n')) {
    const definition = line.match(/^ {2}(?:abstract )?item def (\w+)(?: :> (\w+))?/);
    if (definition) {
      current = { parent: definition[2], fields: new Set() };
      items.set(definition[1], current);
    } else if (/^ {2}\S/.test(line)) {
      current = undefined;
    }
    const field = line.match(/^ {4}(?:ref )?(?:attribute|item) (\w+) :/);
    if (field) current?.fields.add(field[1]);
  }
  return items;
}

const items = new Map([
  ...readItems(path.join(root, 'docs/model/content.sysml')),
  ...readItems(path.join(root, 'docs/model/interfaces.sysml')),
]);
// 화면이 써도 되는 것: SiteSnapshot으로 닿는 항목과 빌드가 만드는 검색 파일.
// 내부 항목(Post, Blog 등)이나 다른 응답(PostListResponse)은 빌드할 때 받지 않는다
const allowed =
  /^(Public\w+|PostSummary|PostDetail|SiteResponse|SiteSnapshot|SearchEntry|TocEntry)$/;

function hasField(name, field) {
  for (let item = items.get(name); item; item = items.get(item.parent)) {
    if (item.fields.has(field)) return true;
  }
  return false;
}

const problems = [];
let count = 0;
for (const file of readdirSync(specs).filter((name) => name.endsWith('.md'))) {
  const text = readFileSync(path.join(specs, file), 'utf8');
  for (const [, name, field] of text.matchAll(/`([A-Z]\w+)\.([a-z]\w+)`/g)) {
    count += 1;
    if (!allowed.test(name)) problems.push(`${file}: ${name} is not public data`);
    else if (!hasField(name, field)) problems.push(`${file}: ${name}.${field} is not in the model`);
  }
}
if (count === 0) problems.push(`no data names found in ${specs}`);

for (const problem of problems) console.error(problem);
console.warn(`screen data: ${count} names, ${problems.length} problems`);
process.exitCode = problems.length > 0 ? 1 : 0;
