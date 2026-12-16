package store

type Stats struct {
	Posts               int
	Replies             int
	Reposts             int
	Quotes              int
	Likes               int
	Follows             int
	Authors             int
	DistinctTexts       int
	TextPosts           int
	MaxDepth            int
	SelfReplies         int
	DuplicateReplyPairs int
	MaxRepliesToOnePost int
}

func (s *Store) Stats() (Stats, error) {
	var st Stats
	err := s.db.QueryRow(`
		SELECT
		  (SELECT COUNT(*) FROM posts WHERE kind = 'post'),
		  (SELECT COUNT(*) FROM posts WHERE kind = 'reply'),
		  (SELECT COUNT(*) FROM posts WHERE kind = 'repost'),
		  (SELECT COUNT(*) FROM posts WHERE kind = 'quote'),
		  (SELECT COUNT(*) FROM likes),
		  (SELECT COUNT(*) FROM follows),
		  (SELECT COUNT(DISTINCT author_id) FROM posts),
		  (SELECT COUNT(DISTINCT text) FROM posts WHERE kind IN ('post', 'reply', 'quote')),
		  (SELECT COUNT(*) FROM posts WHERE kind IN ('post', 'reply', 'quote')),
		  (SELECT COUNT(*) FROM posts p
		     JOIN posts parent ON p.parent_id = parent.id
		     WHERE p.author_id = parent.author_id),
		  (SELECT COUNT(*) FROM (
		     SELECT 1 FROM posts WHERE parent_id IS NOT NULL
		     GROUP BY author_id, parent_id HAVING COUNT(*) > 1)),
		  (SELECT COALESCE(MAX(c), 0) FROM (
		     SELECT COUNT(*) c FROM posts WHERE parent_id IS NOT NULL GROUP BY parent_id))
	`).Scan(
		&st.Posts, &st.Replies, &st.Reposts, &st.Quotes, &st.Likes, &st.Follows,
		&st.Authors, &st.DistinctTexts, &st.TextPosts, &st.SelfReplies,
		&st.DuplicateReplyPairs, &st.MaxRepliesToOnePost)
	if err != nil {
		return Stats{}, err
	}

	err = s.db.QueryRow(`
		WITH RECURSIVE chain(id, depth) AS (
		  SELECT id, 0 FROM posts WHERE parent_id IS NULL
		  UNION ALL
		  SELECT p.id, c.depth + 1 FROM posts p JOIN chain c ON p.parent_id = c.id
		  WHERE c.depth < 64
		)
		SELECT COALESCE(MAX(depth), 0) FROM chain
	`).Scan(&st.MaxDepth)
	if err != nil {
		return Stats{}, err
	}
	return st, nil
}

func (s *Store) AmplificationStats() (total, max int, err error) {
	err = s.db.QueryRow(`
		SELECT COALESCE(SUM(c), 0), COALESCE(MAX(c), 0) FROM (
		  SELECT COUNT(*) AS c FROM posts
		  WHERE kind IN ('repost', 'quote') AND quoted_id IS NOT NULL
		  GROUP BY quoted_id
		)`).Scan(&total, &max)
	return total, max, err
}
