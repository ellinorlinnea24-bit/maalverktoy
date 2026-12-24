package main

// api.log: éi line for kvar førespurnad til /api/v1, so ein kan sjaa um
// telefonen naar fram, og kva han fekk til svar. Fili ligg attmed korti:
//
//	2026-12-24T05:48:20.410+01:00 POST /api/v1/log 200 12ms phone-3f9a01bc
//
// Det siste er eit stutt merke av innloggingi, so ein kan skilja tvo
// telefonar. Sjølve teiknet stend aldri der, og ikkje det som stend
// etter «?» heller.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	apiLogSize = 1 << 20 // byte fyrr fili vert bytt; ei gamal vert att
	apiLogPath = 200     // teikn av adressa
)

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

func (l *apiLog) request(r *http.Request, status int, start time.Time) {
	p := r.URL.EscapedPath() // ingen lineskift slepp gjenom
	if len(p) > apiLogPath {
		p = p[:apiLogPath] + "…"
	}
	line := fmt.Sprintf("%s %s %s %d %dms %s\n",
		start.Format("2006-01-02T15:04:05.000Z07:00"), r.Method, p,
		status, time.Since(start).Milliseconds(), sessionMark(r))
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

// sessionMark er «phone-» eller «web-» og aatte teikn av ein hash, eller
// «-» utan innlogging. Hashen er ein annan enn den access hev, so merket
// ikkje kann leidast attende til fili der.
func sessionMark(r *http.Request) string {
	kind := "phone-"
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"),
		"Bearer ")
	if !ok {
		c, err := r.Cookie(cookieName)
		if err != nil {
			return "-"
		}
		kind, token = "web-", c.Value
	}
	h := sha256.Sum256([]byte("api.log\x00" + token))
	return kind + hex.EncodeToString(h[:4])
}
