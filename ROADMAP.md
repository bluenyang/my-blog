# ROADMAP

버전별 목표와 기능. 세부 계획은 버전을 시작할 때 `.agents/intent/`와 `.agents/spec/`에 적는다.

| 버전   | 목표          | 기능                                                                                                          |
| ------ | ------------- | ------------------------------------------------------------------------------------------------------------- |
| v0.0.1 | 저장소 하네스 | 모노레포 구조, AGENTS.md, 작업 절차(intent/spec/handoff), lefthook, CI, release 워크플로, compose             |
| v0.1.0 | 설계          | SysML v2 시스템 모델(구성, 인터페이스, 데이터, 주요 시나리오), UI 설계(시안 → 화면 명세)                      |
| v0.2.0 | server 읽기   | 스키마, 렌더러, 읽기 API `/v1`, `openapi.yaml`, Directus에서 BlueNyang 블로그 가져오기, 스테이징 배포         |
| v0.3.0 | web           | 시안 기반 전 화면, SEO/AEO 출력(메타, JSON-LD, sitemap, RSS, `.md`, `llms.txt`), 검색                         |
| v0.4.0 | 전환 준비     | 기존 URL 전수 검증, 사이트 빌더와 배포, 성능 측정                                                             |
| v1.0.0 | 운영 전환     | `blog.bluenyang.kr`을 Netlify에서 Cloudflare Workers로                                                        |
| v1.1.0 | server 쓰기   | 관리 API `/admin/v1`, Dex 인증과 권한, 미디어 업로드, outbox 작업자, LLM 요약, slug, 비밀번호 글(`protected`) |
| v1.2.0 | 팀 이전       | adapter 패키지, 팀 블로그 가이드, croffle-dashboard 연결, 나머지 블로그 가져오기, Directus 종료               |
| v1.3.0 | k8s           | 홈랩 정비와 함께 server와 사이트 빌더를 k8s로                                                                 |
