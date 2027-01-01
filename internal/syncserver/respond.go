package syncserver

import (
	"encoding/json"
	"net/http"
)

const (
	headerCache       = "Cache-Control"
	headerContentType = "Content-Type"
	noStore           = "no-store"
	typeJSON          = "application/json"
	typeSealed        = "application/octet-stream"
	typeHTML          = "text/html; charset=utf-8"
)

func respondJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set(headerContentType, typeJSON)
	writer.Header().Set(headerCache, noStore)
	writer.WriteHeader(status)
	json.NewEncoder(writer).Encode(body)
}

func respondError(writer http.ResponseWriter, status int, message string) {
	respondJSON(writer, status, map[string]string{"error": message})
}
