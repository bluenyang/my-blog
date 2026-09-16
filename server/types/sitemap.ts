export interface RawSitemapPost {
  post_idx: number;
  slug: string;
  /** Directus에서 한 번도 수정되지 않은 글은 null로 온다 */
  updated_at: string | null;
}

export interface SitemapPost {
  postIdx: number;
  slug: string;
  updatedAt: string | null;
}

export interface SitemapSlugItem {
  slug: string;
}

/** 글 수 0인 항목을 걸러내기 위한 원시 형태 */
export interface RawSitemapSlugItem {
  slug: string;
  posts_func: { count: number };
}

export interface RawSitemapItems {
  posts: RawSitemapPost[];
  categories: RawSitemapSlugItem[];
  tags: RawSitemapSlugItem[];
  series: RawSitemapSlugItem[];
}

export interface SitemapItems {
  posts: SitemapPost[];
  categories: SitemapSlugItem[];
  tags: SitemapSlugItem[];
  series: SitemapSlugItem[];
}
