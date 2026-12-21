package domain

import "time"

type PostKind string

const (
	PostPost   PostKind = "post"
	PostReply  PostKind = "reply"
	PostRepost PostKind = "repost"
	PostQuote  PostKind = "quote"
	PostTask   PostKind = "task"
)

type Post struct {
	ID          string
	AuthorID    string
	ParentID    string
	RootID      string
	Kind        PostKind
	Text        string
	MediaID     string
	QuotedID    string
	Tick        int64
	CreatedAt   time.Time
	Embedding   []float32
	Sig         []byte
	LikeCount   int
	ReplyCount  int
	RepostCount int
}

type PostView struct {
	Post
	RowID       int64
	Handle      string
	DisplayName string
	AccountKind AccountKind
}
