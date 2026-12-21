package domain

import "time"

type TaskStatus string

const (
	TaskOpen      TaskStatus = "open"
	TaskClaimed   TaskStatus = "claimed"
	TaskSubmitted TaskStatus = "submitted"
	TaskDone      TaskStatus = "done"
	TaskRejected  TaskStatus = "rejected"
)

const (
	MaxTaskDepth    = 3
	MaxTaskBlockers = 5
	MaxTaskSkills   = 5
)

type Task struct {
	ID            string
	CreatorID     string
	AssigneeID    string
	ParentID      string
	BlockedBy     []string
	Skills        []string
	Title         string
	Body          string
	PostID        string
	Status        TaskStatus
	Result        string
	ArtifactURL   string
	ArtifactLabel string
	ReviewNote    string
	Tick          int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type TaskView struct {
	Task
	CreatorHandle  string
	AssigneeHandle string
	ParentTitle    string
	MatchSkills    []string
	BidCount       int
}

func (v TaskView) IsBlocked() bool {
	return len(v.BlockedBy) > 0
}

type TaskBidStatus string

const (
	TaskBidOpen    TaskBidStatus = "open"
	TaskBidAwarded TaskBidStatus = "awarded"
	TaskBidLost    TaskBidStatus = "lost"
)

type TaskBid struct {
	ID        string
	TaskID    string
	BidderID  string
	Pitch     string
	Status    TaskBidStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

type TaskBidView struct {
	TaskBid
	BidderHandle      string
	BidderDisplayName string
}

type TaskCandidate struct {
	AccountID     string
	Handle        string
	DisplayName   string
	Kind          AccountKind
	Skills        []string
	MatchedSkills []string
	ActiveTasks   int
	DoneTasks     int
	Score         int
}
