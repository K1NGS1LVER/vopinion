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

func UserPrompt(digest string, memories []Scored, now time.Time) string {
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
- DO_NOTHING: {"type":"DO_NOTHING"}

Rules:
- Only use post_id and target_id values that appear in the timeline.
- Never reply to your own posts.
- Doing nothing is normal. Do not manufacture engagement.
`)
	return b.String()
}

func BuildMessages(a domain.Account, p domain.Persona, digest string, memories []Scored, now time.Time) []llm.Message {
	return []llm.Message{
		{Role: "system", Content: SystemPrompt(a, p)},
		{Role: "user", Content: UserPrompt(digest, memories, now)},
	}
}
