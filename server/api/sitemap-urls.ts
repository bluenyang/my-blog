import type { SitemapUrlInput } from '#sitemap/types';
import { sitemapMapper } from '~~/server/features/mapper';
import type { RawSitemapItems, SitemapPost } from '~~/server/types/sitemap';

const getSitemapItems = defineCachedFunction(
  async () => {
    const directus = useDirectus();
    const { sitemap, buildQuery } = useQuery();
    const resp = await directus.query<RawSitemapItems>(buildQuery(sitemap));
    return sitemapMapper(resp);
  },
  {
    name: 'sitemap-items',
    maxAge: 3600,
    swr: true,
    getKey: () => 'all',
  },
);

function postToEntry(post: SitemapPost): SitemapUrlInput {
  return {
    loc: `/posts/${post.postIdx}-${post.slug}`,
    lastmod: post.updatedAt ?? undefined,
  };
}

export default defineSitemapEventHandler(async () => {
  // 실패 시 throw → defineCachedFunction은 예외를 캐싱하지 않음
  const { posts } = await getSitemapItems();

  const latest = posts
    .map((post) => post.updatedAt)
    .filter((value): value is string => Boolean(value))
    .sort()
    .at(-1);

  // 태그·시리즈·카테고리 상세는 noindex라 목록에서 제외한다
  return [
    { loc: '/posts', lastmod: latest },
    { loc: '/series', lastmod: latest },
    { loc: '/license' },
    ...posts.map(postToEntry),
  ] satisfies SitemapUrlInput[];
});
