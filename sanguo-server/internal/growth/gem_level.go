package growth

import (
	"strconv"
	"strings"
)

// GemLevel returns a level only for a hero jade template in the loaded catalog.
func (b *Baker) GemLevel(template string) int {
	if b == nil {
		return 0
	}
	if _, valid := b.gems[template]; !valid {
		return 0
	}
	suffix := strings.LastIndexByte(template, '_')
	if suffix < 0 {
		return 0
	}
	level, err := strconv.Atoi(template[suffix+1:])
	if err != nil || level <= 0 {
		return 0
	}
	return level
}
