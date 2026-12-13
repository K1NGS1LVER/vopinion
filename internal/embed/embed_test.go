package embed

import (
	"context"
	"math"
	"testing"
)

func TestCosine(t *testing.T) {
	if got := Cosine([]float32{1, 0}, []float32{1, 0}); math.Abs(got-1) > 1e-9 {
		t.Fatalf("identical = %v", got)
	}
	if got := Cosine([]float32{1, 0}, []float32{0, 1}); math.Abs(got) > 1e-9 {
		t.Fatalf("orthogonal = %v", got)
	}
	if got := Cosine([]float32{1, 0}, []float32{-1, 0}); math.Abs(got+1) > 1e-9 {
		t.Fatalf("opposite = %v", got)
	}
	if got := Cosine(nil, []float32{1}); got != 0 {
		t.Fatalf("nil = %v", got)
	}
	if got := Cosine([]float32{1}, []float32{1, 2}); got != 0 {
		t.Fatalf("mismatched dims = %v", got)
	}
	if got := Cosine([]float32{0, 0}, []float32{1, 0}); got != 0 {
		t.Fatalf("zero vector = %v", got)
	}
}

func TestHashEmbeddingNormalised(t *testing.T) {
	h := NewHash(64)
	v, err := h.Embed(context.Background(), "hello world hello")
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	var norm float64
	for _, x := range v {
		norm += float64(x) * float64(x)
	}
	if math.Abs(math.Sqrt(norm)-1) > 1e-6 {
		t.Fatalf("not normalised: norm=%v", math.Sqrt(norm))
	}
}

func TestHashEmbeddingEmptyText(t *testing.T) {
	h := NewHash(8)
	v, err := h.Embed(context.Background(), "")
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	for _, x := range v {
		if x != 0 {
			t.Fatal("empty text should produce a zero vector")
		}
	}
	v2, _ := h.Embed(context.Background(), "")
	if Cosine(v, v2) != 0 {
		t.Fatal("zero vectors have no cosine similarity")
	}
}
