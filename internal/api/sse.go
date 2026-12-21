package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	var cursor int64
	if v := r.Header.Get("Last-Event-ID"); v != "" {
		cursor, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := r.URL.Query().Get("after"); v != "" {
		cursor, _ = strconv.ParseInt(v, 10, 64)
	}
	if cursor <= 0 {
		cursor, _ = s.st.MaxPostRowID()
	}

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	poll := time.NewTicker(400 * time.Millisecond)
	defer poll.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case <-poll.C:
			posts, err := s.st.PostsSince(cursor, 50)
			if err != nil {
				return
			}
			for _, p := range posts {
				payload, err := json.Marshal(toPostDTO(p))
				if err != nil {
					continue
				}
				fmt.Fprintf(w, "id: %d\nevent: post\ndata: %s\n\n", p.RowID, payload)
				cursor = p.RowID
			}
			flusher.Flush()
		}
	}
}

func (s *Server) taskEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	var cursor int64
	if v := r.Header.Get("Last-Event-ID"); v != "" {
		cursor, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := r.URL.Query().Get("after"); v != "" {
		cursor, _ = strconv.ParseInt(v, 10, 64)
	}
	if cursor <= 0 {
		cursor, _ = s.st.MaxEventID("task")
	}

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	poll := time.NewTicker(400 * time.Millisecond)
	defer poll.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case <-poll.C:
			events, err := s.st.EventsAfter("task", cursor, 50)
			if err != nil {
				return
			}
			for _, e := range events {
				fmt.Fprintf(w, "id: %d\nevent: task\ndata: %s\n\n", e.ID, e.PayloadJSON)
				cursor = e.ID
			}
			flusher.Flush()
		}
	}
}
