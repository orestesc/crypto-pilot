# crypto-pilot

CLI tool for cryptocurrency technical analysis, AI-powered trading advice, and portfolio tracking. Uses Binance public market data, pluggable AI advisors (Anthropic Claude or OpenAI), and SQLite for local portfolio storage.

## Features

- Technical analysis: support/resistance levels (pivot points + clustering), trend detection (SMA crossover)
- AI trading advice: simple recommendations or detailed multi-order strategies
- Portfolio tracking with PnL (weighted average cost basis, realized/unrealized)
- Accumulation goal tracking with progress
- Scheduled Telegram notifications (`serve` mode)
- Multi-language AI output (en, es, fr, de, pt, it)

## Quick Start

Prerequisites: Go 1.25+, GCC (CGO required for SQLite).

```sh
# Build
CGO_ENABLED=1 go build -o crypto-pilot ./cmd/crypto-pilot

# Set up config
cp config.yaml.example config.yaml
cp .env.example .env
# Edit both files — fill in your API keys

# Run
./crypto-pilot analyze ETH
```

## Usage

### analyze

Fetch live market data from Binance and compute support/resistance levels.

```sh
./crypto-pilot analyze ETH              # single symbol
./crypto-pilot analyze                   # all symbols from config
```

### advise

Get AI trading advice. Requires `ai.provider` and `ai.api_key` in config.

```sh
./crypto-pilot advise ETH               # simple recommendation
./crypto-pilot advise -d ETH            # detailed multi-order strategy
./crypto-pilot advise --lang es ETH     # output in Spanish
```

### portfolio

Track buys and sells with PnL calculation.

```sh
./crypto-pilot portfolio                          # view holdings
./crypto-pilot portfolio add ETH 0.01 1820.50     # record a buy
./crypto-pilot portfolio sell ETH 0.01 1900.00     # record a sell
./crypto-pilot portfolio history                   # all transactions
./crypto-pilot portfolio history ETH               # filtered by symbol
```

### goal

Show progress toward accumulation goals defined in config.

```sh
./crypto-pilot goal
```

### serve

Run as a background service sending scheduled AI analysis and portfolio updates to Telegram. Requires `telegram.bot_token` and `telegram.chat_id` in config.

```sh
./crypto-pilot serve
```

### test-notify

Verify Telegram setup.

```sh
./crypto-pilot test-notify               # send a test message
./crypto-pilot test-notify ETH           # send a full analysis for ETH
```

### Global flags

```
--lang <code>    Language for AI output (en, es, fr, de, pt, it)
```

## Configuration

Copy `config.yaml.example` and `.env.example` to get started. Config is loaded from `./config.yaml` or `~/.config/crypto-pilot/config.yaml`.

**config.yaml** sections:

| Section    | Description                                         |
|------------|-----------------------------------------------------|
| `symbols`  | List of trading pairs to analyze (e.g., `ETHUSDT`)  |
| `binance`  | Binance API base URL                                |
| `ai`       | Provider (`anthropic` or `openai`), API key, model, language |
| `goals`    | Accumulation targets per symbol                     |
| `telegram` | Bot token and chat ID for notifications             |
| `schedule` | Cron expressions for `serve` mode (simple, detailed, portfolio, goals) |

**.env** — API keys referenced by `config.yaml` via `${VAR}` syntax:

```
ANTHROPIC_API_KEY=
TELEGRAM_BOT_TOKEN=
TELEGRAM_CHAT_ID=
```

## Docker

```sh
docker compose build
docker compose up -d
```

Requires `config.yaml` and `.env` in the project root. Portfolio data is persisted via a named volume (`crypto-pilot-data`). The container runs `crypto-pilot serve` by default.

## Project Structure

```
cmd/crypto-pilot/       CLI entrypoint (cobra commands)
internal/
  ai/                   Advisor interface, Anthropic + OpenAI implementations
  analysis/             Support/resistance levels, trend detection
  binance/              REST client for Binance public API
  config/               YAML config loader with env var expansion
  goal/                 Accumulation goal progress calculation
  notify/               Telegram notification orchestration
  portfolio/            SQLite store, holdings tracker with PnL
  telegram/             Telegram Bot API client
```
