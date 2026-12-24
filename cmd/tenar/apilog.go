package main

// api.log: éi line for kvar førespurnad til /api/v1, so ein kan sjaa um
// telefonen naar fram, og kva han fekk til svar. Fili ligg attmed korti:
//
//	2026-12-24T05:48:20+01:00 /api/v1/books/{fil} 200
//
// Tidi, vegen og statusen, og ikkje noko meir. Vegen er mynsteret, so
// korkje bøker, ord eller kven som spurde, stend der. Kom førespurnaden
// ikkje fram til nokon veg, stend det berre «/api/v1/».

import (
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// apiLogSize er byte fyrr fili vert bytt; ei gamal vert att.
const apiLogSize = 1 << 20

type apiLog struct {
	sync.Mutex
	path string
	max  int64
	file *os.File
	size int64
}

func newAPILog(path string) *apiLog {
	return &apiLog{path: path, max: apiLogSize}
}

func (l *apiLog) request(pattern string, status int, at time.Time) {
	// «GET /api/v1/library»: metoden stend fyre vegen.
	_, path, ok := strings.Cut(pattern, " ")
	if !ok || !strings.HasPrefix(path, apiPrefix) {
		path = apiPrefix
	}
	line := fmt.Sprintf("%s %s %d\n", at.Format(time.RFC3339), path,
		status)
	if err := l.write(line); err != nil {
		log.Printf("api.log: %v", err)
	}
}

func (l *apiLog) write(line string) error {
	l.Lock()
	defer l.Unlock()
	if l.file != nil && l.size+int64(len(line)) > l.max {
		l.file.Close()
		l.file = nil
		if err := os.Rename(l.path, l.path+".1"); err != nil {
			return err
		}
	}
	if l.file == nil {
		f, err := os.OpenFile(l.path,
			os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		l.file, l.size = f, 0
		if st, err := f.Stat(); err == nil {
			l.size = st.Size()
		}
	}
	n, err := l.file.WriteString(line)
	l.size += int64(n)
	return err
}
