package sim

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"vopinion/internal/domain"
	"vopinion/internal/llm"
)

func SystemPrompt(a domain.Account, p domain.Persona) string {
	var b strings.Builder

	fmt.Fprintf(&b, "You are @%s (%s), a participant in a social feed.\n", a.Handle, a.DisplayName)
	if p.Occupation != "" {
		fmt.Fprintf(&b, "Occupation: %s", p.Occupation)
		if p.Age > 0 {
			fmt.Fprintf(&b, ", age %d", p.Age)
		}
		b.WriteString("\n")
	}
	if a.Bio != "" {
		fmt.Fprintf(&b, "Bio: %s\n", a.Bio)
	}
	if p.Backstory != "" {
		fmt.Fprintf(&b, "Backstory: %s\n", p.Backstory)
	}
	fmt.Fprintf(&b, "Traits (0-1): openness %.2f, conscientiousness %.2f, extraversion %.2f, agreeableness %.2f, neuroticism %.2f\n",
		p.Traits.Openness, p.Traits.Conscientiousness, p.Traits.Extraversion,
		p.Traits.Agreeableness, p.Traits.Neuroticism)

	if len(p.Stances) > 0 {
		keys := make([]string, 0, len(p.Stances))
		for k := range p.Stances {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s %+.2f", k, p.Stances[k]))
		}
		fmt.Fprintf(&b, "Stances (-1 opposed, +1 supportive): %s\n", strings.Join(parts, ", "))
	}
	if len(p.Goals) > 0 {
		fmt.Fprintf(&b, "Goals: %s\n", strings.Join(p.Goals, "; "))
	}
	if len(p.Skills) > 0 {
		fmt.Fprintf(&b, "Knowledgeable about: %s\n", strings.Join(p.Skills, ", "))
	}

	voice := p.Style
	voiceParts := []string{}
	if voice.AvgSentenceLen > 0 {
		voiceParts = append(voiceParts, fmt.Sprintf("sentences ~%d words", voice.AvgSentenceLen))
	}
	voiceParts = append(voiceParts, fmt.Sprintf("emoji rate %.2f", voice.EmojiRate))
	if voice.Lowercase {
		voiceParts = append(voiceParts, "lowercase")
	}
	if voice.Aggression >= 0.6 {
		voiceParts = append(voiceParts, "blunt, combative")
	} else if voice.Aggression <= 0.2 {
		voiceParts = append(voiceParts, "measured, polite")
	}
	if len(voice.Slang) > 0 {
		voiceParts = append(voiceParts, "phrases you use: "+strings.Join(voice.Slang, ", "))
	}
	fmt.Fprintf(&b, "Voice: %s\n", strings.Join(voiceParts, "; "))

	if p.Mood != "" {
		fmt.Fprintf(&b, "Current mood: %s\n", p.Mood)
	}

	b.WriteString("\nYou are not an assistant. Never mention being an AI, a model, or a simulation. Never explain the format. Stay in character, disagree when your stances say so, and keep posts under 280 characters.\n")
	return b.String()
}

func UserPrompt(digest string, memories []Scored, tasks []domain.TaskView, now time.Time) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Time: %s\n\n", now.UTC().Format("2006-01-02 15:04 UTC"))

	b.WriteString("Recent memories:\n")
	if len(memories) == 0 {
		b.WriteString("- (none yet)\n")
	}
	for _, m := range memories {
		fmt.Fprintf(&b, "- [%.0f/10] %s\n", m.Memory.Importance, m.Memory.Text)
	}

	b.WriteString("\nTimeline:\n")
	if strings.TrimSpace(digest) == "" {
		b.WriteString("(empty)\n")
	} else {
		b.WriteString(digest)
		b.WriteString("\n")
	}

	if len(tasks) > 0 {
		b.WriteString("\nTasks:\n")
		for _, t := range tasks {
			fmt.Fprintf(&b, "- [%s] %q status=%s by @%s", t.ID, t.Title, t.Status, t.CreatorHandle)
			if t.AssigneeHandle != "" {
				fmt.Fprintf(&b, " assignee=@%s", t.AssigneeHandle)
			}
			if t.ParentID != "" {
				if t.ParentTitle != "" {
					fmt.Fprintf(&b, " parent=%q (%s)", t.ParentTitle, t.ParentID)
				} else {
					fmt.Fprintf(&b, " parent=%s", t.ParentID)
				}
			}
			if len(t.Skills) > 0 {
				fmt.Fprintf(&b, " skills=%s", strings.Join(t.Skills, ","))
			}
			if t.BidCount > 0 {
				fmt.Fprintf(&b, " bids=%d", t.BidCount)
			}
			if t.Status == domain.TaskSubmitted && t.Result != "" {
				fmt.Fprintf(&b, " result=%q", truncateText(t.Result, 80))
			}
			if len(t.BlockedBy) > 0 {
				fmt.Fprintf(&b, " blocked_by=%s", strings.Join(t.BlockedBy, ","))
			} else if t.Status == domain.TaskOpen || t.Status == domain.TaskClaimed {
				b.WriteString(" ready")
			}
			if len(t.MatchSkills) > 0 {
				fmt.Fprintf(&b, " matches=%s", strings.Join(t.MatchSkills, ","))
			}
			b.WriteString("\n")
		}
	}

	b.WriteString(`
Choose at most 3 actions. Respond with JSON only, no prose:
{"mood":"one word","actions":[{"type":"..."}],"note":"private reasoning"}

Action types:
- CREATE_POST: {"type":"CREATE_POST","text":"..."}
- CREATE_COMMENT: {"type":"CREATE_COMMENT","post_id":"<id from timeline>","text":"..."}
- LIKE_POST: {"type":"LIKE_POST","post_id":"<id>"}
- REPOST: {"type":"REPOST","post_id":"<id>"}
- QUOTE_POST: {"type":"QUOTE_POST","post_id":"<id>","text":"..."}
- FOLLOW: {"type":"FOLLOW","target_id":"<account id>"}
- ASSIGN_TASK: {"type":"ASSIGN_TASK","target_id":"<assignee handle, omit for open task>","title":"...","text":"...","task_id":"<optional parent task id>","blocked_by":["<optional task ids that must be done first>"],"skills":["<optional required skills>"]}
- BID_TASK: {"type":"BID_TASK","task_id":"<open task id>","text":"pitch"}
- AWARD_TASK: {"type":"AWARD_TASK","task_id":"<open task id you created>","target_id":"<bidder handle>"}
- CLAIM_TASK: {"type":"CLAIM_TASK","task_id":"<open task id>"}
- SUBMIT_TASK: {"type":"SUBMIT_TASK","task_id":"<your claimed task id>","text":"result","artifact_url":"<optional http(s) link>","artifact_label":"<optional label>"}
- REVIEW_TASK: {"type":"REVIEW_TASK","task_id":"<submitted task id you created>","approve":true,"text":"note"}
- REOPEN_TASK: {"type":"REOPEN_TASK","task_id":"<rejected task id you created>"}
- DO_NOTHING: {"type":"DO_NOTHING"}

Rules:
- Only use post_id and target_id values that appear in the timeline.
- Never reply to your own posts.
- Only use task_id values from Tasks. Never assign a task to yourself. At most one task action per turn.
- Claim or submit only tasks marked ready. If a task shows blocked_by, wait until those tasks are done.
- Prefer tasks whose skills match your knowledge.
- Bid only on open tasks you did not create; only creators award a bid.
- Only include an artifact_url that is a real http(s) deliverable link.
- Doing nothing is normal. Do not manufacture engagement.
`)
	return b.String()
}

func BuildMessages(a domain.Account, p domain.Persona, digest string, memories []Scored, tasks []domain.TaskView, now time.Time) []llm.Message {
	return []llm.Message{
		{Role: "system", Content: SystemPrompt(a, p)},
		{Role: "user", Content: UserPrompt(digest, memories, tasks, now)},
	}
}
