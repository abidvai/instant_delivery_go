package sslcommerz

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const (
	sandboxInitURL    = "https://sandbox.sslcommerz.com/gwprocess/v4/api.php"
	sandboxValidURL   = "https://sandbox.sslcommerz.com/validator/api/validationserverAPI.php"
	productionInitURL = "https://securepay.sslcommerz.com/gwprocess/v4/api.php"
	productionValidURL = "https://securepay.sslcommerz.com/validator/api/validationserverAPI.php"
)

type Client struct {
	storeID   string
	storePass string
	isSandbox bool
}

func NewClient(storeID, storePass string, sandbox bool) *Client {
	return &Client{storeID: storeID, storePass: storePass, isSandbox: sandbox}
}

type InitRequest struct {
	TranID      string
	Amount      float64
	Currency    string // BDT
	SuccessURL  string
	FailURL     string
	CancelURL   string
	IPNURL      string

	CustomerName  string
	CustomerEmail string
	CustomerPhone string
	CustomerAddr  string
	CustomerCity  string

	ProductName string
}

type InitResponse struct {
	Status         string `json:"status"`
	Failedreason   string `json:"failedreason"`
	SessionKey     string `json:"sessionkey"`
	GatewayPageURL string `json:"GatewayPageURL"`
}

type ValidationResponse struct {
	Status      string `json:"status"`
	TranID      string `json:"tran_id"`
	ValID       string `json:"val_id"`
	Amount      string `json:"amount"`
	StoreAmount string `json:"store_amount"`
	Currency    string `json:"currency"`
	CardType    string `json:"card_type"`
	CardNo      string `json:"card_no"`
	BankTranID  string `json:"bank_tran_id"`
}

func (c *Client) initURL() string {
	if c.isSandbox {
		return sandboxInitURL
	}
	return productionInitURL
}

func (c *Client) validURL() string {
	if c.isSandbox {
		return sandboxValidURL
	}
	return productionValidURL
}

// InitPayment starts a new SSLCommerz session and returns the gateway URL.
func (c *Client) InitPayment(req InitRequest) (*InitResponse, error) {
	if req.Currency == "" {
		req.Currency = "BDT"
	}

	params := url.Values{}
	params.Set("store_id", c.storeID)
	params.Set("store_passwd", c.storePass)
	params.Set("total_amount", fmt.Sprintf("%.2f", req.Amount))
	params.Set("currency", req.Currency)
	params.Set("tran_id", req.TranID)
	params.Set("success_url", req.SuccessURL)
	params.Set("fail_url", req.FailURL)
	params.Set("cancel_url", req.CancelURL)
	params.Set("ipn_url", req.IPNURL)

	params.Set("cus_name", req.CustomerName)
	params.Set("cus_email", req.CustomerEmail)
	params.Set("cus_phone", req.CustomerPhone)
	params.Set("cus_add1", req.CustomerAddr)
	params.Set("cus_city", req.CustomerCity)
	params.Set("cus_country", "Bangladesh")

	params.Set("ship_name", req.CustomerName)
	params.Set("ship_add1", req.CustomerAddr)
	params.Set("ship_city", req.CustomerCity)
	params.Set("ship_country", "Bangladesh")
	params.Set("ship_postcode", "1200")

	params.Set("product_name", req.ProductName)
	params.Set("product_category", "Delivery")
	params.Set("product_profile", "general")
	params.Set("product_amount", fmt.Sprintf("%.2f", req.Amount))

	resp, err := http.Post(c.initURL(), "application/x-www-form-urlencoded", strings.NewReader(params.Encode()))
	if err != nil {
		return nil, fmt.Errorf("sslcommerz: init request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("sslcommerz: read response failed: %w", err)
	}

	var initResp InitResponse
	if err := json.Unmarshal(body, &initResp); err != nil {
		return nil, fmt.Errorf("sslcommerz: parse response failed: %w", err)
	}

	if initResp.Status != "SUCCESS" {
		return nil, fmt.Errorf("sslcommerz: init failed: %s", initResp.Failedreason)
	}

	return &initResp, nil
}

// ValidatePayment verifies a payment using the val_id from the IPN/success callback.
func (c *Client) ValidatePayment(valID string) (*ValidationResponse, error) {
	reqURL := fmt.Sprintf("%s?val_id=%s&store_id=%s&store_passwd=%s&format=json",
		c.validURL(), url.QueryEscape(valID), url.QueryEscape(c.storeID), url.QueryEscape(c.storePass))

	resp, err := http.Get(reqURL)
	if err != nil {
		return nil, fmt.Errorf("sslcommerz: validate request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("sslcommerz: read validate response failed: %w", err)
	}

	var valResp ValidationResponse
	if err := json.Unmarshal(body, &valResp); err != nil {
		return nil, fmt.Errorf("sslcommerz: parse validate response failed: %w", err)
	}

	return &valResp, nil
}
