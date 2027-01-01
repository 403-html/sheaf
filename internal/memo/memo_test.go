package memo

import (
	"strconv"
	"sync"
	"testing"
)

func TestOf(t *testing.T) {
	count := 0
	work := Of(func(text string) int { count++; return len(text) })
	first, again := work("abc"), work("abc")
	if first != 3 || again != 3 || work("") != 0 || count != 2 {
		t.Error(count)
	}
	for i := range most + 10 {
		work(strconv.Itoa(i))
	}
	if work("abc") != 3 {
		t.Error("wrong after the memory was full")
	}
	double := Of(func(text string) string { return text + "!" })
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			for i := range 1000 {
				if key := strconv.Itoa(i); double(key) != key+"!" {
					t.Error(key)
				}
			}
		})
	}
	group.Wait()
}
