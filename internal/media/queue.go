package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"vopinion/internal/domain"
	"vopinion/internal/store"
)

type Job struct {
	MediaID string
	PostID  string
	Prompt  string
	Alt     string
}

type Queue struct {
	chain Chain
	store *store.Store
	dir   string
	jobs  chan Job
	wg    sync.WaitGroup
}

func NewQueue(st *store.Store, chain Chain, dir string) *Queue {
	if dir == "" {
		dir = "media/generated"
	}
	return &Queue{chain: chain, store: st, dir: dir, jobs: make(chan Job, 256)}
}

func (q *Queue) Start(ctx context.Context, workers int) {
	if workers <= 0 {
		workers = 1
	}
	_ = os.MkdirAll(q.dir, 0o755)

	for i := 0; i < workers; i++ {
		q.wg.Add(1)
		go func() {
			defer q.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case job, ok := <-q.jobs:
					if !ok {
						return
					}
					q.process(ctx, job)
				}
			}
		}()
	}
}

func (q *Queue) Enqueue(job Job) {
	select {
	case q.jobs <- job:
	default:
		q.fail(job.MediaID)
	}
}

func (q *Queue) Close() {
	close(q.jobs)
	q.wg.Wait()
}

func (q *Queue) Dir() string { return q.dir }

func (q *Queue) process(ctx context.Context, job Job) {
	media, err := q.store.MediaByID(job.MediaID)
	if err != nil {
		return
	}
	prompt := job.Prompt
	if prompt == "" {
		prompt = media.Prompt
	}

	res, err := q.chain.Generate(ctx, prompt)
	if err != nil {
		q.fail(job.MediaID)
		return
	}

	sum := sha256.Sum256(res.Bytes)
	sha := hex.EncodeToString(sum[:])

	if existing, err := q.store.MediaBySHA(sha); err == nil {
		media.Path = existing.Path
		media.SHA256 = sha
		media.Generator = existing.Generator
		media.Status = domain.MediaReady
		media.Width = existing.Width
		media.Height = existing.Height
		_ = q.store.UpdateMedia(media)
		_ = q.store.AttachPostMedia(job.PostID, job.MediaID)
		return
	}

	path := filepath.Join(q.dir, sha[:16]+extFor(res.Mime))
	if err := os.WriteFile(path, res.Bytes, 0o644); err != nil {
		q.fail(job.MediaID)
		return
	}

	media.Path = path
	media.SHA256 = sha
	media.Generator = res.Generator
	media.Status = domain.MediaReady
	media.Width = res.Width
	media.Height = res.Height
	if err := q.store.UpdateMedia(media); err != nil {
		q.fail(job.MediaID)
		return
	}
	_ = q.store.AttachPostMedia(job.PostID, job.MediaID)
}

func (q *Queue) fail(mediaID string) {
	media, err := q.store.MediaByID(mediaID)
	if err != nil {
		return
	}
	media.Status = domain.MediaFailed
	_ = q.store.UpdateMedia(media)
}

func extFor(mime string) string {
	switch strings.ToLower(mime) {
	case "image/svg+xml":
		return ".svg"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	default:
		return ".png"
	}
}
