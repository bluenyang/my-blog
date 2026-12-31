// 주요 흐름과 상태. 어느 요소가 각 단계를 맡는지는 allocate로 잇는다.
package BlogBehavior {
  private import ScalarValues::*;
  private import BlogContent::*;
  private import BlogInterfaces::*;
  private import BlogSystem::*;

  // --- 읽기: 홈랩을 거치지 않는다 ---
  action def ReadPost {
    in item request : PageRequest;
    out item page : Page;

    action findFile;
    action respond {
      doc /* 파일이 있으면 200. 없으면 번호로 상태표를 보고 slug가 바뀌었으면 301(.md는 .md로), 지운 글은 410, 나머지는 404. */
    }

    first start then findFile;
    first findFile then respond;
    first respond then done;
  }

  // --- 사이트 다시 만들기: siteBuild 작업의 내용 ---
  action def BuildSite {
    in item request : BuildRequest;
    out item result : BuildResult;

    action gatherRequests {
      doc /* 몇 초 안에 온 요청은 하나로 묶는다. 빌드가 도는 중에 온 요청은 다음 빌드로 간다. */
    }
    action fetchContent {
      doc /* SiteSnapshot 하나를 받는다. 그 contentVersion이 이 빌드의 버전이다. */
    }
    action buildPages {
      doc /* 본문은 blogd가 이미 HTML로 만들어 두었으므로 화면에 끼우기만 한다. */
    }
    action deploySite {
      doc /* 전부 성공했을 때만 바꾼다. 실패하면 이전 사이트가 그대로 남는다. 한 번에 하나만 돌아 옛 빌드가 새 빌드를 덮지 않는다. */
    }

    first start then gatherRequests;
    first gatherRequests then fetchContent;
    first fetchContent then buildPages;
    first buildPages then deploySite;
    first deploySite then done;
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
      doc /* 끝나면 doneAt, 실패하면 attempts를 늘리고 runAfter를 미룬다. 요약이나 변형본으로 콘텐츠를 바꿨으면 그 이벤트도, siteBuild로 deployedVersion이 올라갔을 때만 indexNowPing도 함께 남긴다. */
    }

    first start then claimEvent;
    first claimEvent then callExternal;
    first callExternal then recordOutcome;
    first recordOutcome then done;
  }

  // --- 되살릴 기간이 지난 글 지우기: postPurge 작업의 내용 ---
  // 지울 때 restoreUntil을 runAfter로 하는 작업을 함께 남긴다
  action def PurgePost {
    in item job : OutboxEvent;

    action purgeIfExpired {
      doc /* 한 트랜잭션에서 글을 잠그고, 지워진 상태이며 restoreUntil이 지났을 때만 글, 이력, 태그 연결을 지운다.
             발행한 적이 있으면 PostTombstone을, 그리고 postPurged 이벤트를 남긴다.
             되살렸거나 다시 지워 restoreUntil이 미뤄졌으면 아무것도 하지 않는다. */
    }

    first start then purgeIfExpired;
    first purgeIfExpired then done;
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
  action buildSite : BuildSite;
  action searchPosts : SearchPosts;
  action savePost : SavePost;
  action runJob : RunJob;
  action purgePost : PurgePost;
  action importBlog : ImportBlog;

  allocate readPost to blogPlatform.web;
  allocate buildSite to blogPlatform.siteBuilder;
  allocate searchPosts.proxyQuery to blogPlatform.web;
  allocate searchPosts.searchIndex to blogPlatform.blogd.publicApi;
  allocate searchPosts.returnHits to blogPlatform.web;
  allocate savePost.verifyToken to blogPlatform.blogd.managementApi;
  allocate savePost.checkMembership to blogPlatform.blogd.managementApi;
  allocate savePost.renderContent to blogPlatform.blogd.renderer;
  allocate savePost.commitPostAndEvents to blogPlatform.blogd.managementApi;
  allocate runJob to blogPlatform.blogd.worker;
  allocate purgePost to blogPlatform.blogd.worker;
  allocate importBlog.readLegacy to blogPlatform.blogd.importer;
  allocate importBlog.copyFiles to blogPlatform.blogd.importer;
  allocate importBlog.renderImported to blogPlatform.blogd.renderer;
  allocate importBlog.upsertContentAndEvents to blogPlatform.blogd.importer;
  allocate importBlog.compareCounts to blogPlatform.blogd.importer;

  // --- 상태 ---
  attribute def Publish;
  attribute def Unpublish;
  attribute def Delete;
  attribute def Restore;
  attribute def RestorePeriodEnded;
  attribute def Claim;
  attribute def Succeed;
  attribute def Fail;

  state def PostLifecycle {
    entry; then draft;

    state draft {
      doc /* 읽기 API는 404. 발행했다가 되돌린 글도 같다. */
    }
    state published {
      doc /* 읽기 API는 200. slug가 지금과 다른 URL은 301. */
    }
    state deletedFromDraft {
      doc /* restoreUntil 전까지 되살릴 수 있다. 발행한 적이 있으면 410, 없으면 404. */
    }
    state deletedFromPublished {
      doc /* restoreUntil 전까지 되살릴 수 있다. 410. */
    }
    state purged {
      doc /* 되살릴 수 없다. 발행한 적이 있으면 PostTombstone만 남아 410. */
    }

    transition publish first draft accept Publish then published;
    transition unpublish first published accept Unpublish then draft;
    transition deleteDraft first draft accept Delete then deletedFromDraft;
    transition deletePublished first published accept Delete then deletedFromPublished;
    transition restoreDraft first deletedFromDraft accept Restore then draft;
    transition restorePublished first deletedFromPublished accept Restore then published;
    transition purgeDraft first deletedFromDraft accept RestorePeriodEnded then purged;
    transition purgePublished first deletedFromPublished accept RestorePeriodEnded then purged;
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
