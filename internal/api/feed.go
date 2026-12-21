package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"vopinion/internal/domain"
	"vopinion/internal/sim"
)

type scoredPostDTO struct {
	postDTO
	Score float64            `json:"score"`
	Parts map[string]float64 `json:"parts,omitempty"`
}

func minRowID(posts []domain.PostView) int64 {
	var min int64
	for _, p := range posts {
		if min == 0 || p.RowID < min {
			min = p.RowID
		}
	}
	return min
}

func minDTOrowID(posts []postDTO) int64 {
	var min int64
	for _, p := range posts {
		if min == 0 || p.RowID < min {
			min = p.RowID
		}
	}
	return min
}

func (s *Server) feed(w http.ResponseWriter, r *http.Request) {
	strategy := r.URL.Query().Get("strategy")
	recsys, err := sim.NewRecsys(strategy)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	limit := 20
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}

	var viewer *domain.Account
	if viewerHandle := r.URL.Query().Get("viewer"); viewerHandle != "" {
		acct, err := s.st.AccountByHandle(viewerHandle)
		if err != nil {
			writeErr(w, http.StatusNotFound, "unknown viewer "+viewerHandle)
			return
		}
		viewer = &acct
	} else {
		viewer = s.viewerAccount(r, "dan")
		if viewer == nil {
			writeErr(w, http.StatusNotFound, "unknown viewer dan")
			return
		}
	}

	if raw := r.URL.Query().Get("before"); raw != "" {
		cursor, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || cursor <= 0 {
			writeErr(w, http.StatusBadRequest, "bad cursor")
			return
		}
		older, err := s.st.PostsBefore(cursor, limit)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		out := s.postDTOs(older, viewer)
		var next int64
		if len(out) == limit {
			next = minDTOrowID(out)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"strategy": recsys.Name(),
			"viewer":   viewer.Handle,
			"count":    len(out),
			"posts":    out,
			"next":     next,
		})
		return
	}

	posts, err := s.st.Timeline(500)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	following, err := s.st.FollowingSet(viewer.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	affinity, err := s.st.AffinityMap(viewer.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	persona, err := s.st.PersonaByAccount(viewer.ID)
	if err != nil {
		persona = domain.Persona{AccountID: viewer.ID}
	}

	ranked := recsys.Rank(posts, sim.RankContext{
		ViewerID:  viewer.ID,
		Following: following,
		Affinity:  affinity,
		Persona:   persona,
		Now:       time.Now(),
		Limit:     limit,
		Seed:      42,
	})

	liked, reposted := s.viewerFlags(viewer)
	out := make([]scoredPostDTO, 0, len(ranked))
	rowIDs := make([]postDTO, 0, len(ranked))
	for _, sp := range ranked {
		dto := toPostDTO(sp.Post)
		dto.Liked = liked[sp.Post.ID]
		dto.Reposted = reposted[sp.Post.ID]
		rowIDs = append(rowIDs, dto)
		out = append(out, scoredPostDTO{
			postDTO: dto,
			Score:   sp.Score,
			Parts:   sp.Parts,
		})
	}
	var next int64
	if len(out) >= limit {
		next = minDTOrowID(rowIDs)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"strategy": recsys.Name(),
		"viewer":   viewer.Handle,
		"count":    len(out),
		"posts":    out,
		"next":     next,
	})
}

func (s *Server) thread(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	post, err := s.st.PostByID(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown post")
		return
	}
	rootID := post.RootID
	if rootID == "" {
		rootID = post.ID
	}
	posts, err := s.st.Thread(rootID, 200)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := s.postDTOs(posts, s.viewerAccount(r, ""))
	writeJSON(w, http.StatusOK, map[string]any{
		"root_id": rootID,
		"count":   len(out),
		"posts":   out,
	})
}

func (s *Server) postByID(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.PostByID(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown post")
		return
	}
	writeJSON(w, http.StatusOK, s.postDTOs([]domain.PostView{v}, s.viewerAccount(r, ""))[0])
}

type statsDTO struct {
	Posts         int `json:"posts"`
	Followers     int `json:"followers"`
	Following     int `json:"following"`
	Reputation    int `json:"reputation"`
	TasksCreated  int `json:"tasks_created"`
	TasksAssigned int `json:"tasks_assigned"`
	TasksDone     int `json:"tasks_done"`
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	handle := chi.URLParam(r, "handle")
	acct, err := s.st.AccountByHandle(handle)
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown account")
		return
	}
	posts, err := s.st.PostsByAuthor(acct.ID, 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	postCount, followers, following, reputation, err := s.st.AccountStats(acct.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	tasksCreated, tasksAssigned, tasksDone, err := s.st.AccountTaskStats(acct.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	viewer := s.viewerAccount(r, "")
	out := s.postDTOs(posts, viewer)
	account := toAccountDTO(acct)
	if viewer != nil {
		account.Following, _ = s.st.IsFollowing(viewer.ID, acct.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account": account,
		"stats": statsDTO{
			Posts: postCount, Followers: followers, Following: following, Reputation: reputation,
			TasksCreated: tasksCreated, TasksAssigned: tasksAssigned, TasksDone: tasksDone,
		},
		"posts": out,
	})
}
