# 시스템 모델 (SysML v2)

v0.1.0에서 SysML v2 텍스트 표기(`.sysml`)로 시스템을 설계한다. 모델이 코드보다 먼저고, intent와 spec은 모델 요소를 이름으로 참조한다.

## 다룰 것

| 파일(안)             | 내용                                                                                  |
| -------------------- | ------------------------------------------------------------------------------------- |
| `blog-system.sysml`  | 최상위 패키지, 구성 요소(blogd, web, dashboard, Postgres, S3, Dex, Cloudflare)와 연결 |
| `requirements.sysml` | 요구사항: 읽기 전용 공개 사이트, 첫 HTML에 본문, 테넌트 격리, 저장 시 렌더링          |
| `interfaces.sysml`   | 포트와 인터페이스: `/v1`, `/admin/v1`, purge 웹훅, S3, OIDC                           |
| `content.sysml`      | 데이터: Blog, Post, Category, Tag, Series, Media, OutboxEvent                         |
| `use-cases.sysml`    | 시나리오: 글 읽기, 검색, 발행과 후속 작업, Directus 가져오기                          |
| `states.sysml`       | 글 상태(draft, published), outbox 이벤트 상태                                         |

## 도구

- 편집: VS Code의 SysML v2 확장(예: Sensmetry SysIDE). 텍스트 파일이라 Git으로 리뷰한다.
- 검증과 그림: OMG SysML v2 Pilot Implementation(Jupyter 커널)으로 파싱하고 다이어그램을 만든다.
- 도구는 v0.1.0 intent에서 확정한다.
