// 주요 흐름과 상태. 어느 요소가 각 단계를 맡는지는 allocate로 잇는다.
package BlogBehavior {
  private import ScalarValues::*;
  private import BlogContent::*;
  private import BlogInterfaces::*;
  private import BlogSystem::*;

  // --- 읽기: 캐시가 비어 있을 때 ---
  action def ReadPost {
    in item request : PageRequest;
    out item page : Page;

    action requestContent;
    action findPost;
    action respond {
      doc /* ok는 화면을 그리고, moved는 301과 Location, gone은 410, notFound는 404로 답한다. */
    }

    first start then requestContent;
    first requestContent then findPost;
    first findPost then respond;
    first respond then done;
  }

  // --- 검색 팔레트: 브라우저는 web의 엔드포인트만 부른다 ---
  action def SearchPosts {
    in attribute query : String;
    out item response : PostListResponse;

    action proxyQuery;
    action searchIndex;
    action returnHits;

    first start then proxyQuery;
    first proxyQuery then searchIndex;
    first searchIndex then returnHits;
    first returnHits then done;
  }

  // --- 저장: 응답은 후속 작업을 기다리지 않는다 ---
  action def SavePost {
    in item request : AdminRequest;
    out item response : AdminResponse;

    action verifyToken;
    action checkMembership;
    action renderContent;
    action commitPostAndEvents {
      doc /* 글, 수정 이력, 필요한 리다이렉트, outbox 이벤트를 한 트랜잭션에 쓴다. */
    }

    first start then verifyToken;
    first verifyToken then checkMembership;
    first checkMembership then renderContent;
    first renderContent then commitPostAndEvents;
    first commitPostAndEvents then done;
  }

  // --- 후속 작업 하나 ---
  action def RunJob {
    in item job : OutboxEvent;

    action claimEvent {
      doc /* FOR UPDATE SKIP LOCKED. 작업자가 여럿이어도 한 번에 하나만 잡는다. */
    }
    action callExternal;
    action recordOutcome {
      doc /* 끝나면 doneAt, 실패하면 attempts를 늘리고 runAfter를 미룬다. 요약이나 변형본으로 콘텐츠를 바꿨으면 그 이벤트도 함께 남긴다. */
    }

    first start then claimEvent;
    first claimEvent then callExternal;
    first callExternal then recordOutcome;
    first recordOutcome then done;
  }

  // --- 한 번 옮기기. 다시 돌려도 결과가 같다 ---
  action def ImportBlog {
    in attribute blogSlug : Slug;

    action readLegacy;
    action copyFiles;
    action renderImported;
    action upsertContentAndEvents {
      doc /* 콘텐츠, LegacyId, outbox 이벤트를 한 트랜잭션에 쓴다. 이미 가져온 것은 LegacyId로 찾아 고친다. */
    }
    action compareCounts;

    first start then readLegacy;
    first readLegacy then copyFiles;
    first copyFiles then renderImported;
    first renderImported then upsertContentAndEvents;
    first upsertContentAndEvents then compareCounts;
    first compareCounts then done;
  }

  // --- 누가 하는가 ---
  action readPost : ReadPost;
  action searchPosts : SearchPosts;
  action savePost : SavePost;
  action runJob : RunJob;
  action importBlog : ImportBlog;

  allocate readPost.requestContent to blogPlatform.web;
  allocate readPost.findPost to blogPlatform.blogd.publicApi;
  allocate readPost.respond to blogPlatform.web;
  allocate searchPosts.proxyQuery to blogPlatform.web;
  allocate searchPosts.searchIndex to blogPlatform.blogd.publicApi;
  allocate searchPosts.returnHits to blogPlatform.web;
  allocate savePost.verifyToken to blogPlatform.blogd.managementApi;
  allocate savePost.checkMembership to blogPlatform.blogd.managementApi;
  allocate savePost.renderContent to blogPlatform.blogd.renderer;
  allocate savePost.commitPostAndEvents to blogPlatform.blogd.managementApi;
  allocate runJob to blogPlatform.blogd.worker;
  allocate importBlog.readLegacy to blogPlatform.blogd.importer;
  allocate importBlog.copyFiles to blogPlatform.blogd.importer;
  allocate importBlog.renderImported to blogPlatform.blogd.renderer;
  allocate importBlog.upsertContentAndEvents to blogPlatform.blogd.importer;
  allocate importBlog.compareCounts to blogPlatform.blogd.importer;

  // --- 상태 ---
  attribute def Publish;
  attribute def Delete;
  attribute def Claim;
  attribute def Succeed;
  attribute def Fail;

  state def PostLifecycle {
    entry; then draft;

    state draft {
      doc /* 공개 URL이 없다. 읽기 API는 404. */
    }
    state published {
      doc /* 읽기 API는 200. slug가 바뀌면 예전 URL은 301. */
    }
    state deleted {
      doc /* 행은 남는다. 발행한 적이 있으면 410, 없으면 404. */
    }

    transition publish first draft accept Publish then published;
    transition deleteDraft first draft accept Delete then deleted;
    transition deletePublished first published accept Delete then deleted;
  }

  state def JobLifecycle {
    entry; then pending;

    state pending;
    state running;
    state finished;

    transition claim first pending accept Claim then running;
    transition succeed first running accept Succeed then finished;
    transition retry first running accept Fail then pending;
  }
}
