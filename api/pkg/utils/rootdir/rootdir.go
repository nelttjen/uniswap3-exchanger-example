package rootdir

import (
	"path/filepath"
	"runtime"
	"sync"
)

var (
	once sync.Once
	root string
)

func resolve() string {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		return ""
	}
	dir := filepath.Dir(thisFile) // .../api/pkg/utils/rootdir
	for range 4 {
		dir = filepath.Dir(dir)
	}
	return dir
}

func Get() string {
	once.Do(func() {
		root = resolve()
	})
	return root
}

func Path(elem ...string) string {
	return filepath.Join(append([]string{Get()}, elem...)...)
}
