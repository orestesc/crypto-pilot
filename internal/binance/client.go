package binance

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

type Kline struct {
	OpenTime int64
	Open     float64
	High     float64
	Low      float64
	Close    float64
	Volume   float64
}

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (c *Client) GetPrice(symbol string) (float64, error) {
	url := fmt.Sprintf("%s/api/v3/ticker/price?symbol=%s", c.baseURL, symbol)
	resp, err := c.httpClient.Get(url)
	if err != nil {
		return 0, fmt.Errorf("fetching price: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("binance API error (status %d): %s", resp.StatusCode, body)
	}

	var result struct {
		Price string `json:"price"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, fmt.Errorf("decoding price response: %w", err)
	}

	price, err := strconv.ParseFloat(result.Price, 64)
	if err != nil {
		return 0, fmt.Errorf("parsing price %q: %w", result.Price, err)
	}
	return price, nil
}

func (c *Client) GetKlines(symbol string, interval string, limit int) ([]Kline, error) {
	url := fmt.Sprintf("%s/api/v3/klines?symbol=%s&interval=%s&limit=%d",
		c.baseURL, symbol, interval, limit)
	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetching klines: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("binance API error (status %d): %s", resp.StatusCode, body)
	}

	var raw [][]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decoding klines response: %w", err)
	}

	klines := make([]Kline, 0, len(raw))
	for _, entry := range raw {
		if len(entry) < 6 {
			continue
		}
		k, err := parseKline(entry)
		if err != nil {
			return nil, err
		}
		klines = append(klines, k)
	}
	return klines, nil
}

func parseKline(entry []json.RawMessage) (Kline, error) {
	var openTime int64
	if err := json.Unmarshal(entry[0], &openTime); err != nil {
		return Kline{}, fmt.Errorf("parsing kline open time: %w", err)
	}

	parseFloat := func(raw json.RawMessage) (float64, error) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, err
		}
		return strconv.ParseFloat(s, 64)
	}

	open, err := parseFloat(entry[1])
	if err != nil {
		return Kline{}, fmt.Errorf("parsing kline open: %w", err)
	}
	high, err := parseFloat(entry[2])
	if err != nil {
		return Kline{}, fmt.Errorf("parsing kline high: %w", err)
	}
	low, err := parseFloat(entry[3])
	if err != nil {
		return Kline{}, fmt.Errorf("parsing kline low: %w", err)
	}
	closePrice, err := parseFloat(entry[4])
	if err != nil {
		return Kline{}, fmt.Errorf("parsing kline close: %w", err)
	}
	volume, err := parseFloat(entry[5])
	if err != nil {
		return Kline{}, fmt.Errorf("parsing kline volume: %w", err)
	}

	return Kline{
		OpenTime: openTime,
		Open:     open,
		High:     high,
		Low:      low,
		Close:    closePrice,
		Volume:   volume,
	}, nil
}
