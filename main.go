package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fatih/color"
)

// ChaosProfile defines the probabilities and values for chaos injection
type ChaosProfile struct {
	LatencyChance int `json:"latency_chance"`
	LatencyMs     int `json:"latency_ms"`
	ErrorChance   int `json:"error_chance"`
	TimeoutChance int `json:"timeout_chance"`
}

// RouteConfig maps a specific path prefix to a ChaosProfile
type RouteConfig struct {
	Path string `json:"path"`
	ChaosProfile
}

// MonkeyConfig represents the entire proxy configuration
type MonkeyConfig struct {
	TargetURL   string        `json:"target_url"`
	ListenPort  string        `json:"listen_port"`
	CorsEnabled bool          `json:"cors_enabled"`
	GlobalChaos ChaosProfile  `json:"global_chaos"`
	Routes      []RouteConfig `json:"routes"`
}

// AppState holds the thread-safe configuration
type AppState struct {
	mu     sync.RWMutex
	Config MonkeyConfig
}

func (s *AppState) GetConfig() MonkeyConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Config
}

func (s *AppState) UpdateConfig(newCfg MonkeyConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Config = newCfg
}

var state = &AppState{}

// Log color definitions
var (
	cSuccess = color.New(color.FgGreen).PrintfFunc()
	cDelay   = color.New(color.FgYellow).PrintfFunc()
	cError   = color.New(color.FgRed).PrintfFunc()
	cInfo    = color.New(color.FgCyan).PrintfFunc()
)

// ChaosMiddleware handles CORS, Admin API, Routing, and Chaos Injection
func ChaosMiddleware() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := state.GetConfig()

		// 1. CORS Injection
		if cfg.CorsEnabled {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH")
			w.Header().Set("Access-Control-Allow-Headers", "*")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}

		// 2. Admin API
		if r.URL.Path == "/__monkey/config" {
			if r.Method == http.MethodGet {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(cfg)
				return
			} else if r.Method == http.MethodPost {
				var newCfg MonkeyConfig
				if err := json.NewDecoder(r.Body).Decode(&newCfg); err != nil {
					http.Error(w, "Invalid JSON", http.StatusBadRequest)
					return
				}
				state.UpdateConfig(newCfg)
				cInfo("🔄 [ADMIN API] Configuration updated dynamically via API\n")
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"status": "configuration updated"}`))
				return
			}
		}

		// 3. Header Overrides (Precise Control)
		if delayStr := r.Header.Get("X-Chaos-Delay"); delayStr != "" {
			if delayMs, err := strconv.Atoi(delayStr); err == nil {
				cDelay("🎯 [HEADER OVERRIDE] Forced delay of %dms for: %s\n", delayMs, r.URL.Path)
				time.Sleep(time.Duration(delayMs) * time.Millisecond)
				proxyRequest(w, r, cfg.TargetURL)
				return
			}
		}
		if errStr := r.Header.Get("X-Chaos-Error"); errStr != "" {
			if errCode, err := strconv.Atoi(errStr); err == nil {
				cError("🎯 [HEADER OVERRIDE] Forced error %d for: %s\n", errCode, r.URL.Path)
				http.Error(w, "Chaos Proxy: Forced Header Error", errCode)
				return
			}
		}

		// 4. Route Matching
		profile := cfg.GlobalChaos
		isSpecificRoute := false
		for _, route := range cfg.Routes {
			if strings.HasPrefix(r.URL.Path, route.Path) {
				profile = route.ChaosProfile
				isSpecificRoute = true
				break
			}
		}

		// 5. Apply Chaos
		roll := rand.Intn(100)

		if roll < profile.ErrorChance {
			cError("💥 [CHAOS] 500 Error for: %s (Specific Route: %v)\n", r.URL.Path, isSpecificRoute)
			http.Error(w, "Chaos Proxy Interception", http.StatusInternalServerError)
			return
		}

		if roll < profile.ErrorChance+profile.TimeoutChance {
			cError("🔌 [CHAOS] 504 Timeout for: %s (Specific Route: %v)\n", r.URL.Path, isSpecificRoute)
			// Simulate a timeout delay
			time.Sleep(10 * time.Second)
			http.Error(w, "Gateway Timeout", http.StatusGatewayTimeout)
			return
		}

		if roll < profile.ErrorChance+profile.TimeoutChance+profile.LatencyChance {
			cDelay("⏳ [CHAOS] Delay of %dms for: %s (Specific Route: %v)\n", profile.LatencyMs, r.URL.Path, isSpecificRoute)
			time.Sleep(time.Duration(profile.LatencyMs) * time.Millisecond)
		} else {
			cSuccess("✅ [OK] Forwarding: %s\n", r.URL.Path)
		}

		// Forward traffic
		proxyRequest(w, r, cfg.TargetURL)
	})
}

// proxyRequest forwards the request to the target URL dynamically
func proxyRequest(w http.ResponseWriter, r *http.Request, targetStr string) {
	target, err := url.Parse(targetStr)
	if err != nil {
		http.Error(w, "Invalid internal target URL", http.StatusInternalServerError)
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Host = target.Host
	}

	proxy.ServeHTTP(w, r)
}

func loadConfig(path string) (MonkeyConfig, error) {
	var cfg MonkeyConfig
	file, err := os.Open(path)
	if err != nil {
		return cfg, err
	}
	defer file.Close()

	bytes, err := io.ReadAll(file)
	if err != nil {
		return cfg, err
	}

	err = json.Unmarshal(bytes, &cfg)
	return cfg, err
}

func main() {
	// Define CLI flags
	configFile := flag.String("config", "", "Path to JSON config file (e.g., monkey.json)")
	targetFlag := flag.String("target", "https://api.github.com", "Target URL to proxy")
	portFlag := flag.String("port", ":8080", "Port the proxy listens on (e.g., :8080)")
	latChanceFlag := flag.Int("lat-chance", 0, "Probability of latency injection (0-100)")
	latMsFlag := flag.Int("lat-ms", 1000, "Latency duration in milliseconds")
	errChanceFlag := flag.Int("err-chance", 0, "Probability of 500 error injection (0-100)")
	corsFlag := flag.Bool("cors", false, "Enable CORS headers globally")

	flag.Parse()

	// Load configuration
	var cfg MonkeyConfig
	if *configFile != "" {
		loadedCfg, err := loadConfig(*configFile)
		if err != nil {
			cError("❌ Failed to load config file: %v\n", err)
			os.Exit(1)
		}
		cfg = loadedCfg
	} else {
		// Fallback to CLI flags if no config file is provided
		cfg = MonkeyConfig{
			TargetURL:   *targetFlag,
			ListenPort:  *portFlag,
			CorsEnabled: *corsFlag,
			GlobalChaos: ChaosProfile{
				LatencyChance: *latChanceFlag,
				LatencyMs:     *latMsFlag,
				ErrorChance:   *errChanceFlag,
			},
		}
	}

	state.UpdateConfig(cfg)

	server := &http.Server{
		Addr:    cfg.ListenPort,
		Handler: ChaosMiddleware(),
	}

	cInfo("🚀 Chaos Proxy starting on %s\n", cfg.ListenPort)
	if *configFile != "" {
		cInfo("   📄 Loaded configuration from %s\n", *configFile)
	} else {
		cInfo("   ⚙️  Using CLI configuration\n")
	}
	cInfo("   🎯 Target URL: %s\n", cfg.TargetURL)
	if cfg.CorsEnabled {
		cInfo("   🌐 CORS enabled\n")
	}
	cInfo("   💡 Admin API available at /__monkey/config (GET/POST)\n")

	// Graceful Shutdown Channel
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	// Run server in a goroutine
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			cError("❌ Server error: %v\n", err)
			os.Exit(1)
		}
	}()

	// Wait for OS signal
	<-stop
	fmt.Println()
	cInfo("🛑 Shutting down gracefully... (waiting for active connections to finish)\n")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		cError("❌ Server forced to shutdown: %v\n", err)
	}

	cInfo("👋 Goodbye!\n")
}
