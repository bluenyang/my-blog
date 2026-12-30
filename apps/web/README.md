# apps/web

BlueNyang 블로그 화면. Astro SSR(node 어댑터), bluenyang 디자인 시스템. 설계는 [docs/ARCHITECTURE.md](../../docs/ARCHITECTURE.md) 3절, 시안은 [docs/design/](../../docs/design/).

> 코드는 v0.3.0에서 만든다. 지금은 빌드 파일(`Containerfile`)만 있다.

```bash
pnpm --filter ./apps/web dev        # :4321
pnpm --filter ./apps/web check
pnpm --filter ./apps/web build
```
