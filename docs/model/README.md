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

OMG SysML v2 Pilot Implementation(2026-10)을 컨테이너로 묶어 쓴다. Docker만 있으면 된다. 처음 한 번은 이미지를 만드느라 몇 분 걸린다.

```bash
script/model.sh check            # 오류를 파일:줄:칸으로 보여 주고 실패한다
script/model.sh render           # diagrams/*.svg를 다시 만든다
script/model.sh render --check   # 커밋된 그림이 최신인지 확인한다 (CI)
```

| 파일        | 무엇                                                 |
| ----------- | ---------------------------------------------------- |
| `order.txt` | 읽는 순서. 폴더의 `.sysml`이 모두 있어야 한다        |
| `views.txt` | 그릴 그림. `<파일 이름> <보기 종류> <요소>`          |
| `diagrams/` | 만들어진 그림. 직접 고치지 않고 모델과 함께 커밋한다 |

- 뒤의 파일은 앞의 파일만 참조할 수 있다.
- 패키지 이름은 `Blog`로 시작한다. `Requirements`처럼 표준 라이브러리와 겹치면 참조가 깨진다.
- 편집은 아무 편집기로나 한다. VS Code에는 SysML v2 확장이 있다.
