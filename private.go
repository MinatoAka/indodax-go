package indodax

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MinatoAka/hmacgo"
)

// BaseURLPrivate adalah base URL TAPI v2 (public & private).
// Nilainya dipakai sebagai default saat Client dibuat.
var BaseURLPrivate = "https://api.indodax.com"

// checkAPIError adalah helper untuk mendeteksi jika response sebenarnya adalah error
func checkAPIError(body []byte) error {
	var errResp IndodaxError
	if err := json.Unmarshal(body, &errResp); err == nil && errResp.Code != 0 {
		return &errResp // Return pointer agar method di types.go bisa dipanggil
	}
	return nil
}

// setPrivateHeaders adalah helper untuk set header auth (eliminasi duplikasi)
// isPost = true akan menambah Content-Type untuk POST request
func (c *Client) setPrivateHeaders(req *http.Request, signature string, isPost bool) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-APIKEY", c.apiKey)
	req.Header.Set("Sign", signature)
	if isPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
}

// Balances mengambil saldo IDR dan Aset dasar untuk pair tertentu.
// Sesuai Doc Resmi: GET endpoint -> Parameters via Query String (pakai "?").
func (c *Client) Balances(ctx context.Context, pair string) (BalanceResult, error) {
	if c.apiKey == "" || c.secretKey == "" {
		return BalanceResult{}, fmt.Errorf("missing credentials for private endpoint")
	}

	params := map[string]string{
		"timestamp":  strconv.FormatInt(time.Now().UnixMilli(), 10),
		"recvWindow": "5000",
	}

	query := hmacgo.BuildQuery(params) // Menghasilkan "recvWindow=5000&timestamp=..."
	signature := hmacgo.SignSHA256(query, c.secretKey)

	// FIX: Tambahin "?" sebagai pemisah Path vs Query String sesuai RFC & Doc Indodax
	endpoint := c.baseURLPrivate + "/api/v2/account?" + query

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return BalanceResult{}, fmt.Errorf("build balances request: %w", err)
	}

	c.setPrivateHeaders(req, signature, false)

	body, err := c.doRequest(ctx, req)
	if err != nil {
		return BalanceResult{}, fmt.Errorf("balances fetch failed (pair: %s): %w", pair, err)
	}

	var response struct {
		Balances []struct {
			Asset string `json:"asset"`
			Free  string `json:"free"`
		} `json:"balances"`
	}

	if err := json.Unmarshal(body, &response); err != nil {
		return BalanceResult{}, fmt.Errorf("parse balances JSON: %w", err)
	}

	pairUpper := strings.ToUpper(pair)
	baseAsset := strings.TrimSuffix(pairUpper, "IDR")

	var res BalanceResult
	for _, b := range response.Balances {
		if strings.EqualFold(b.Asset, "IDR") {
			v, parseErr := strconv.ParseFloat(b.Free, 64)
			if parseErr != nil {
				return BalanceResult{}, fmt.Errorf("parse IDR balance %q: %w", b.Free, parseErr)
			}
			res.IDR = v
			continue
		}
		if strings.EqualFold(b.Asset, baseAsset) {
			res.AssetRaw = b.Free // STRING MENTAH
			v, parseErr := strconv.ParseFloat(b.Free, 64)
			if parseErr != nil {
				return BalanceResult{}, fmt.Errorf("parse %s balance %q: %w", b.Asset, b.Free, parseErr)
			}
			res.Asset = v
		}
	}

	if res.AssetRaw == "" {
		res.AssetRaw = "0"
	}

	return res, nil
}

func validateSubmitOrder(req SubmitOrderRequest) error {
	if req.Symbol == "" {
		return fmt.Errorf("symbol is required")
	}

	switch req.Side {
	case "BUY":
		if req.QuoteOrderQty == "" {
			return fmt.Errorf("BUY market order requires quoteOrderQty")
		}
		if req.Quantity != "" {
			return fmt.Errorf("BUY market order cannot use quantity")
		}
	case "SELL":
		if req.Quantity == "" {
			return fmt.Errorf("SELL market order requires quantity")
		}
		if req.QuoteOrderQty != "" {
			return fmt.Errorf("SELL market order cannot use quoteOrderQty")
		}
	default:
		return fmt.Errorf("side must be BUY or SELL")
	}

	if err := validatePositiveDecimal("quantity", req.Quantity); err != nil {
		return err
	}
	if err := validatePositiveDecimal("quoteOrderQty", req.QuoteOrderQty); err != nil {
		return err
	}
	if req.NewClientOrderID != "" {
		if err := validateClientOrderID(req.NewClientOrderID); err != nil {
			return err
		}
	}
	return nil
}

func validatePositiveDecimal(name, value string) error {
	if value == "" {
		return nil
	}
	v, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return fmt.Errorf("%s must be a positive decimal", name)
	}
	return nil
}

func validateClientOrderID(id string) error {
	if len(id) > 36 {
		return fmt.Errorf("newClientOrderId must be at most 36 characters")
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return fmt.Errorf("newClientOrderId contains invalid character %q", r)
	}
	return nil
}

// SubmitOrder mengirim order baru (BUY/SELL).
// Sesuai Doc Resmi: POST endpoint -> Parameters via Request Body (NO "?" di URL).
func (c *Client) SubmitOrder(ctx context.Context, reqPayload SubmitOrderRequest) (OrderResult, error) {
	if c.apiKey == "" || c.secretKey == "" {
		return OrderResult{}, fmt.Errorf("missing credentials for private endpoint")
	}

	// Normalisasi supaya pemanggilan langsung tetap konsisten dengan helper.
	reqPayload.Symbol = strings.ToUpper(strings.TrimSpace(reqPayload.Symbol))
	reqPayload.Side = strings.ToUpper(strings.TrimSpace(reqPayload.Side))

	if err := validateSubmitOrder(reqPayload); err != nil {
		return OrderResult{}, err
	}

	// Bangun Params dasar (Type di-hardcode MARKET)
	params := map[string]string{
		"symbol":     reqPayload.Symbol,
		"side":       reqPayload.Side,
		"type":       "MARKET",
		"timestamp":  strconv.FormatInt(time.Now().UnixMilli(), 10),
		"recvWindow": "5000",
	}

	// Hanya masukkan quantity (untuk SELL) atau quoteOrderQty (untuk BUY)
	if reqPayload.Quantity != "" {
		params["quantity"] = reqPayload.Quantity
	}
	if reqPayload.QuoteOrderQty != "" {
		params["quoteOrderQty"] = reqPayload.QuoteOrderQty
	}
	if reqPayload.NewClientOrderID != "" {
		params["newClientOrderId"] = reqPayload.NewClientOrderID
	}

	signingPayload := hmacgo.BuildQuery(params)
	signature := hmacgo.SignSHA256(signingPayload, c.secretKey)

	endpoint := c.baseURLPrivate + "/api/v2/order"
	bodyReader := strings.NewReader(signingPayload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bodyReader)
	if err != nil {
		return OrderResult{}, fmt.Errorf("build submit order request: %w", err)
	}

	c.setPrivateHeaders(req, signature, true)

	body, err := c.doRequest(ctx, req)
	if err != nil {
		return OrderResult{}, fmt.Errorf("submit order failed (symbol: %s, side: %s): %w",
			reqPayload.Symbol, reqPayload.Side, err)
	}

	var response OrderResult
	if err := json.Unmarshal(body, &response); err != nil {
		return OrderResult{}, fmt.Errorf("parse submit order JSON: %w", err)
	}

	return response, nil
}

// Untuk Market Order, gunakan field FullOrderID yang diisi dari hasil SubmitOrder
// untuk mendapatkan detail harga eksekusi (Price) dan waktu (Time).
func (c *Client) TradeHistory(ctx context.Context, req TradeHistoryRequest) ([]Trade, error) {
	if c.apiKey == "" || c.secretKey == "" {
		return nil, fmt.Errorf("missing credentials for private endpoint")
	}

	if req.Symbol == "" {
		return nil, fmt.Errorf("symbol is mandatory for trade history")
	}
	if req.Limit != 0 && (req.Limit < 10 || req.Limit > 1000) {
		return nil, fmt.Errorf("limit must be between 10 and 1000")
	}
	if req.Sort != "" {
		req.Sort = strings.ToLower(req.Sort)
		if req.Sort != "asc" && req.Sort != "desc" {
			return nil, fmt.Errorf("sort must be asc or desc")
		}
	}

	params := map[string]string{
		"symbol":     strings.ToLower(req.Symbol),
		"timestamp":  strconv.FormatInt(time.Now().UnixMilli(), 10),
		"recvWindow": "5000",
	}

	if req.FullOrderID != "" {
		params["orderId"] = req.FullOrderID
	}
	if req.ClientOrderID != "" {
		params["clientOrderId"] = req.ClientOrderID
	}
	if req.StartTime > 0 {
		params["startTime"] = strconv.FormatInt(req.StartTime, 10)
	}
	if req.EndTime > 0 {
		params["endTime"] = strconv.FormatInt(req.EndTime, 10)
	}
	if req.Limit > 0 {
		params["limit"] = strconv.Itoa(req.Limit)
	}
	if req.Sort != "" {
		params["sort"] = req.Sort
	}

	query := hmacgo.BuildQuery(params)
	signature := hmacgo.SignSHA256(query, c.secretKey)

	endpoint := c.baseURLPrivate + "/api/v2/myTrades?" + query

	reqHTTP, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build trade history request: %w", err)
	}

	c.setPrivateHeaders(reqHTTP, signature, false)

	body, err := c.doRequest(ctx, reqHTTP)
	if err != nil {
		return nil, fmt.Errorf("trade history fetch failed (symbol: %s): %w", req.Symbol, err)
	}

	var response tradeHistoryResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("parse trade history JSON: %w", err)
	}

	return response.Data, nil
}
