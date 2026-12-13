package domain

type Traits struct {
	Openness          float64 `json:"openness"`
	Conscientiousness float64 `json:"conscientiousness"`
	Extraversion      float64 `json:"extraversion"`
	Agreeableness     float64 `json:"agreeableness"`
	Neuroticism       float64 `json:"neuroticism"`
}

type Style struct {
	AvgSentenceLen int      `json:"avg_sentence_len"`
	EmojiRate      float64  `json:"emoji_rate"`
	Lowercase      bool     `json:"lowercase"`
	Slang          []string `json:"slang"`
	Aggression     float64  `json:"aggression"`
	Verbose        bool     `json:"verbose"`
}

type Persona struct {
	AccountID       string
	Backstory       string
	Occupation      string
	Age             int
	Traits          Traits
	Stances         map[string]float64
	Goals           []string
	Skills          []string
	Style           Style
	Mood            string
	BaseIntervalMin int
	ModelPref       string
	Temperature     float64
}
