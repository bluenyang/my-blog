// 어느 요소가 요구사항을 만족하는지. 구성도가 복잡해지지 않게 따로 둔다.
package BlogSatisfaction {
  private import BlogRequirements::*;
  private import BlogSystem::*;

  satisfy requirement stableReadContract : ApiContract::StableReadContract by blogPlatform.blogd.publicApi;
  satisfy requirement readOnlyApi : ApiContract::PublicReadOnly by blogPlatform.blogd.publicApi;
  satisfy requirement readOnlyWeb : ApiContract::PublicReadOnly by blogPlatform.web;
  satisfy requirement bearerAdminAuth : ApiContract::BearerAdminAuth by blogPlatform.blogd.managementApi;
  satisfy requirement tenantIsolation : Tenancy::TenantIsolation by blogPlatform.blogd;
  satisfy requirement renderPosts : ReadPath::RenderOnWrite by blogPlatform.blogd.managementApi;
  satisfy requirement renderImported : ReadPath::RenderOnWrite by blogPlatform.blogd.importer;
  satisfy requirement renderVariants : ReadPath::RenderOnWrite by blogPlatform.blogd.worker;
  satisfy requirement noExternalCallsOnRead : ReadPath::NoExternalCallsOnRead by blogPlatform.blogd.publicApi;
  satisfy requirement boundedReadQueries : ReadPath::BoundedReadQueries by blogPlatform.blogd.publicApi;
  satisfy requirement atomicOutbox : WritePath::AtomicOutbox by blogPlatform.blogd.managementApi;
  satisfy requirement atomicImport : WritePath::AtomicOutbox by blogPlatform.blogd.importer;
  satisfy requirement atomicJobResults : WritePath::AtomicOutbox by blogPlatform.blogd.worker;
  satisfy requirement idempotentJobs : WritePath::IdempotentJobs by blogPlatform.blogd.worker;
  satisfy requirement designNeutralHtml : Content::DesignNeutralHtml by blogPlatform.blogd.renderer;
  satisfy requirement htmlFirst : Seo::HtmlFirst by blogPlatform.web;
  satisfy requirement postUrlResolved : Seo::StablePostUrl by blogPlatform.blogd.publicApi;
  satisfy requirement postUrlServed : Seo::StablePostUrl by blogPlatform.web;
  satisfy requirement indexingPolicy : Seo::IndexingPolicy by blogPlatform.web;
  satisfy requirement stagingNoindex : Seo::IndexingPolicy by stagingPlatform.gateway;
}
