package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/origamiking3612/home-tv-cec-api/internal/cec"
	"github.com/origamiking3612/home-tv-cec-api/internal/controller"
	"golang.org/x/time/rate"
)

type Control interface {
	Select(context.Context, int) error
	Power(context.Context, bool) error
	Status() controller.Status
}

type API struct {
	control      Control
	token        [32]byte
	labels       [3]string
	timeout      time.Duration
	authLimit    *rate.Limiter
	commandLimit *rate.Limiter
}

func New(control Control, token string, labels [3]string, timeout time.Duration) http.Handler {
	a := &API{
		control:      control,
		token:        sha256.Sum256([]byte(token)),
		labels:       labels,
		timeout:      timeout,
		authLimit:    rate.NewLimiter(rate.Every(time.Second), 20),
		commandLimit: rate.NewLimiter(rate.Every(2*time.Second), 2),
	}
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recoverer)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 1024)
			next.ServeHTTP(w, r)
		})
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusNotFound, "not_found", "Not found")
	})
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if !a.control.Status().AdapterReady {
			fail(w, http.StatusServiceUnavailable, "adapter_unavailable", "CEC adapter unavailable")
			return
		}
		write(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	r.Group(func(r chi.Router) {
		r.Use(a.auth)
		r.Get("/inputs", a.inputs)
		r.Get("/status", func(w http.ResponseWriter, r *http.Request) {
			write(w, http.StatusOK, a.control.Status())
		})
		r.Post("/input/{id}", a.selectInput)
		r.Post("/power/on", a.power(true))
		r.Post("/power/off", a.power(false))
		for _, p := range []string{"/volume/up", "/volume/down", "/volume/mute"} {
			r.Post(p, func(w http.ResponseWriter, r *http.Request) {
				fail(w, http.StatusNotImplemented, "not_implemented", "Control has not been validated")
			})
		}
	})
	return r
}

func (a *API) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.authLimit.Allow() {
			w.Header().Set("Retry-After", "1")
			fail(w, http.StatusTooManyRequests, "rate_limited", "Too many requests")
			return
		}
		h := r.Header.Get("Authorization")
		if !strings.HasPrefix(h, "Bearer ") {
			fail(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
			return
		}
		candidate := sha256.Sum256([]byte(strings.TrimPrefix(h, "Bearer ")))
		if subtle.ConstantTimeCompare(candidate[:], a.token[:]) != 1 {
			fail(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code, message string) {
	write(w, status, map[string]string{"code": code, "message": message})
}

func (a *API) inputs(w http.ResponseWriter, r *http.Request) {
	type input struct {
		ID    int    `json:"id"`
		Label string `json:"label"`
	}
	values := make([]input, 3)
	for i, label := range a.labels {
		values[i] = input{ID: i + 1, Label: label}
	}
	write(w, http.StatusOK, values)
}

func (a *API) selectInput(w http.ResponseWriter, r *http.Request) {
	raw := chi.URLParam(r, "id")
	id, err := strconv.Atoi(raw)
	if err != nil || id < 1 || id > 3 || raw != strconv.Itoa(id) {
		fail(w, http.StatusBadRequest, "invalid_input", "Input must be 1, 2, or 3")
		return
	}
	a.command(w, r, map[string]any{
		"command":        "input.select",
		"requestedInput": id,
		"result":         "sent",
		"verified":       false,
	}, func(ctx context.Context) error {
		return a.control.Select(ctx, id)
	})
}

func (a *API) power(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		operation := "power.off"
		if on {
			operation = "power.on"
		}
		a.command(w, r, map[string]any{
			"command":  operation,
			"result":   "sent",
			"verified": false,
		}, func(ctx context.Context) error {
			return a.control.Power(ctx, on)
		})
	}
}

func (a *API) command(w http.ResponseWriter, r *http.Request, response any, send func(context.Context) error) {
	if !a.commandLimit.Allow() {
		w.Header().Set("Retry-After", "2")
		fail(w, http.StatusTooManyRequests, "rate_limited", "Too many commands")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), a.timeout)
	defer cancel()
	err := send(ctx)
	switch {
	case err == nil:
		write(w, http.StatusOK, response)
	case errors.Is(err, controller.ErrBusy):
		fail(w, http.StatusTooManyRequests, "controller_busy", "CEC controller is busy")
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		fail(w, http.StatusGatewayTimeout, "command_timeout", "CEC command timed out; outcome may be unknown")
	case errors.Is(err, cec.ErrUnavailable):
		fail(w, http.StatusServiceUnavailable, "adapter_unavailable", "CEC adapter unavailable")
	default:
		fail(w, http.StatusBadGateway, "transmission_failed", "CEC transmission failed")
	}
}
