// Package behave as part of project https://github.com/sofmon/behave
// Use of this source code is governed by MIT license that can be found in the LICENSE file.
package behave

import (
	"fmt"
	"strings"
	"sync"
)

// Action to be performed, usually starts with
// Given... - we set specific state upfront
// When... - we perform an action
// Then.. - we check for specific result
type Action interface {
	String(any) string
	Do(any) any
}

// JSONResult is a result that can be read as JSON object
type JSONResult interface {
	JSON() []byte
}

const (
	prefixSeparator = "  "
)

var (
	// prefixMu guards prefix, as Do may be called from several goroutines.
	prefixMu sync.Mutex
	prefix   = ""
)

// Do set of actions and indicate success
func Do(acts ...Action) (ok bool) {

	ok = true

	var res any
	for i, act := range acts {

		if act == nil {
			continue
		}

		func() {

			defer func() {
				recErr := recover()
				if recErr != nil {
					prefixLogf(fmt.Sprintf("FAILED: %v", recErr))
					ok = false
				}
			}()

			increasePrefix()
			prefixLogf("(%d) %s", i+1, act.String(res))
			res = act.Do(res)
			decreasePrefix()

		}()

		if !ok {
			return false
		}

	}

	return ok
}

func increasePrefix() {
	prefixMu.Lock()
	defer prefixMu.Unlock()
	prefix += prefixSeparator
}

func decreasePrefix() {
	prefixMu.Lock()
	defer prefixMu.Unlock()
	// Do calls this inside its recover, so a panic here would fail the step.
	if len(prefix) >= len(prefixSeparator) {
		prefix = prefix[:len(prefix)-len(prefixSeparator)]
	}
}

func prefixLogf(msg string, args ...any) {
	prefixMu.Lock()
	p := prefix
	prefixMu.Unlock()

	msg = fmt.Sprintf(msg, args...)
	msg = "\n" + p + strings.Replace(msg, "\n", "\n"+p, -1)
	fmt.Println(msg)
}
