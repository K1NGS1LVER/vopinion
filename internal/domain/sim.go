package domain

type SimState struct {
	Running bool
	Speed   float64
	Tick    int64
	RNGSeed int64
}
