package memo

import (
	"strconv"
	"sync"
	"testing"
)

func TestOf(t *testing.T) {
	n := 0
	f := Of(func(s string) int { n++; return len(s) })
	if f("abc") != 3 || f("abc") != 3 || f("") != 0 || n != 2 {
		t.Error(n)
	}
	for i := range most + 10 {
		f(strconv.Itoa(i))
	}
	if f("abc") != 3 {
		t.Error("wrong after the memory was full")
	}
	g := Of(func(s string) string { return s + "!" })
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for i := range 1000 {
				if k := strconv.Itoa(i); g(k) != k+"!" {
					t.Error(k)
				}
			}
		})
	}
	wg.Wait()
}
