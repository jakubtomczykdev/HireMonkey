# HireMonkey 🐒

A lightweight, programmable Chaos Engineering proxy for testing frontend and backend resilience. HireMonkey intercepts requests to your target API and introduces controlled chaos—such as random latencies, timeouts, and errors—so you can verify how your application behaves under adverse conditions.

## Features

- **JSON Configuration**: Define complex chaos rules, specific routing profiles, and global settings through a single `monkey.json` file.
- **Admin API (Hot-Reload)**: Change chaos probabilities and delays on the fly via a REST API without restarting the proxy.
- **Per-Route Chaos Profiles**: Apply heavy chaos to specific endpoints (e.g., `/api/critical`) while keeping a lower global chaos rate.
- **Diverse Chaos Injection**:
  - **Latency**: Introduce random delays to simulate slow network conditions.
  - **Errors**: Return random HTTP 500 errors to test error handling.
  - **Timeouts**: Simulate dropped connections or hanging servers with `504 Gateway Timeout`.
- **CORS Support**: Automatically injects CORS headers to support testing frontends running on different ports (e.g., `localhost:3000`).
- **Precise Control via Headers**: Force delays or errors for specific requests using custom HTTP headers (`X-Chaos-Delay` and `X-Chaos-Error`).
- **Colored Logging**: Visual and readable terminal logs separating errors, delays, and successful requests.
- **Graceful Shutdown**: Intercepts `SIGTERM` / `SIGINT` to allow active connections to finish before closing.

## Installation

Ensure you have Go installed (version 1.20+), then clone the repository and build the application:

```bash
# Fetch dependencies (e.g., fatih/color for logging)
go mod tidy

# Build the binary
go build -o hiremonkey main.go
```

## Configuration (`monkey.json`)

HireMonkey allows you to define a highly customizable profile using a JSON configuration file. 

Create a `monkey.json` file in the root directory:

```json
{
    "target_url": "https://api.github.com",
    "listen_port": ":8080",
    "cors_enabled": true,
    "global_chaos": {
        "latency_chance": 10,
        "latency_ms": 500,
        "error_chance": 5,
        "timeout_chance": 2
    },
    "routes": [
        {
            "path": "/api/critical",
            "latency_chance": 50,
            "latency_ms": 3000,
            "error_chance": 20,
            "timeout_chance": 10
        }
    ]
}
```

## Usage

Run HireMonkey providing the configuration file:

```bash
./hiremonkey -config monkey.json
```

### CLI Fallback

If you don't want to use a JSON file, you can still use basic CLI flags:

| Flag          | Default                   | Description                                          |
|---------------|---------------------------|------------------------------------------------------|
| `-config`     | `""`                      | Path to JSON config file (overrides other flags)     |
| `-target`     | `https://api.github.com`  | Target URL to proxy                                  |
| `-port`       | `:8080`                   | Port the proxy listens on                            |
| `-cors`       | `false`                   | Enable CORS headers                                  |
| `-lat-chance` | `0`                       | Probability of latency injection (0-100)             |
| `-lat-ms`     | `1000`                    | Latency duration in milliseconds                     |
| `-err-chance` | `0`                       | Probability of HTTP 500 error injection (0-100)      |

*(Note: Features like per-route chaos profiles and timeout injections are only available via the JSON configuration).*

---

## Admin API (Hot-Reloading)

HireMonkey features an Admin API that lets you view and modify your configuration dynamically while the proxy is running.

### View Current Configuration
```bash
curl -X GET http://localhost:8080/__monkey/config
```

### Update Configuration on the Fly
Update the configuration by sending a new JSON payload. The proxy will apply the changes immediately.

```bash
curl -X POST http://localhost:8080/__monkey/config \
     -H "Content-Type: application/json" \
     -d '{
           "target_url": "https://api.github.com",
           "listen_port": ":8080",
           "cors_enabled": true,
           "global_chaos": {
             "latency_chance": 80,
             "latency_ms": 5000,
             "error_chance": 10,
             "timeout_chance": 0
           }
         }'
```

---

## Overriding Chaos with Headers

Sometimes you don't want random chaos, but rather precise, deterministic testing for specific end-to-end tests. You can bypass the random chance and force specific behaviors by sending the following HTTP headers in your request:

- `X-Chaos-Delay: 3000` - Forces a 3000ms delay for this specific request.
- `X-Chaos-Error: 500` - Forces an HTTP 500 error for this specific request.

*(Note: Other HTTP error codes can also be provided to the `X-Chaos-Error` header).*

## License

MIT License
