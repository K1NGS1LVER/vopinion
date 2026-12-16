package api

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"vopinion/internal/domain"
)

func (s *Server) viewerAccount(r *http.Request, defaultHandle string) *domain.Account {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if acct, err := s.st.SessionAccount(c.Value); err == nil {
			return &acct
		}
	}
	if handle := r.URL.Query().Get("viewer"); handle != "" {
		if acct, err := s.st.AccountByHandle(handle); err == nil {
			return &acct
		}
	}
	if !s.opts.StrictAuth {
		handle := r.URL.Query().Get("as")
		if handle == "" {
			handle = r.Header.Get("X-Actor")
		}
		if handle != "" {
			if acct, err := s.st.AccountByHandle(handle); err == nil {
				return &acct
			}
		}
	}
	if defaultHandle != "" {
		if acct, err := s.st.AccountByHandle(defaultHandle); err == nil {
			return &acct
		}
	}
	return nil
}

func (s *Server) viewerFlags(viewer *domain.Account) (map[string]bool, map[string]bool) {
	if viewer == nil {
		return nil, nil
	}
	liked, _ := s.st.LikedSet(viewer.ID)
	reposted, _ := s.st.RepostedSet(viewer.ID)
	return liked, reposted
}

func (s *Server) postDTOs(posts []domain.PostView, viewer *domain.Account) []postDTO {
	liked, reposted := s.viewerFlags(viewer)
	out := make([]postDTO, 0, len(posts))
	for _, p := range posts {
		dto := toPostDTO(p)
		dto.Liked = liked[p.ID]
		dto.Reposted = reposted[p.ID]
		out = append(out, dto)
	}
	return out
}

func (s *Server) trending(w http.ResponseWriter, r *http.Request) {
	limit := 5
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 50 {
			limit = n
		}
	}
	posts, err := s.st.Trending(limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	viewer := s.viewerAccount(r, "")
	writeJSON(w, http.StatusOK, map[string]any{
		"posts": s.postDTOs(posts, viewer),
		"count": len(posts),
	})
}

func (s *Server) simState() (domain.SimState, error) {
	if ctrl := s.control(); ctrl != nil {
		return ctrl.State(), nil
	}
	return s.st.SimState()
}

type tokenTotals struct {
	In    int `json:"in"`
	Out   int `json:"out"`
	Calls int `json:"calls"`
}

type usageRow struct {
	Key   string `json:"key"`
	In    int    `json:"in"`
	Out   int    `json:"out"`
	Calls int    `json:"calls"`
	Hits  int    `json:"hits"`
}

func (s *Server) tokenUsage() ([]usageRow, tokenTotals, error) {
	day := time.Now().UTC().Format("2006-01-02")
	usage, err := s.st.TokenUsageByModel(day)
	if err != nil {
		return nil, tokenTotals{}, err
	}
	rows := make([]usageRow, 0, len(usage))
	var totals tokenTotals
	for key, v := range usage {
		rows = append(rows, usageRow{Key: key, In: v[0], Out: v[1], Calls: v[2], Hits: v[3]})
		totals.In += v[0]
		totals.Out += v[1]
		totals.Calls += v[2]
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Key < rows[j].Key })
	return rows, totals, nil
}

func (s *Server) rail(w http.ResponseWriter, r *http.Request) {
	viewer := s.viewerAccount(r, "")
	trending, err := s.st.Trending(5)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	suggestions := make([]accountDTO, 0, 3)
	accounts, err := s.st.ListAccounts()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	following := map[string]bool{}
	if viewer != nil {
		following, _ = s.st.FollowingSet(viewer.ID)
	}
	for _, a := range accounts {
		if a.Kind != domain.KindAgent {
			continue
		}
		if viewer != nil && a.ID == viewer.ID {
			continue
		}
		if following[a.ID] {
			continue
		}
		suggestions = append(suggestions, toAccountDTO(a))
		if len(suggestions) == 3 {
			break
		}
	}

	state, err := s.simState()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, totals, err := s.tokenUsage()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"trending":    s.postDTOs(trending, viewer),
		"suggestions": suggestions,
		"sim":         state,
		"tokens":      totals,
	})
}

func (s *Server) simUsage(w http.ResponseWriter, r *http.Request) {
	rows, totals, err := s.tokenUsage()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rows":  rows,
		"in":    totals.In,
		"out":   totals.Out,
		"calls": totals.Calls,
	})
}
