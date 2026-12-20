package server

import (
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
)

// Only compress public content. Admin HTML contains session-bound form tokens.
func writePublicBody(w http.ResponseWriter, r *http.Request, body []byte, etag string) {
	h := w.Header()
	h.Add("Vary", "Accept-Encoding")
	compress := len(body) >= 1024 && encodingQuality(r.Header.Get("Accept-Encoding"), "gzip") > 0
	if etag != "" {
		if compress {
			etag = strings.TrimSuffix(etag, `"`) + `-gz"`
		}
		h.Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	if !compress {
		_, _ = w.Write(body)
		return
	}
	h.Set("Content-Encoding", "gzip")
	writer, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	_, _ = writer.Write(body)
	_ = writer.Close()
}

func encodingQuality(header, name string) float64 {
	for _, part := range strings.Split(header, ",") {
		token, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(token), name) {
			continue
		}
		if params == "" {
			return 1
		}
		key, value, ok := strings.Cut(strings.TrimSpace(params), "=")
		q, err := strconv.ParseFloat(value, 64)
		if ok && key == "q" && err == nil && q >= 0 && q <= 1 {
			return q
		}
	}
	return 0
}
