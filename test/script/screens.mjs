// 화면 명세(docs/design/screens)가 쓰는 데이터가 모델의 공개 항목에 있는지 확인한다.
//   node test/script/screens.mjs [명세 폴더]
import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';

const root = path.resolve(import.meta.dirname, '../..');
const specs = path.resolve(process.argv[2] ?? path.join(root, 'docs/design/screens'));

/** item def의 이름 → { parent, fields: 필드 이름 → 타입 } */
function readItems(file) {
  const items = new Map();
  let current;
  for (const line of readFileSync(file, 'utf8').split('\n')) {
    const definition = line.match(/^ {2}(?:abstract )?item def (\w+)(?: :> (\w+))?/);
    if (definition) {
      current = { parent: definition[2], fields: new Map() };
      items.set(definition[1], current);
    } else if (/^ {2}\S/.test(line)) {
      current = undefined;
    }
    const field = line.match(/^ {4}(?:ref )?(?:attribute|item) (\w+) : (\w+)/);
    if (field) current?.fields.set(field[1], field[2]);
  }
  return items;
}

const items = new Map([
  ...readItems(path.join(root, 'docs/model/content.sysml')),
  ...readItems(path.join(root, 'docs/model/interfaces.sysml')),
]);
/** 상속받은 것까지 포함한 필드 */
function fieldsOf(name) {
  const item = items.get(name);
  if (!item) return new Map();
  return new Map([...fieldsOf(item.parent), ...item.fields]);
}

// 화면이 써도 되는 것: 빌드할 때 받는 SiteSnapshot에서 따라갈 수 있는 항목과, 빌드가 만드는 검색 파일
const reachable = new Set();
function visit(name) {
  if (!items.has(name) || reachable.has(name)) return;
  reachable.add(name);
  visit(items.get(name).parent);
  for (const type of fieldsOf(name).values()) visit(type);
}
visit('SiteSnapshot');
visit('SearchEntry');

const problems = [];
let count = 0;
for (const file of readdirSync(specs).filter((name) => name.endsWith('.md'))) {
  const text = readFileSync(path.join(specs, file), 'utf8');
  for (const [, name, field, rest] of text.matchAll(/`([A-Z]\w+)\.([a-z]\w*)([.\w]*)`/g)) {
    count += 1;
    if (!reachable.has(name)) problems.push(`${file}: ${name} is not in SiteSnapshot`);
    else if (!fieldsOf(name).has(field))
      problems.push(`${file}: ${name}.${field} is not in the model`);
    else if (rest) problems.push(`${file}: write one level only: ${name}.${field}${rest}`);
  }
}
if (count === 0) problems.push(`no data names found in ${specs}`);

for (const problem of problems) console.error(problem);
console.warn(`screen data: ${count} names, ${problems.length} problems`);
process.exitCode = problems.length > 0 ? 1 : 0;
