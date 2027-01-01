// 구성 요소 사이의 인터페이스. 방향은 제공하는 쪽 기준이고, 쓰는 쪽은 ~로 뒤집는다.
package BlogInterfaces {
  private import ScalarValues::*;
  private import BlogContent::*;

  // --- blogd 읽기 API: /v1/blogs/{blog} ---
  enum def ReadOutcome {
    enum ok;
    enum moved;
    enum notFound;
    enum gone;
  }
  item def ReadRequest {
    attribute blogSlug : Slug;
    attribute path : String;
    attribute page : Positive [0..1];
    attribute query : String [0..1] {
      doc /* 본문 검색. 필요한 블로그가 생길 때 만든다. BlueNyang web은 검색 파일을 쓴다. */
    }
  }

  // 공개해도 되는 필드만 있다. BlogContent의 항목을 그대로 내보내지 않는다
  item def PublicImage {
    doc /* 변형본의 URL만. 원본의 키는 나가지 않는다. */
    attribute url : String;
    attribute width : Positive;
    attribute height : Positive;
    attribute alt : String;
    attribute srcset : String;
  }
  item def PublicLicense {
    doc /* cclEnabled일 때만 있다. code와 url은 blogd가 설정에서 정한다. */
    attribute code : String;
    attribute url : String;
    attribute commercialUse : Boolean;
    attribute changePolicy : ChangePolicy;
    attribute note : String [0..1];
  }
  item def PublicBlog {
    attribute slug : Slug;
    attribute title : String;
    attribute description : String;
    attribute publicUrl : String;
    item license : PublicLicense [0..1];
  }
  item def PublicCategory {
    attribute slug : Slug;
    attribute name : String;
    attribute icon : String [0..1];
    attribute parentSlug : Slug [0..1];
    attribute postCount : Natural {
      doc /* 하위 카테고리의 글까지 센다. */
    }
  }
  item def PublicTag {
    attribute slug : Slug;
    attribute name : String;
    attribute postCount : Natural;
  }
  item def PublicSeries {
    attribute slug : Slug;
    attribute name : String;
    attribute description : String;
    attribute icon : String [0..1];
    attribute postCount : Natural;
    item cover : PublicImage [0..1];
  }
  item def PublicLink {
    attribute label : String;
    attribute url : String [0..1];
    attribute icon : String [0..1];
    item children : PublicLink [0..*] ordered;
  }
  item def PublicAuthor {
    attribute nickname : String;
    attribute avatarUrl : String [0..1];
  }
  item def PostSummary {
    doc /* 발행된 글만. 목록, 검색, 피드, sitemap에 쓴다. */
    attribute number : Positive;
    attribute slug : Slug;
    attribute title : String;
    attribute summary : String [0..1] {
      doc /* 발행 직후 LLM이 아직 쓰지 않았으면 없다. */
    }
    attribute publishedAt : Timestamp;
    attribute updatedAt : Timestamp;
    attribute readingMinutes : Positive;
    item author : PublicAuthor [1];
    item category : PublicCategory [1];
    item series : PublicSeries [0..1];
    attribute seriesPosition : Positive [0..1];
    item tags : PublicTag [0..*];
    item cover : PublicImage [0..1];
  }
  item def PostDetail :> PostSummary {
    attribute contentHtml : SemanticHtml;
    attribute contentMd : Markdown;
    item toc : TocEntry [0..*] ordered;
    ref item seriesPosts : PostSummary [0..*] ordered;
    ref item previous : PostSummary [0..1];
    ref item next : PostSummary [0..1];
  }

  abstract item def ReadResponse {
    attribute outcome : ReadOutcome;
    attribute location : String [0..1] {
      doc /* outcome이 moved일 때만 있다. */
    }
  }
  item def PostListResponse :> ReadResponse {
    item posts : PostSummary [0..*] ordered;
    attribute totalCount : Natural;
  }
  item def PostDetailResponse :> ReadResponse {
    item post : PostDetail [0..1] {
      doc /* outcome이 ok일 때만 있다. */
    }
  }
  item def SiteResponse :> ReadResponse {
    doc /* 공통 골격에 필요한 것. */
    item blogInfo : PublicBlog [1];
    attribute postCount : Natural;
    item categories : PublicCategory [0..*];
    item tags : PublicTag [0..*];
    item seriesList : PublicSeries [0..*];
    item navigation : PublicLink [0..*] ordered;
    attribute goneNumbers : Positive [0..*] {
      doc /* 발행했다가 지운 public 글의 번호. 완전히 지워 PostTombstone만 남은 것도 들어 있다. web이 blogd 없이 410으로 답하는 데 쓴다. */
    }
  }
  item def SiteSnapshot :> SiteResponse {
    doc /* 빌드에 필요한 전부. 한 시점의 것이라 페이지끼리 어긋나지 않는다. */
    attribute contentVersion : Natural;
    item posts : PostDetail [0..*] ordered;
  }
  port def ReadApi {
    in item request : ReadRequest;
    out item response : ReadResponse;
  }

  // --- blogd 관리 API: /admin/v1/blogs/{blog} ---
  item def AccessToken {
    attribute subjectId : String;
  }
  enum def PostCommand {
    enum save;
    enum publish;
    enum unpublish;
    enum delete;
    enum restore;
  }
  item def PostInput {
    doc /* 편집기가 보내는 것만. 번호, 상태, 렌더링 결과는 blogd가 정한다. */
    attribute title : String;
    attribute slug : Slug [0..1];
    attribute contentMd : Markdown;
    attribute summary : String [0..1];
    attribute categorySlug : Slug;
    attribute seriesSlug : Slug [0..1];
    attribute seriesPosition : Positive [0..1];
    attribute tagSlugs : Slug [0..*];
    attribute coverId : String [0..1];
  }
  item def AdminRequest {
    attribute blogSlug : Slug;
    ref item token : AccessToken [1];
    attribute command : PostCommand [0..1];
    attribute postNumber : Positive [0..1];
    item input : PostInput [0..1];
  }
  item def AdminResponse {
    attribute accepted : Boolean;
    attribute uploadUrl : String [0..1];
  }
  port def AdminApi {
    in item request : AdminRequest;
    out item response : AdminResponse;
  }

  // --- 브라우저와 수집기가 보는 web ---
  item def PageRequest {
    attribute path : String;
  }
  item def Page {
    attribute statusCode : Positive;
    attribute html : String;
    attribute location : String [0..1];
    attribute canonical : String [0..1];
    attribute jsonLd : String [0..*];
    attribute noindex : Boolean;
  }
  port def PublicPages {
    in item request : PageRequest;
    out item page : Page;
  }

  // --- 작업자가 부르는 바깥 ---
  item def BuildRequest {
    attribute blogSlug : Slug;
    attribute contentVersion : Natural {
      doc /* 적어도 이 버전까지 배포해 달라. 이미 배포했으면 다시 만들지 않고 바로 답한다. */
    }
  }
  item def BuildResult {
    attribute deployedVersion : Natural {
      doc /* 요청한 버전 이상이어야 작업이 끝난다. 작으면 다시 요청한다. */
    }
  }
  port def SiteBuild {
    doc /* 결과는 배포까지 끝난 뒤에 준다. 그래야 검색엔진에 알릴 때 새 페이지가 있다. */
    in item request : BuildRequest;
    out item result : BuildResult;
  }
  item def StaticSite {
    doc /* 미리 만든 HTML, .md, 피드, sitemap, 검색 파일과 글 번호별 상태표(지금 slug 또는 지워짐). */
  }
  item def SearchEntry {
    doc /* 검색 파일의 한 줄. 글(최신순), 태그, 시리즈 순으로 담는다. */
    attribute title : String;
    attribute url : String;
    attribute kind : String;
    attribute summary : String [0..1];
    attribute keywords : String {
      doc /* 화면에 보이지 않고 찾는 데만 쓴다. 카테고리, 태그, 시리즈 이름. 본문은 넣지 않는다. */
    }
  }
  port def SiteDeploy {
    in item site : StaticSite;
  }
  item def WebhookDelivery {
    attribute deliveryId : String {
      doc /* outbox 행의 id. 재시도해도 같으므로 받는 쪽이 중복을 거른다. */
    }
    attribute trigger : ContentEvent;
    attribute signature : String;
  }
  port def WebhookReceiver {
    in item delivery : WebhookDelivery;
  }
  item def SummaryPrompt {
    attribute text : String;
  }
  item def SummaryText {
    attribute text : String;
  }
  port def TextGeneration {
    in item prompt : SummaryPrompt;
    out item summary : SummaryText;
  }
  item def ChangedUrls {
    attribute urls : String [1..*];
  }
  port def IndexNow {
    in item changed : ChangedUrls;
  }

  // --- 저장소와 인증 ---
  port def SqlStore {
    inout item records : BlogOwned [0..*];
    inout item events : OutboxEvent [0..*];
  }
  port def ObjectStore {
    inout item objects : Media [0..*];
  }
  port def Upload {
    in item object : Media;
  }
  port def TokenIssuer {
    out item token : AccessToken;
  }
  item def SigningKeys;
  port def KeySet {
    out item keys : SigningKeys;
  }

  // --- 이전 (팀 이전이 끝나면 없앤다) ---
  enum def LegacyEntity {
    enum post;
    enum category;
    enum tag;
    enum seriesEntry;
    enum navigationEntry;
    enum blogSetting;
  }
  item def LegacyRecord {
    doc /* 렌더링하지 않은 원본. 글이 없는 분류와 메뉴도 따로 온다. */
    attribute entity : LegacyEntity;
    attribute directusId : String;
    attribute fields : String;
  }
  item def LegacyFile {
    attribute directusId : String;
    attribute mime : String;
  }
  port def LegacyExport {
    out item records : LegacyRecord [0..*];
    out item files : LegacyFile [0..*];
  }
}
