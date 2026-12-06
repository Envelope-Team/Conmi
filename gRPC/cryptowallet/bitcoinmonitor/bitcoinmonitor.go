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

const (
	SatoshiPerBTC int64 = 100_000_000

	// Публичные Esplora API.
	MainnetURL = "https://blockstream.info/api"
	TestnetURL = "https://blockstream.info/testnet4/api"
	SignetURL  = "https://blockstream.info/signet/api"
)

type PaymentStatus string

const (
	StatusMempool    PaymentStatus = "mempool"
	StatusConfirming PaymentStatus = "confirming"
	StatusReady      PaymentStatus = "ready"
)

// Адрес, который необходимо отслеживать.
type WatchedAddress struct {
	Address string
	OrderID string
}

// Информация о найденном платеже.
type Payment struct {
	ID         string
	OrderID    string
	Address    string
	TxID       string
	Vout       uint32

	AmountSatoshi int64

	Confirmed     bool
	BlockHeight   int64
	Confirmations int64

	Status PaymentStatus
}

// Настройки монитора.
type Config struct {
	BaseURL string

	HTTPClient *http.Client

	RequiredConfirmations int64
}

// Структура ответа Esplora.
type bitcoinTransaction struct {
	TxID string `json:"txid"`

	Vin []struct {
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
		BlockHash   string `json:"block_hash"`
		BlockTime   int64 `json:"block_time"`
	} `json:"status"`
}

// Основная структура Bitcoin Monitor.
type Monitor struct {
	baseURL     string
	client      *http.Client
	minConfirmations int64
}

type Check struct{
	Sum int64
	Addr string
	PayСonfirm bool
}

// Создание нового монитора.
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
	if err != nil ||
		parsedURL.Host == "" ||
		(parsedURL.Scheme != "https" && !localHTTP) {
		return nil, fmt.Errorf("invalid Bitcoin API URL: use https (http only for localhost)")
	}

	if cfg.RequiredConfirmations < 1 {
		return nil, fmt.Errorf("required confirmations must be >= 1")
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: 15 * time.Second,
		}
	}

	return &Monitor{
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		client: client,
		minConfirmations: cfg.RequiredConfirmations,
	}, nil
}

// Выполнение GET-запроса.
func (m *Monitor) get(
	ctx context.Context,
	endpoint string,
) ([]byte, error) {

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		m.baseURL+endpoint,
		nil,
	)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(
			io.LimitReader(resp.Body, 4096),
		)

		return nil, fmt.Errorf(
			"Bitcoin API HTTP %d: %s",
			resp.StatusCode,
			string(body),
		)
	}

	return io.ReadAll(
		io.LimitReader(resp.Body, 10<<20),
	)
}

// Получение высоты последнего блока.
func (m *Monitor) GetTipHeight(
	ctx context.Context,
) (int64, error) {

	body, err := m.get(
		ctx,
		"/blocks/tip/height",
	)
	if err != nil {
		return 0, err
	}

	var height int64

	if _, err := fmt.Sscan(string(body), &height); err != nil {
		return 0, err
	}

	return height, nil
}

// Получение истории транзакций адреса.
func (m *Monitor) GetTransactions(
	ctx context.Context,
	address string,
) ([]bitcoinTransaction, error) {
	endpoint := "/address/" +
		url.PathEscape(address) +
		"/txs"

	body, err := m.get(ctx, endpoint)
	if err != nil {
		return nil, err
	}

	var transactions []bitcoinTransaction

	if err := json.Unmarshal(body, &transactions); err != nil {
		return nil, err
	}

	return transactions, nil
}

// Проверяем, не тратит ли транзакция средства
// с отслеживаемого адреса.
func spendsFromAddress(
	tx bitcoinTransaction,
	address string,
) bool {

	for _, input := range tx.Vin {
		if input.Prevout != nil &&
			input.Prevout.Address == address {
			return true
		}
	}

	return false
}

// Конвертация сатоши в BTC без float64.
func FormatBTC(satoshi int64) string {
	return fmt.Sprintf(
		"%d.%08d",
		satoshi/SatoshiPerBTC,
		satoshi%SatoshiPerBTC,
	)
}

// Проверка всех переданных адресов.
func (m *Monitor) Scan(
	ctx context.Context,
	addresses []WatchedAddress,
) ([]Payment, error) {

	var payments []Payment
	if len(addresses) == 0 {
		
		return payments, nil
	}

	// Получаем высоту блокчейна один раз за проход.
	tipHeight, err := m.GetTipHeight(ctx)
	if err != nil {
		return nil, fmt.Errorf(
			"get Bitcoin height: %w", err,
		)
	}

	for _, watched := range addresses {
		if watched.Address == "" {
			continue
		}

		transactions, err := m.GetTransactions(
			ctx,
			watched.Address,
		)

		if err != nil {
			return payments, fmt.Errorf(
				"check address %s: %w",
				watched.Address,
				err,
			)
		}

		for _, tx := range transactions {
			// Не учитываем собственные исходящие переводы.
			if spendsFromAddress(tx, watched.Address) {
				continue
			}

			for voutIndex, output := range tx.Vout {

				// Ищем выходы на наш адрес.
				if output.Address != watched.Address ||
					output.Value <= 0 {
					continue
				}
				payment := Payment{
					ID: fmt.Sprintf(
						"%s:%d",
						tx.TxID,
						voutIndex,
					),

					OrderID: watched.OrderID,
					Address: watched.Address,
					TxID: tx.TxID,
					Vout: uint32(voutIndex),

					AmountSatoshi: output.Value,

					Confirmed: tx.Status.Confirmed,
					BlockHeight: tx.Status.BlockHeight,
				}

				if !tx.Status.Confirmed {
					payment.Status = StatusMempool
				} else {
					payment.Confirmations =
						tipHeight - tx.Status.BlockHeight + 1

					if payment.Confirmations < 1 {
						payment.Confirmations = 0
						payment.Status = StatusConfirming
					} else if payment.Confirmations >=
						m.minConfirmations {
						payment.Status = StatusReady
					} else {
						payment.Status = StatusConfirming
					}
				}
				payments = append(payments, payment)
			}
		}
	}

	return payments, nil
}

func PaymentProcessor(p *Payment,c *Check)*Check{
		if c.Sum == p.AmountSatoshi && c.Addr==p.Address{
            c.PayСonfirm = true
		}
	return c
}
