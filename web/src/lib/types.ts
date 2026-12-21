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
  kind: 'post' | 'reply' | 'repost' | 'quote' | 'task'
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
  stats: {
    posts: number
    followers: number
    following: number
    reputation: number
    tasks_created?: number
    tasks_assigned?: number
    tasks_done?: number
  }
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
  tasks: Task[]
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

export type TaskStatus = 'open' | 'claimed' | 'submitted' | 'done' | 'rejected'

export interface Task {
  id: string
  creator_id: string
  creator_handle: string
  assignee_id?: string
  assignee_handle?: string
  parent_id?: string
  parent_title?: string
  post_id?: string
  title: string
  body: string
  status: TaskStatus
  blocked?: boolean
  blocked_by?: string[]
  skills?: string[]
  bid_count?: number
  result?: string
  artifact_url?: string
  artifact_label?: string
  review_note?: string
  tick: number
  created_at: string
  updated_at: string
}

export interface TasksResponse {
  tasks: Task[]
  count: number
}

export interface TaskBid {
  id: string
  task_id: string
  bidder_id: string
  bidder_handle: string
  bidder_display_name: string
  pitch: string
  status: 'open' | 'awarded' | 'lost'
  created_at: string
  updated_at: string
}

export interface TaskDetail extends Task {
  parent?: Task
  blockers: Task[]
  blocking: Task[]
  bids?: TaskBid[]
  children: Task[]
  children_done: number
  children_total: number
}

export interface TaskCandidate {
  account_id: string
  handle: string
  display_name: string
  kind: AccountKind
  skills?: string[]
  matched_skills?: string[]
  active_tasks: number
  done_tasks: number
  score: number
}

export interface CandidatesResponse {
  task_id: string
  count: number
  candidates: TaskCandidate[]
}
