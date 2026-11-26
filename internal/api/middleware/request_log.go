// Package middleware provides HTTP middleware for Project Center.
package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"project-center/internal/api/dto"
	"project-center/internal/logging"
)

// RequestLogger logs every HTTP request with the correlation id used for
// correlating logs across the service.
func RequestLogger(logger *logging.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := logging.NewRequestID()
			start := time.Now()
			next.ServeHTTP(w, r)
			logger.Info("http_request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.String("request_id", id),
				slog.Duration("duration", time.Since(start)),
			)
		})
	}
}

// Recovery converts panics into the unified error response so a single bad
// handler never leaves the client with an HTML 500 page.
func Recovery(logger *logging.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger.Error("panic_recovered",
						slog.String("request_id", logging.NewRequestID()),
						slog.Any("panic", rec),
					)
					dto.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务内部错误")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
