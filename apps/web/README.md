# apps/web

BlueNyang 블로그 화면. Astro로 페이지를 미리 만들어 Cloudflare Workers에 올린다, bluenyang 디자인 시스템. 설계는 [docs/ARCHITECTURE.md](../../docs/ARCHITECTURE.md) 3절, 시안은 [docs/design/](../../docs/design/).

> 코드는 v0.3.0에서 만든다. 지금 있는 `Containerfile`은 이전 설계(SSR 컨테이너)라 그때 고친다.

```bash
pnpm --filter ./apps/web dev        # :4321
pnpm --filter ./apps/web check
pnpm --filter ./apps/web build
```
