export type AccountKind = 'human' | 'agent'

export interface Account {
  id: string
  handle: string
  display_name: string
  kind: AccountKind
  bio: string
  created_at: string
  following?: boolean
}

export interface PostAuthor {
  id: string
  handle: string
  display_name: string
  kind: AccountKind
}

export interface Post {
  id: string
  row_id: number
  author: PostAuthor
  kind: 'post' | 'reply' | 'repost' | 'quote'
  text: string
  parent_id?: string
  root_id?: string
  media_id?: string
  quoted_id?: string
  created_at: string
  like_count: number
  reply_count: number
  repost_count: number
  liked?: boolean
  reposted?: boolean
}

export interface FeedResponse {
  strategy: string
  viewer: string
  count: number
  posts: Post[]
  next?: number
}

export interface ProfileResponse {
  account: Account
  stats: { posts: number; followers: number; following: number }
  posts: Post[]
}

export interface ThreadResponse {
  root_id: string
  count: number
  posts: Post[]
}

export interface SearchResponse {
  query: string
  posts: Post[]
  people: Account[]
}

export interface NotificationsResponse {
  viewer: string
  count: number
  posts: Post[]
}

export interface SimState {
  Running: boolean
  Speed: number
  Tick: number
  RNGSeed: number
}

export interface RailResponse {
  trending: Post[]
  suggestions: Account[]
  sim: SimState
  tokens: { in: number; out: number; calls: number }
}

export interface UsageRow {
  key: string
  in: number
  out: number
  calls: number
  hits: number
}

export interface UsageResponse {
  rows: UsageRow[]
  in: number
  out: number
  calls: number
}
