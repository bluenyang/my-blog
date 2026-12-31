// 전체 구성도. 고친 뒤 `node docs/diagrams/architecture.mjs`로 SVG 두 개를 다시 만든다.
// 색은 bluenyang 토큰(Paper, Night)이고, 강조색은 가운데 blogd 하나에만 쓴다.
import { writeFileSync } from 'node:fs';

const themes = {
  light: {
    paper: '#fbf9f5',
    surface: '#fffefe',
    ink: '#161b24',
    muted: '#5f636c',
    line: '#838078',
    rule: '#dfdcd5',
    well: '#f3f1eb',
    accent: '#2763ae',
    accentSoft: '#e2eeff',
  },
  dark: {
    paper: '#0f1114',
    surface: '#1f2227',
    ink: '#eeebe5',
    muted: '#a7a49e',
    line: '#8a8f98',
    rule: '#2f333a',
    well: '#171a1e',
    accent: '#87b7f7',
    accentSoft: '#1d2f47',
  },
};

// GitHub은 SVG 안에서 웹 폰트를 받지 않으므로 시스템 글꼴만 쓴다
const sans =
  "Pretendard, 'Noto Sans KR', 'Apple SD Gothic Neo', 'Malgun Gothic', system-ui, sans-serif";

const zones = [
  { x: 240, y: 48, w: 248, h: 136, label: 'Cloudflare' },
  { x: 240, y: 224, w: 712, h: 352, label: '홈랩' },
];

const nodes = [
  { x: 24, y: 96, w: 152, h: 64, name: '독자', sub: '브라우저, 검색엔진, AI', open: true },
  { x: 256, y: 96, w: 216, h: 64, name: 'web', sub: '미리 만든 페이지' },
  { x: 776, y: 96, w: 160, h: 64, name: 'LLM', sub: '요약 생성', open: true },
  { x: 256, y: 272, w: 216, h: 64, name: '사이트 빌더', sub: 'Astro로 페이지 만들기' },
  { x: 536, y: 272, w: 152, h: 144, name: 'blogd', sub: '글 저장, API, 작업자', focal: true },
  { x: 776, y: 272, w: 160, h: 64, name: 'PostgreSQL', sub: '글, 할 일 목록', store: true },
  { x: 24, y: 376, w: 152, h: 80, name: 'dashboard', sub: '글 쓰는 화면', open: true },
  { x: 776, y: 392, w: 160, h: 64, name: 'MinIO', sub: '이미지', store: true },
  { x: 256, y: 488, w: 216, h: 64, name: 'Dex', sub: '로그인' },
];

const arrows = [
  { d: 'M176,128 H254', label: '페이지', lx: 208, ly: 112 },
  { d: 'M364,272 V162', label: '배포', lx: 392, ly: 206 },
  { d: 'M536,292 H474', label: '빌드 요청', lx: 505, ly: 278 },
  { d: 'M472,320 H534', label: '글 읽기', lx: 504, ly: 337 },
  { d: 'M472,128 H568 Q576,128 576,136 V270', label: '검색', lx: 604, ly: 206, dashed: true },
  { d: 'M648,272 V136 Q648,128 656,128 H774', label: '요약 요청', lx: 712, ly: 112 },
  { d: 'M688,304 H774' },
  { d: 'M688,380 H724 Q732,380 732,388 V400 Q732,408 740,408 H774' },
  { d: 'M176,396 H534', label: '글 저장', lx: 208, ly: 380 },
  { d: 'M176,436 H774', label: '이미지 올리기', lx: 612, ly: 453 },
  { d: 'M100,456 V512 Q100,520 108,520 H254', label: '로그인', lx: 178, ly: 504 },
];

const text = (x, y, size, fill, value, extra = '') =>
  `<text x="${x}" y="${y}" font-size="${size}" fill="${fill}" ${extra}>${value}</text>`;

// 한글은 글자 크기만큼, 나머지는 0.6배로 어림한다
const width = (value, size) =>
  [...value].reduce((sum, c) => sum + (c.charCodeAt(0) > 0x2e7f ? 1 : 0.6), 0) * size;

function render(id, t) {
  const zone = (z) =>
    `<rect x="${z.x}" y="${z.y}" width="${z.w}" height="${z.h}" rx="8" fill="${t.well}" stroke="${t.rule}"/>` +
    text(z.x + 16, z.y + 26, 13, t.muted, z.label, 'font-weight="600"');

  const arrow = (a) =>
    `<path d="${a.d}" fill="none" stroke="${t.line}" stroke-width="1.4"${a.dashed ? ' stroke-dasharray="5,4"' : ''} marker-end="url(#${id}-arrow)"/>`;

  const label = (a) => {
    if (!a.label) return '';
    const w = Math.ceil(width(a.label, 12)) + 4;
    // 구역 안의 라벨은 구역 바탕색으로 가린다
    const inside = zones.some(
      (z) => a.lx > z.x && a.lx < z.x + z.w && a.ly > z.y && a.ly < z.y + z.h,
    );
    return (
      `<rect x="${a.lx - w / 2}" y="${a.ly - 8}" width="${w}" height="16" fill="${inside ? t.well : t.paper}"/>` +
      text(a.lx, a.ly + 4, 12, t.muted, a.label, 'text-anchor="middle"')
    );
  };

  const node = (n) => {
    const cx = n.x + n.w / 2;
    const cy = n.y + n.h / 2;
    const fill = n.focal ? t.accentSoft : t.surface;
    const stroke = n.focal ? t.accent : n.open ? t.rule : t.line;
    return (
      `<rect x="${n.x}" y="${n.y}" width="${n.w}" height="${n.h}" rx="${n.store ? 2 : 8}" fill="${fill}" stroke="${stroke}" stroke-width="${n.focal ? 1.6 : 1}"/>` +
      text(cx, cy - 3, 16, t.ink, n.name, 'text-anchor="middle" font-weight="600"') +
      text(cx, cy + 17, 12, t.muted, n.sub, 'text-anchor="middle"')
    );
  };

  return `<svg xmlns="http://www.w3.org/2000/svg" lang="ko" viewBox="0 0 968 592" width="968" height="592" role="img" aria-labelledby="${id}-title ${id}-desc" font-family="${sans}">
<title id="${id}-title">BlueNyang 블로그 전체 구성</title>
<desc id="${id}-desc">독자는 Cloudflare에 올라간 web의 미리 만든 페이지를 읽는다. 홈랩의 blogd가 글을 저장하면 사이트 빌더가 Astro로 페이지를 만들어 web에 배포한다. 글은 dashboard에서 쓴다.</desc>
<defs><marker id="${id}-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="8" markerHeight="8" orient="auto"><path d="M0,0.8 L7,4 L0,7.2 Z" fill="${t.line}"/></marker></defs>
<rect width="968" height="592" fill="${t.paper}"/>
${zones.map(zone).join('\n')}
${arrows.map(arrow).join('\n')}
${arrows.map(label).filter(Boolean).join('\n')}
${nodes.map(node).join('\n')}
</svg>
`;
}

for (const [name, theme] of Object.entries(themes)) {
  writeFileSync(
    new URL(`architecture-${name}.svg`, import.meta.url),
    render(`architecture-${name}`, theme),
  );
}
