package main

import (
    "bufio"
    "context"
    "encoding/json"
    "fmt"
    "log"
    "net/http"
    "os"
    "os/exec"
    "sync"
    "time"

    "github.com/gorilla/mux"
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promhttp"
    "go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
    "go.opentelemetry.io/otel"
    "go.opentelemetry.io/otel/exporters/jaeger"
    sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

var (
    activeRequests = prometheus.NewGauge(prometheus.GaugeOpts{
        Name: "genai_app_active_requests",
        Help: "Active chat requests",
    })
    totalRequests = prometheus.NewCounter(prometheus.CounterOpts{
        Name: "genai_app_total_requests",
        Help: "Total chat requests",
    })
)

func init() {
    prometheus.MustRegister(activeRequests, totalRequests)
}

type StreamHub struct {
    mu      sync.Mutex
    clients map[string]chan string
}

func NewHub() *StreamHub {
    return &StreamHub{
        clients: map[string]chan string{},
    }
}
func (h *StreamHub) Create(id string) chan string {
    h.mu.Lock()
    defer h.mu.Unlock()
    ch := make(chan string, 100)
    h.clients[id] = ch
    return ch
}
func (h *StreamHub) Get(id string) (chan string, bool) {
    h.mu.Lock()
    defer h.mu.Unlock()
    ch, ok := h.clients[id]
    return ch, ok
}
func (h *StreamHub) Close(id string) {
    h.mu.Lock()
    defer h.mu.Unlock()
    if ch, ok := h.clients[id]; ok {
        close(ch)
        delete(h.clients, id)
    }
}

func main() {
    // tracing
    exp, err := jaeger.New(jaeger.WithCollectorEndpoint(jaeger.WithEndpoint("http://jaeger:14268/api/traces"),))
    if err == nil {
        tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exp))
        otel.SetTracerProvider(tp)
        defer tp.Shutdown(context.Background())
    } else {
        log.Println("jaeger exporter init error:", err)
    }

    r := mux.NewRouter()
    hub := NewHub()

    // metrics endpoint (for Prometheus)
    http.Handle("/metrics", promhttp.Handler())

    api := r.PathPrefix("/api").Subrouter()
    api.Handle("/health", otelhttp.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        w.Write([]byte(`{"status":"ok"}`))
    }), "Health")).Methods("GET")

    api.Handle("/model", otelhttp.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        model := os.Getenv("MODEL_NAME")
        if model == "" {
            model = "unknown"
        }
        json.NewEncoder(w).Encode(map[string]string{"model": model})
    }), "ModelInfo")).Methods("GET")

    api.Handle("/chat", otelhttp.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        type req struct {
            Prompt string ` + "`json:"prompt"`" + `
        }
        var q req
        if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
            http.Error(w, "bad request", http.StatusBadRequest)
            return
        }
        id := fmt.Sprintf("%d", time.Now().UnixNano())
        ch := hub.Create(id)

        // spawn model run in goroutine
        go func(prompt string, id string, out chan string) {
            activeRequests.Inc()
            totalRequests.Inc()
            defer func() {
                activeRequests.Dec()
                hub.Close(id)
            }()

            modelName := os.Getenv("MODEL_NAME")
            if modelName == "" {
                modelName = "ai/llama3.2:1B-Q8_0"
            }

            ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
            defer cancel()

            cmd := exec.CommandContext(ctx, "docker", "model", "run", modelName, "--chat", "--prompt", prompt)
            stdout, _ := cmd.StdoutPipe()
            stderr, _ := cmd.StderrPipe()

            if err := cmd.Start(); err != nil {
                out <- fmt.Sprintf("[error] failed to start model: %v", err)
                return
            }

            scanner := bufio.NewScanner(stdout)
            for scanner.Scan() {
                line := scanner.Text()
                out <- line
            }
            errBuf := bufio.NewScanner(stderr)
            for errBuf.Scan() {
                out <- "[stderr] " + errBuf.Text()
            }
            cmd.Wait()
            out <- "__STREAM_DONE__"
        }(q.Prompt, id, ch)

        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(202)
        json.NewEncoder(w).Encode(map[string]string{"id": id})
    }), "StartChat")).Methods("POST")

    api.Handle("/stream/{id}", otelhttp.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        vars := mux.Vars(r)
        id := vars["id"]
        ch, ok := hub.Get(id)
        if !ok {
            http.Error(w, "stream not found", http.StatusNotFound)
            return
        }
        flusher, ok := w.(http.Flusher)
        if !ok {
            http.Error(w, "streaming unsupported", http.StatusInternalServerError)
            return
        }
        w.Header().Set("Content-Type", "text/event-stream")
        w.Header().Set("Cache-Control", "no-cache")
        w.Header().Set("Connection", "keep-alive")

        ctx := r.Context()
        for {
            select {
            case <-ctx.Done():
                return
            case msg, ok := <-ch:
                if !ok {
                    return
                }
                if msg == "__STREAM_DONE__" {
                    fmt.Fprintf(w, "event: done\ndata: {}\n\n")
                    flusher.Flush()
                    return
                }
                fmt.Fprintf(w, "data: %s\n\n", msg)
                flusher.Flush()
            }
        }
    }), "Stream")).Methods("GET")

    go func() {
        log.Println("prom metrics on :9090")
        http.ListenAndServe(":9090", nil)
    }()

    srv := &http.Server{
        Addr:    ":8080",
        Handler: r,
    }
    log.Println("API listening on :8080")
    if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
        log.Fatal(err)
    }
}
