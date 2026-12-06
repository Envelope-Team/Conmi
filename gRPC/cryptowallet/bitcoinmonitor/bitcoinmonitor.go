package bitcoinmonitor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const SatoshiPerBTC int64 = 100_000_000

// Esplora отдаёт подтверждённые транзакции адреса страницами по 25 штук.
const (
	esploraChainPage = 25
	maxChainPages    = 20
)

type PaymentStatus string

const (
	StatusMempool    PaymentStatus = "mempool"
	StatusConfirming PaymentStatus = "confirming"
	StatusReady      PaymentStatus = "ready"
)

// Payment — найденный выход транзакции на отслеживаемый адрес.
type Payment struct {
	TxID          string
	Vout          uint32
	Address       string
	AmountSatoshi int64
	Confirmed     bool
	BlockHeight   int64
	Confirmations int64
	Status        PaymentStatus
}

// Config — настройки монитора.
type Config struct {
	BaseURL               string
	HTTPClient            *http.Client
	RequiredConfirmations int64
}

// Структура ответа Esplora.
type bitcoinTransaction struct {
	TxID string `json:"txid"`
	Vin  []struct {
		Prevout *struct {
			Address string `json:"scriptpubkey_address"`
		} `json:"prevout"`
	} `json:"vin"`
	Vout []struct {
		Address string `json:"scriptpubkey_address"`
		Value   int64  `json:"value"`
	} `json:"vout"`
	Status struct {
		Confirmed   bool  `json:"confirmed"`
		BlockHeight int64 `json:"block_height"`
	} `json:"status"`
}

// Monitor проверяет поступления на адреса через Esplora API.
type Monitor struct {
	baseURL          string
	client           *http.Client
	minConfirmations int64
}

// New создаёт монитор.
func New(cfg Config) (*Monitor, error) {
	if cfg.BaseURL == "" {
		return nil, fmt.Errorf("Bitcoin API URL is required")
	}
	parsedURL, err := url.Parse(cfg.BaseURL)
	// Ответ этого API решает, оплачен ли заказ. По открытому HTTP его может
	// подменить любой посредник в сети и «подтвердить» несуществующий платёж.
	// Поэтому HTTP разрешён только для локального узла (127.0.0.1/localhost),
	// а всё остальное должно идти по HTTPS.
	localHTTP := parsedURL != nil && parsedURL.Scheme == "http" &&
		(parsedURL.Hostname() == "127.0.0.1" || parsedURL.Hostname() == "localhost" || parsedURL.Hostname() == "::1")
	if err != nil || parsedURL.Host == "" || (parsedURL.Scheme != "https" && !localHTTP) {
		return nil, fmt.Errorf("invalid Bitcoin API URL: use https (http only for localhost)")
	}
	if cfg.RequiredConfirmations < 1 {
		return nil, fmt.Errorf("required confirmations must be >= 1")
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &Monitor{
		baseURL:          strings.TrimRight(cfg.BaseURL, "/"),
		client:           client,
		minConfirmations: cfg.RequiredConfirmations,
	}, nil
}

func (m *Monitor) get(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.baseURL+endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Bitcoin API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 10<<20)).Decode(out)
}

// TipHeight возвращает высоту последнего блока.
func (m *Monitor) TipHeight(ctx context.Context) (int64, error) {
	var height int64
	if err := m.get(ctx, "/blocks/tip/height", &height); err != nil {
		return 0, err
	}
	if height <= 0 {
		return 0, fmt.Errorf("invalid tip height %d", height)
	}
	return height, nil
}

// transactions возвращает все транзакции адреса: mempool и подтверждённые.
// Раньше читалась только первая страница (25 подтверждённых), остальные терялись.
func (m *Monitor) transactions(ctx context.Context, address string) ([]bitcoinTransaction, error) {
	base := "/address/" + url.PathEscape(address) + "/txs"
	var all []bitcoinTransaction
	if err := m.get(ctx, base, &all); err != nil {
		return nil, err
	}
	confirmed := 0
	lastConfirmed := ""
	for _, tx := range all {
		if tx.Status.Confirmed {
			confirmed++
			lastConfirmed = tx.TxID
		}
	}
	for page := 0; confirmed == esploraChainPage && page < maxChainPages; page++ {
		var next []bitcoinTransaction
		if err := m.get(ctx, base+"/chain/"+url.PathEscape(lastConfirmed), &next); err != nil {
			return nil, err
		}
		all = append(all, next...)
		confirmed = len(next)
		if confirmed > 0 {
			lastConfirmed = next[confirmed-1].TxID
		}
	}
	if confirmed == esploraChainPage {
		return nil, fmt.Errorf("too many transactions on address %s", address)
	}
	return all, nil
}

// ScanAddress возвращает все входящие выходы на адрес. tipHeight — высота
// последнего блока (TipHeight), чтобы не запрашивать её для каждого адреса.
func (m *Monitor) ScanAddress(ctx context.Context, address string, tipHeight int64) ([]Payment, error) {
	if address == "" {
		return nil, fmt.Errorf("empty address")
	}
	txs, err := m.transactions(ctx, address)
	if err != nil {
		return nil, err
	}
	var payments []Payment
	seen := map[string]bool{}
	for _, tx := range txs {
		// Не учитываем собственные исходящие переводы (вывод средств продавцом).
		if spendsFromAddress(tx, address) {
			continue
		}
		for vout, output := range tx.Vout {
			key := fmt.Sprintf("%s:%d", tx.TxID, vout)
			if output.Address != address || output.Value <= 0 || seen[key] {
				continue
			}
			seen[key] = true
			p := Payment{
				TxID:          tx.TxID,
				Vout:          uint32(vout),
				Address:       address,
				AmountSatoshi: output.Value,
				Confirmed:     tx.Status.Confirmed,
				BlockHeight:   tx.Status.BlockHeight,
				Status:        StatusMempool,
			}
			if p.Confirmed {
				p.Confirmations = max(tipHeight-p.BlockHeight+1, 0)
				p.Status = StatusConfirming
				if p.Confirmations >= m.minConfirmations {
					p.Status = StatusReady
				}
			}
			payments = append(payments, p)
		}
	}
	return payments, nil
}

func spendsFromAddress(tx bitcoinTransaction, address string) bool {
	for _, input := range tx.Vin {
		if input.Prevout != nil && input.Prevout.Address == address {
			return true
		}
	}
	return false
}

// Статусы заказа (совпадают с ограничением CHECK в таблице payment_orders).
const (
	OrderWaiting    = "waiting"
	OrderDetected   = "detected"
	OrderConfirming = "confirming"
	OrderCompleted  = "completed"
	OrderUnderpaid  = "underpaid"
)

// OrderStatus вычисляет статус заказа по всем поступлениям на его адрес.
//
// Раньше платёж сравнивался с жёстко заданной суммой 5 сатоши на точное
// равенство: заказ за 2000 сатоши не оплачивался никогда, переплата и оплата
// двумя переводами тоже. Теперь суммируются все выходы на адрес заказа:
//   - подтверждено не меньше ожидаемого — completed;
//   - с неподтверждёнными хватает — confirming (detected, если ни одного
//     подтверждения ещё нет);
//   - пришло, но не хватает — underpaid (заказ продолжают отслеживать, его можно доплатить);
//   - ничего — waiting.
func OrderStatus(payments []Payment, expected int64) string {
	var ready, total int64
	anyConfirmed := false
	for _, p := range payments {
		total += p.AmountSatoshi
		if p.Status == StatusReady {
			ready += p.AmountSatoshi
		}
		if p.Confirmed {
			anyConfirmed = true
		}
	}
	switch {
	case expected > 0 && ready >= expected:
		return OrderCompleted
	case expected > 0 && total >= expected && anyConfirmed:
		return OrderConfirming
	case expected > 0 && total >= expected:
		return OrderDetected
	case total > 0:
		return OrderUnderpaid
	default:
		return OrderWaiting
	}
}

// FormatBTC переводит сатоши в BTC без float64.
func FormatBTC(satoshi int64) string {
	return fmt.Sprintf("%d.%08d", satoshi/SatoshiPerBTC, satoshi%SatoshiPerBTC)
}
