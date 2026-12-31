// 구성 요소와 연결.
package BlogSystem {
  private import BlogInterfaces::*;

  // --- 이 저장소에서 만드는 것 ---

  part def PublicApi {
    doc /* /v1. 저장된 결과를 읽기만 한다. */
    port readApi : ReadApi;
    port db : ~SqlStore;
  }
  part def ManagementApi {
    doc /* /admin/v1. 토큰과 권한을 확인하고, 렌더링한 결과와 이벤트를 한 트랜잭션에 저장한다. */
    port adminApi : AdminApi;
    port keys : ~KeySet;
    port db : ~SqlStore;
    port objects : ~ObjectStore;
  }
  part def Renderer {
    doc /* 마크다운에서 의미 HTML, 목차, 읽는 시간, 검색 색인을 만드는 순수 함수. */
  }
  part def Worker {
    doc /* outbox를 읽어 바깥을 부르는 유일한 곳. */
    port db : ~SqlStore;
    port objects : ~ObjectStore;
    port llm : ~TextGeneration;
    port siteBuild : ~SiteBuild;
    port indexNow : ~IndexNow;
    port webhooks : ~WebhookReceiver;
  }
  part def Importer {
    doc /* blogd import directus. 명령으로만 돌고 Directus에는 쓰지 않는다. 다른 쓰기와 똑같이 이벤트를 남긴다. */
    port legacy : ~LegacyExport;
    port db : ~SqlStore;
    port objects : ~ObjectStore;
  }

  part def Blogd {
    part publicApi : PublicApi;
    part managementApi : ManagementApi;
    part renderer : Renderer;
    part worker : Worker;
    part importer : Importer;
  }

  part def Web {
    doc /* 블로그 하나의 화면. Cloudflare에서 미리 만든 파일을 내보내고, 검색과 301, 404, 410만 요청 때 처리한다. */
    port pages : PublicPages;
    port content : ~ReadApi;
    port deploy : SiteDeploy;
  }
  part def SiteBuilder {
    doc /* 홈랩에서 Astro로 페이지를 모두 만들어 web에 올린다. 운영에 배포하는 유일한 곳이고 한 대만 돈다. */
    port build : SiteBuild;
    port content : ~ReadApi;
    port deploy : ~SiteDeploy;
  }

  // --- 이미 있거나 남이 운영하는 것 ---

  part def Dashboard {
    doc /* croffle-dashboard. 글을 쓰는 유일한 화면. */
    port adminApi : ~AdminApi;
    port login : ~TokenIssuer;
    port upload : ~Upload;
  }
  part def Database {
    port sql : SqlStore;
  }
  part def MediaStorage {
    port objects : ObjectStore;
    port upload : Upload;
  }
  part def IdentityProvider {
    port tokens : TokenIssuer;
    port keys : KeySet;
  }
  part def LanguageModel {
    port generate : TextGeneration;
  }
  part def SearchEngineNotifier {
    port indexNow : IndexNow;
  }
  part def LegacyCms {
    port export : LegacyExport;
  }
  part def WebhookSubscriber {
    doc /* 블로그가 등록한 바깥 주소. 팀 블로그의 다시 만들기나 n8n 같은 자동화. */
    port webhook : WebhookReceiver;
  }
  part def Gateway {
    doc /* 한 포트로 web과 blogd를 묶고, 랩 대역만 받고, 모든 응답에 noindex를 붙인다. */
    port pages : PublicPages;
    port webOrigin : ~PublicPages;
    port readApi : ~ReadApi;
    port adminApi : ~AdminApi;
  }
  part def Reader {
    doc /* 브라우저, 검색엔진, AI 수집기. 모두 첫 HTML을 읽는다. */
    port pages : ~PublicPages;
  }

  // --- 구성 ---

  // 어디서나 같은 부분. 환경과 상황마다 더해지는 것은 아래에서 확장한다
  part blogPlatform {
    part blogd : Blogd;
    part web : Web;
    part siteBuilder : SiteBuilder;
    part dashboard : Dashboard;
    part postgres : Database;
    part mediaStorage : MediaStorage;
    part dex : IdentityProvider;
    part llm : LanguageModel;

    // 읽기
    connect siteBuilder.content to blogd.publicApi.readApi;
    connect siteBuilder.deploy to web.deploy;
    connect web.content to blogd.publicApi.readApi;
    connect blogd.publicApi.db to postgres.sql;

    // 쓰기
    connect dashboard.login to dex.tokens;
    connect dashboard.adminApi to blogd.managementApi.adminApi;
    connect dashboard.upload to mediaStorage.upload;
    connect blogd.managementApi.keys to dex.keys;
    connect blogd.managementApi.db to postgres.sql;
    connect blogd.managementApi.objects to mediaStorage.objects;

    // 후속 작업
    connect blogd.worker.db to postgres.sql;
    connect blogd.worker.objects to mediaStorage.objects;
    connect blogd.worker.llm to llm.generate;
    connect blogd.worker.siteBuild to siteBuilder.build;
  }

  // 운영: 독자는 Cloudflare에 올라간 web을 바로 연다. 배포가 끝나면 검색엔진에 알린다
  part productionPlatform :> blogPlatform {
    part reader : Reader;
    part searchEngines : SearchEngineNotifier;

    connect reader.pages to web.pages;
    connect blogd.worker.indexNow to searchEngines.indexNow;
  }

  // 스테이징: web도 홈랩에서 띄우고 gateway만 거친다. 검색엔진에 알리지 않는다
  part stagingPlatform :> blogPlatform {
    part tester : Reader;
    part gateway : Gateway;

    connect tester.pages to gateway.pages;
    connect gateway.webOrigin to web.pages;
    connect gateway.readApi to blogd.publicApi.readApi;
    connect gateway.adminApi to blogd.managementApi.adminApi;
  }

  // 바깥에서 웹훅을 받는 곳이 있을 때 (팀 블로그의 다시 만들기, 자동화)
  part extendedPlatform :> productionPlatform {
    part subscribers : WebhookSubscriber [1..*];
    connect blogd.worker.webhooks to subscribers.webhook;
  }

  // Directus에서 가져오는 동안에만 있는 연결. 팀 이전이 끝나면 없앤다
  part migrationPlatform :> blogPlatform {
    part directus : LegacyCms;
    connect blogd.importer.legacy to directus.export;
    connect blogd.importer.db to postgres.sql;
    connect blogd.importer.objects to mediaStorage.objects;
  }
}
