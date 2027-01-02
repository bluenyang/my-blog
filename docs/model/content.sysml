// 콘텐츠의 구조. 테이블이 아니라 개념과 관계의 개수를 정한다.
package BlogContent {
  private import ScalarValues::*;
  private import ControlFunctions::forAll;

  attribute def Slug :> String;
  attribute def Markdown :> String;
  attribute def SemanticHtml :> String;
  attribute def Timestamp;

  enum def PostStatus {
    enum draft;
    enum published;
    enum deleted;
  }
  enum def Visibility {
    enum public_ {
      doc /* DB와 API에서는 public. SysML에서는 예약어다. */
    }
    enum protected_ {
      doc /* 비밀번호를 넣어야 본문이 열린다. v1.1.0 전에는 밖으로 나가지 않는다. */
    }
  }
  enum def SummarySource {
    enum manual;
    enum llm;
  }
  enum def Role {
    enum owner;
    enum editor;
    enum author;
  }

  enum def ChangePolicy {
    enum allow;
    enum shareAlike;
    enum noDerivative;
  }

  item def User {
    attribute dexSubject : String;
    attribute nickname : String;
    attribute avatarKey : String [0..1] {
      doc /* 사용자는 블로그에 속하지 않으므로 블로그의 Media를 쓰지 않는다. */
    }
  }

  item def Blog {
    attribute slug : Slug;
    attribute title : String;
    attribute description : String;
    attribute publicUrl : String;
    attribute summaryEnabled : Boolean;
    attribute cclEnabled : Boolean;
    attribute commercialUse : Boolean;
    attribute changePolicy : ChangePolicy;
    attribute licenseNote : String [0..1];
    attribute contentVersion : Natural {
      doc /* 공개 내용이 바뀌는 트랜잭션마다 1씩 는다. 어디까지 배포됐는지 이것으로 안다. */
    }
    attribute deployedVersion : Natural;
    attribute nextPostNumber : Positive {
      doc /* 글을 완전히 지워도 줄지 않아 번호가 다시 쓰이지 않는다. */
    }
    attribute restoreDays : Positive default = 30 {
      doc /* 지운 글을 되살릴 수 있는 날수. 바꿔도 이미 지운 글의 restoreUntil은 그대로다. */
    }
  }

  // 블로그 하나에 속하는 모든 것. 서로 참조할 때도 같은 블로그여야 한다 (sameBlog, ===는 같은 개체인지 본다)
  abstract item def BlogOwned {
    ref item blog : Blog [1];
  }

  item def Membership :> BlogOwned {
    ref item user : User [1];
    attribute role : Role;
  }

  item def Category :> BlogOwned {
    attribute slug : Slug;
    attribute name : String;
    attribute icon : String [0..1];
    attribute sort : Integer;
    ref item parentCategory : Category [0..1];
    assert constraint sameBlog { parentCategory->forAll {in x : Category; x.blog === blog} }
  }

  item def Tag :> BlogOwned {
    attribute slug : Slug;
    attribute name : String;
  }

  item def Series :> BlogOwned {
    attribute slug : Slug;
    attribute name : String;
    attribute description : String;
    attribute icon : String [0..1];
    ref item cover : Media [0..1];
    assert constraint sameBlog { cover->forAll {in x : Media; x.blog === blog} }
  }

  item def Media :> BlogOwned {
    attribute key : String;
    attribute contentHash : String {
      doc /* 블로그 안에서 같은 파일을 두 번 저장하지 않게 한다. */
    }
    attribute mime : String;
    attribute width : Positive;
    attribute height : Positive;
    attribute alt : String;
    item variants : MediaVariant [0..*];
  }
  item def MediaVariant {
    attribute key : String;
    attribute width : Positive;
    attribute height : Positive;
  }

  item def Post :> BlogOwned {
    attribute number : Positive {
      doc /* 블로그 안에서만 늘어나고, 지운 글의 번호도 다시 쓰지 않는다. */
    }
    attribute slug : Slug;
    attribute title : String;
    attribute status : PostStatus;
    attribute visibility : Visibility;
    attribute statusBeforeDelete : PostStatus [0..1] {
      doc /* 지운 동안에만 있다. 되살리면 이 상태로 돌아간다. */
    }
    attribute restoreUntil : Timestamp [0..1] {
      doc /* 지울 때 restoreDays로 한 번 정한다. 되살리기와 완전히 지우기가 모두 이 시각만 본다. */
    }
    attribute contentMd : Markdown;
    attribute summary : String [0..1];
    attribute summarySource : SummarySource [0..1];
    attribute publishedAt : Timestamp [0..1] {
      doc /* 처음 발행한 때. 초안으로 되돌리거나 지워도 남고, 다시 발행해도 바뀌지 않는다. */
    }
    attribute updatedAt : Timestamp;

    item rendered : RenderedContent [1];

    ref item author : User [1] {
      doc /* 쓸 때 이 블로그의 Membership이 있어야 한다. 나중에 블로그를 떠나도 글쓴이로 남는다. */
    }
    ref item category : Category [1];
    ref item series : Series [0..1];
    attribute seriesPosition : Positive [0..1] {
      doc /* series가 있으면 반드시 있고, 시리즈 안에서 겹치지 않는다. 비워 보내면 blogd가 맨 뒤 번호를 준다. */
    }
    ref item tags : Tag [0..*];
    ref item cover : Media [0..1];
    assert constraint sameBlog {
      category.blog === blog and
      series->forAll {in x : Series; x.blog === blog} and
      tags->forAll {in x : Tag; x.blog === blog} and
      cover->forAll {in x : Media; x.blog === blog}
    }
  }

  // 되살릴 기간이 지난 public 글의 흔적. 본문과 이력은 지워지고, 옛 URL에 410으로 답하는 데 필요한 것만 남는다
  item def PostTombstone :> BlogOwned {
    attribute number : Positive;
    attribute purgedAt : Timestamp;
  }

  // 저장할 때 contentMd에서 만든다. 요청할 때는 읽기만 한다
  item def RenderedContent {
    attribute contentHtml : SemanticHtml;
    item toc : TocEntry [0..*] ordered;
    attribute readingMinutes : Positive;
    attribute searchText : String;
    attribute contentHash : String;
  }
  item def TocEntry {
    attribute anchor : String;
    attribute title : String;
    attribute level : Positive;
  }

  item def PostRevision :> BlogOwned {
    ref item post : Post [1];
    assert constraint sameBlog { post.blog === blog }
    ref item createdBy : User [1];
    attribute revision : Positive;
    attribute contentMd : Markdown;
    attribute createdAt : Timestamp;
  }

  item def Navigation :> BlogOwned {
    attribute label : String;
    attribute url : String [0..1];
    attribute icon : String [0..1];
    attribute sort : Integer;
    ref item parentNavigation : Navigation [0..1];
    assert constraint sameBlog { parentNavigation->forAll {in x : Navigation; x.blog === blog} }
  }

  item def Redirect :> BlogOwned {
    attribute fromPath : String;
    attribute toPath : String;
  }

  // 콘텐츠에 일어난 일. 외부 웹훅은 이것을 구독한다
  enum def ContentEvent {
    enum postPublished;
    enum postUpdated;
    enum postUnpublished;
    enum postDeleted;
    enum postRestored;
    enum postPurged;
    enum mediaUploaded;
    enum siteChanged;
  }
  // 그래서 할 일. 하나의 일이 여러 작업을 만들고, 작업마다 따로 재시도한다
  enum def JobKind {
    enum summaryGenerate;
    enum mediaVariants;
    enum siteBuild;
    enum indexNowPing;
    enum webhookDeliver;
    enum postPurge;
  }
  item def OutboxEvent :> BlogOwned {
    attribute trigger : ContentEvent;
    attribute job : JobKind;
    attribute payload : String;
    attribute attempts : Natural;
    attribute runAfter : Timestamp;
    attribute doneAt : Timestamp [0..1];
  }

  item def Webhook :> BlogOwned {
    attribute url : String;
    attribute secretRef : String;
    attribute events : ContentEvent [1..*];
  }

  // Directus에서 가져온 것의 원래 식별자. 다시 가져와도 같은 것을 고치게 한다
  item def LegacyId :> BlogOwned {
    attribute entity : String;
    attribute entityId : String;
    attribute directusId : String;
  }
}
