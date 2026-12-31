// AGENTS.md 5절의 불변식. spec과 테스트는 여기의 이름으로 요구사항을 부른다.
package BlogRequirements {
  package ApiContract {
    requirement def StableReadContract {
      doc /* AGENTS 5.1. /v1은 깨지 않는다. 필드 추가만 하고 이름 변경, 삭제, 의미 변경은 /v2로 한다. 계약을 바꾸면 openapi.yaml, server, adapter를 같은 PR에서 바꾼다. */
    }
    requirement def PublicReadOnly {
      doc /* AGENTS 5.1. 공개 경로는 인증 없는 읽기 전용이다. web에는 로그인과 편집이 없고 쓰기는 /admin/v1에만 있다. */
    }
    requirement def BearerAdminAuth {
      doc /* AGENTS 5.1. 관리 API는 Dex 액세스 토큰(Bearer)만 받는다. 쿠키 세션은 쓰지 않는다. */
    }
  }

  package Tenancy {
    requirement def TenantIsolation {
      doc /* AGENTS 5.2. 모든 블로그 테이블에 blog_id가 있고 모든 쿼리가 그것으로 거른다. 다른 블로그의 것을 참조할 수 없고, 권한은 memberships로만 판단한다. */
    }
  }

  package ReadPath {
    requirement def RenderOnWrite {
      doc /* AGENTS 5.3. 렌더링, 하이라이트, 목차, 읽는 시간, 검색 색인, 이미지 변형은 저장이나 업로드 때 한다. */
    }
    requirement def NoExternalCallsOnRead {
      doc /* AGENTS 5.3. 공개 요청은 LLM, Cloudflare API, Directus 같은 외부 서비스를 부르지 않는다. 글과 목록 페이지는 미리 만들어 두어 blogd도 부르지 않는다. */
    }
    requirement def BoundedReadQueries {
      doc /* AGENTS 5.3. 공개 엔드포인트 하나는 결과 수와 상관없이 고정된 적은 수의 쿼리로 끝난다. */
    }
  }

  package WritePath {
    requirement def AtomicOutbox {
      doc /* AGENTS 5.4. 글과 미디어를 바꾸는 모든 경로는 같은 트랜잭션에서 outbox에 이벤트를 남긴다. */
    }
    requirement def IdempotentJobs {
      doc /* AGENTS 5.4. 후속 작업은 작업자만 하고, 여러 번 실행돼도 결과가 같다. */
    }
  }

  package Content {
    requirement def DesignNeutralHtml {
      doc /* AGENTS 5.5. 본문은 정해진 훅만 있는 의미 HTML이다. 인라인 스타일과 디자인 시스템 클래스가 없다. 훅을 바꾸면 공개 문서와 골든 테스트도 같이 바꾼다. */
    }
  }

  package Seo {
    requirement def HtmlFirst {
      doc /* AGENTS 5.6. 공개 페이지의 첫 응답 HTML에 본문, 제목, 메타, JSON-LD가 다 있다. 예외는 noindex인 검색 결과 화면 하나다. */
    }
    requirement def StablePostUrl {
      doc /* AGENTS 5.6. 글 URL은 /posts/{number}-{slug}. 바뀌면 301, 발행했다가 지운 글은 410이다. */
    }
    requirement def IndexingPolicy {
      doc /* AGENTS 5.6. 페이지마다 canonical, OG, JSON-LD, sitemap 포함, noindex를 정한다. 검색 결과와 스테이징은 noindex다. */
    }
  }
}
