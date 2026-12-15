package behave

import (
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// step is a minimal Action: it logs desc and runs do, if set.
type step struct {
	desc string
	do   func()
}

func (s step) String(any) string { return s.desc }

func (s step) Do(res any) any {
	if s.do != nil {
		s.do()
	}
	return res
}

// captureStdout returns everything written to os.Stdout while f runs.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan string)
	go func() {
		var sb strings.Builder
		_, _ = io.Copy(&sb, r)
		_ = r.Close()
		done <- sb.String()
	}()

	stdout := os.Stdout
	os.Stdout = w
	func() {
		defer func() {
			os.Stdout = stdout
			_ = w.Close()
		}()
		f()
	}()

	return <-done
}

func TestDoSequentialOutputFormat(t *testing.T) {
	prefix = ""
	t.Cleanup(func() { prefix = "" })

	out := captureStdout(t, func() {
		ok := Do(
			step{desc: "Given a step"},
			nil,
			step{desc: "When a step\nspans two lines"},
			Then_do("a nested scenario runs", func() {
				Do(
					step{desc: "Given an inner step"},
					Then_check_that("the inner check holds", func() bool { return true }),
				)
			}),
			step{desc: "Then a last step"},
		)
		if !ok {
			t.Error("Do returned false for passing steps")
		}

		ok = Do(
			step{desc: "Given a step"},
			Then_check_that("one equals two", func() bool { return false }),
			step{desc: "Then this step never runs"},
		)
		if ok {
			t.Error("Do returned true for a failing step")
		}

		// A failed step leaves the indentation one level deeper for the
		// calls that follow. This pins today's output; it is not a goal.
		Do(step{desc: "Given a step after a failure"})
	})

	want := "\n" +
		"  (1) Given a step\n" +
		"\n" +
		"  (3) When a step\n" +
		"  spans two lines\n" +
		"\n" +
		"  (4) Then we do: \n" +
		"    a nested scenario runs\n" +
		"  \n" +
		"\n" +
		"    (1) Given an inner step\n" +
		"\n" +
		"    (2) Then we check that: \n" +
		"      the inner check holds\n" +
		"    \n" +
		"\n" +
		"  (5) Then a last step\n" +
		"\n" +
		"  (1) Given a step\n" +
		"\n" +
		"  (2) Then we check that: \n" +
		"    one equals two\n" +
		"  \n" +
		"\n" +
		"  FAILED: check for 'one equals two' failed\n" +
		"\n" +
		"    (1) Given a step after a failure\n"

	if out != want {
		t.Errorf("output changed\n got: %q\nwant: %q", out, want)
	}
}

func TestDoConcurrentNested(t *testing.T) {
	prefix = ""
	t.Cleanup(func() { prefix = "" })

	const (
		goroutines = 32
		rounds     = 50
	)

	lines := []string{
		"(1) Given an outer step",
		"(2) When a step runs nested steps",
		"(1) Given an inner step",
		"(2) Then another inner step",
		"(3) Then a last outer step",
	}

	var failed int64
	out := captureStdout(t, func() {
		var wg sync.WaitGroup
		for g := 0; g < goroutines; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for r := 0; r < rounds; r++ {
					ok := Do(
						step{desc: "Given an outer step"},
						step{desc: "When a step runs nested steps", do: func() {
							if !Do(
								step{desc: "Given an inner step"},
								step{desc: "Then another inner step"},
							) {
								panic("nested Do failed")
							}
						}},
						step{desc: "Then a last outer step"},
					)
					if !ok {
						atomic.AddInt64(&failed, 1)
					}
				}
			}()
		}
		wg.Wait()
	})

	if failed != 0 {
		t.Errorf("Do returned false %d times out of %d", failed, goroutines*rounds)
	}

	counts := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimLeft(line, " "); line != "" {
			counts[line]++
		}
	}
	for _, line := range lines {
		if counts[line] != goroutines*rounds {
			t.Errorf("logged %q %d times, want %d", line, counts[line], goroutines*rounds)
		}
		delete(counts, line)
	}
	for line, n := range counts {
		t.Errorf("unexpected line %q logged %d times", line, n)
	}

	after := captureStdout(t, func() { Do(step{desc: "Given a later step"}) })
	if want := "\n  (1) Given a later step\n"; after != want {
		t.Errorf("indentation after concurrent calls\n got: %q\nwant: %q", after, want)
	}
}
