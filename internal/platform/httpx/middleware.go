package httpx

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/limnova/lim-tools-backend/internal/platform/logging"
)

const requestIDHeader = "X-Request-ID"

// Logger returns the request logger. Code outside the HTTP layer can use
// logging.FromContext with the same context.
func Logger(ctx context.Context) *slog.Logger {
	return logging.FromContext(ctx)
}

func Middleware(logger *slog.Logger, handler http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		Problem{Status: http.StatusForbidden, Detail: "不允许跨站写入"}.write(w, r)
	}))
	next := protection.Handler(handler)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := rand.Text()
		w.Header().Set(requestIDHeader, requestID)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		log := logger.With("request_id", requestID, "method", r.Method)
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		resp := &recorder{ResponseWriter: w}
		ctx = context.WithValue(ctx, failureKey{}, &resp.failure)
		r = r.WithContext(logging.WithLogger(ctx, log))
		defer resp.finish(r, start)
		next.ServeHTTP(resp, r)
	})
}

// Only the handler goroutine writes the response and its failure metadata.
type failureKey struct{}
type failure struct {
	problemType string
	cause       error
}

type recorder struct {
	http.ResponseWriter
	status  int
	bytes   int
	failure failure
	stack   []byte
	aborted bool
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *recorder) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *recorder) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	if err != nil {
		w.aborted = true
		w.failure.cause = err
	}
	return n, err
}

func (w *recorder) finish(r *http.Request, start time.Time) {
	cause := recover()
	if cause == http.ErrAbortHandler {
		w.aborted = true
	} else if cause != nil {
		w.stack = debug.Stack()
		if w.status == 0 {
			internalError(nil).write(w, r)
		} else {
			// Headers have already been sent. Never append a second response.
			w.aborted = true
		}
	}
	if w.status == 0 && !w.aborted {
		w.status = http.StatusOK
	}
	if r.Method == http.MethodHead {
		// net/http reports the length of the equivalent GET but sends no body.
		w.bytes = 0
	}
	w.logRequest(r, time.Since(start))
	if cause != nil && w.aborted {
		panic(http.ErrAbortHandler)
	}
}

func (w *recorder) logRequest(r *http.Request, elapsed time.Duration) {
	level := slog.LevelInfo
	switch {
	case len(w.stack) > 0 || w.status >= 500:
		level = slog.LevelError
	case w.status >= 400 || w.aborted:
		level = slog.LevelWarn
	}
	attrs := []slog.Attr{
		slog.String("route", r.Pattern),
		slog.Int("status", w.status),
		slog.Int("response_bytes", w.bytes),
		slog.Float64("duration_ms", float64(elapsed.Microseconds())/1000),
	}
	if w.failure.problemType != "" {
		attrs = append(attrs, slog.String("problem_type", w.failure.problemType))
	}
	if w.aborted {
		attrs = append(attrs, slog.Bool("aborted", true))
	}
	if len(w.stack) != 0 {
		attrs = append(attrs, slog.String("error_type", "panic"), slog.String("stack", string(w.stack)))
	} else if w.failure.cause != nil {
		attrs = append(attrs, slog.String("error_type", logging.ErrorType(w.failure.cause)))
	}
	Logger(r.Context()).LogAttrs(r.Context(), level, "http request", attrs...)
}
