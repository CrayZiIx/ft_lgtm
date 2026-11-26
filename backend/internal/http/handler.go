package http

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"lgtm/internal/service"
)

const maxSource = 64 * 1024
const maxBody = 128 * 1024

func NewServer(handler http.Handler) *http.Server {
	return &http.Server{Addr: ":8080", Handler: handler, ReadTimeout: 10 * time.Second, WriteTimeout: 45 * time.Second, MaxHeaderBytes: 1 << 20}
}

func NewMux(s *service.Service) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /api/v1/execute", func(w http.ResponseWriter, r *http.Request) { execute(w, r, s) })
	return mux
}

func execute(w http.ResponseWriter, r *http.Request, s *service.Service) {
	mediaType, _, mediaErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaErr != nil || mediaType != "application/json" {
		writeJSON(w, 415, &service.Failure{ErrorCode: "unsupported_media_type", Message: "Content-Type must be application/json"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var request struct {
		Code string `json:"code"`
	}
	if err := dec.Decode(&request); err != nil {
		badRequest(w, err)
		return
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		badRequest(w, errors.New("request must contain exactly one JSON object"))
		return
	}
	if strings.TrimSpace(request.Code) == "" || len(request.Code) > maxSource {
		badRequest(w, errors.New("code must be nonempty and at most 64 KiB"))
		return
	}
	response, failure := s.Execute(r.Context(), request.Code)
	if failure != nil {
		if failure.Status == 429 {
			w.Header().Set("Retry-After", "1")
		}
		writeJSON(w, failure.Status, failure)
		return
	}
	writeJSON(w, 200, response)
}

func badRequest(w http.ResponseWriter, err error) {
	writeJSON(w, 400, &service.Failure{ErrorCode: "invalid_request", Message: err.Error()})
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
