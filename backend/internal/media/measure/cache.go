package measure

import (
	"os"
	"sync"
	"time"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
)

// maxCached bounds the measurements remembered; the map is emptied when it is full.
const maxCached = 4096

// key is one measured range of one state of a file.
type key struct {
	ffmpeg, path string
	size         int64
	modified     time.Time
	start, end   float64
}

// cache remembers what Range measured: a Take does not change, and every run of the Editor Judge and every Re-edit asks
// about the same ranges again.
var cache = struct {
	sync.Mutex
	m map[key]editfx.Measure
}{m: map[key]editfx.Measure{}}

func cacheKey(ffmpeg, path string, start, end float64) (key, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return key{}, false
	}
	return key{ffmpeg: ffmpeg, path: path, size: st.Size(), modified: st.ModTime(), start: start, end: end}, true
}

func cached(k key) (editfx.Measure, bool) {
	cache.Lock()
	defer cache.Unlock()
	m, ok := cache.m[k]
	return m, ok
}

func remember(k key, m editfx.Measure) {
	cache.Lock()
	defer cache.Unlock()
	if len(cache.m) >= maxCached {
		clear(cache.m)
	}
	cache.m[k] = m
}
