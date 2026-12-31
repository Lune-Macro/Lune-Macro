//go:build windows

package win

import "testing"

func TestFindRobloxManyTimes(t *testing.T) {
	for i := 0; i < 3000; i++ {
		FindRoblox()
	}
}
