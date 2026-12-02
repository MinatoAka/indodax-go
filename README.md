<div align="center">

# 🥷 indodax-go

***Standalone Library Go untuk [Indodax Official Trade API v2](https://github.com/btcid/indodax-official-api-docs)***

Dirancang khusus untuk kebutuhan bot trading: presisi tinggi, modular, fokus pada eksekusi **Market Order**, serta pemisahan jelas antara endpoint Public & Private.

[![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go)](https://go.dev/)
[![Go Reference](https://pkg.go.dev/badge/github.com/MinatoAka/indodax-go.svg)](https://pkg.go.dev/github.com/MinatoAka/indodax-go)
[![Go Tests](https://github.com/MinatoAka/indodax-go/actions/workflows/go.yml/badge.svg)](https://github.com/MinatoAka/indodax-go/actions/workflows/go.yml)
[![CodeQL](https://github.com/MinatoAka/indodax-go/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/MinatoAka/indodax-go/actions/workflows/github-code-scanning/codeql)
![Release](https://img.shields.io/github/v/release/MinatoAka/indodax-go?include_prereleases&label=release)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Support via Saweria](https://img.shields.io/badge/Saweria-Support%20me-orange)](https://saweria.co/AKaAturDompet)

</div>

---

> ⚠️ **Catatan Penting:**
> 
> Proyek ini adalah implementasi pihak ketiga (*third-party*) yang tidak berafiliasi dengan Indodax.
> Pastikan Anda memahami dokumentasi resmi sebelum digunakan dalam produksi.

## ✨ Fitur Utama

- **Base URL Sesuai Endpoint:** TAPI v2 (public & private) memakai `api.indodax.com`, sedangkan endpoint legacy `/api/pairs` memakai `indodax.com`.
- **DoH Default Quad9 + Smart Fallback:** Resolusi DNS default lewat DoH Quad9. Kalau Quad9 gagal, otomatis fallback ke DNS sistem. Endpoint bisa diganti lewat `WithDNS("https://...")`, dan fallback bisa dimatikan lewat `WithDNSFallback(false)`.
- **Presisi Aset Maksimal:** Saldo aset dikembalikan sebagai string mentah (`AssetRaw`) tanpa konversi float *lossy* di layer SDK, sehingga mencegah error validasi presisi (`-1111`).
- **Fokus Market Order:** Mendukung penuh spesifikasi TAPI v2 untuk eksekusi instan (`quoteOrderQty` untuk `BUY` dan `quantity` untuk `SELL`).
- **Signing Otomatis & Deterministik:** Integrasi penuh dengan `hmacgo` untuk HMAC-SHA256 sesuai protokol resmi TAPI v2 (query string untuk GET, form-encoded body untuk POST).
- **Context Support Penuh:** Semua method menerima `context.Context` untuk manajemen timeout & cancellation.
- **Zero Coupling Config:** Tidak bergantung pada struct config bot tertentu. Cukup inisialisasi client sekali dengan kredensial.

## 🚀 Instalasi

```bash
go get github.com/MinatoAka/indodax-go@latest
```

## ⚡ Quick Start

### 1. Inisialisasi Client

Simpan kredensial di environment variable atau loader config. Jangan hardcode!

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "time"

    "github.com/MinatoAka/indodax-go"
)

func main() {
    apiKey := os.Getenv("INDODAX_API_KEY")
    secretKey := os.Getenv("INDODAX_SECRET_KEY")

    if apiKey == "" || secretKey == "" {
        log.Fatal("Set INDODAX_API_KEY & INDODAX_SECRET_KEY dulu!")
    }

    // Opsi default sudah optimal (retry 3x, rate limit 5 req/s, timeout 15s, attempt timeout 5s)
    client, err := indodax.New(apiKey, secretKey)
    if err != nil {
        log.Fatalf("Gagal bikin client: %v", err)
    }

    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    // ... lanjut ke contoh usage di bawah
}
```

### Opsi Client

| Opsi | Default | Fungsi |
| :-- | :-- | :-- |
| `WithRetry(n, wait)` | `3`, `1s` | Jumlah retry & base backoff. |
| `WithRetryPOST(bool)` | `false` | Retry POST; hati-hati order dobel. |
| `WithRateLimit(n)` | `5` | Maksimum request per detik. |
| `WithTimeout(d)` | `15s` | Timeout total (termasuk retry). |
| `WithAttemptTimeout(d)` | `5s` | Batas tunggu response header per attempt. |
| `WithUserAgent(ua)` | Chrome | Custom User-Agent. |
| `WithDNS(url)` | Quad9 | Endpoint DoH; kosong = Quad9. |
| `WithDNSFallback(bool)` | `true` | Fallback ke DNS sistem kalau DoH gagal. |
| `WithBaseURLPrivate(url)` | `api.indodax.com` | Base URL TAPI v2. |
| `WithBaseURLPublic(url)` | `indodax.com` | Base URL endpoint legacy `/api/pairs`. |

> Base URL di-*snapshot* saat `New()`. Kalau butuh mengganti endpoint setelah client dibuat, gunakan `WithBaseURLPrivate`/`WithBaseURLPublic` atau buat client baru.

### 2. Ambil Harga Terakhir (Public - No Auth)

Menggunakan struct `TickerResponse` dengan tipe `json.Number` untuk menjaga presisi angka dari JSON. Gunakan helper method `.Float64()` untuk akses nilai desimal.

```go
// Mengambil data ticker (harga terakhir) untuk pair tertentu
ticker, err := client.Ticker(ctx, "ethidr")
if err != nil {
    log.Printf("Error fetching ticker: %v", err)
} else {
    // Akses data LANGSUNG dari struct (tanpa helper method)
    // Field Price bertipe json.Number untuk menjaga presisi angka
    
    // Opsi 1: Ambil sebagai string (paling aman, zero loss of precision)
    fmt.Printf("Pair  : %s\n", ticker.Symbol)
    fmt.Printf("Harga : Rp %s\n", ticker.Price.String())

    // Opsi 2: Konversi ke float64 untuk kebutuhan kalkulasi bot (dengan error handling)
    priceFloat, errParse := ticker.Price.Float64()
    if errParse != nil {
        log.Printf("Gagal parse harga ke float64: %v", errParse)
    } else {
        fmt.Printf("Harga (Float) : Rp %.2f\n", priceFloat)
    }
}
```

### 3. Cek Saldo (Private - Signed GET)

> **⚠️ CATATAN KRUSIAL:**
> Gunakan field `AssetRaw` (string) untuk mengirim order SELL.
> Jangan pernah konversi ke float sebelum kirim, karena bisa kehilangan presisi digit terakhir yang menyebabkan rejection `-1111 Quantity validation failed`.

```go
balances, err := client.Balances(ctx, "ethidr")
if err != nil {
    log.Printf("Error balances: %v", err)
} else {
    fmt.Printf("Saldo IDR                  : Rp %.2f\n", balances.IDR)
    fmt.Printf("Saldo ETH (Mentah/String)  : %s\n", balances.AssetRaw)
    fmt.Printf("Saldo ETH (Float utk gate) : %.8f\n", balances.Asset)
}
```

### 4. Kirim Order BUY/SELL (Private - Signed POST)

Sesuai dokumentasi TAPI v2, `type` otomatis diset ke `MARKET`. Gunakan `QuoteOrderQty` (nominal IDR) untuk `BUY`, atau `Quantity` (jumlah aset) untuk `SELL`.  

- Market BUY (Nominal IDR)
  Gunakan helper `PlaceMarketBuy`. Ini mencegah salah input parameter (seperti tukar-balik Quantity vs QuoteOrderQty).

```go
ctx := context.Background()

// Beli ETH senilai Rp 100.000
buyRes, err := client.PlaceMarketBuy(ctx, "ETHIDR", 100000.00)
if err != nil {
    log.Printf("Error submit buy: %v", err)
} else {
    // Validasi sukses instan: OrderID > 0
    if buyRes.OrderID > 0 {
        fmt.Printf("[✓] BUY Success | ID: %d | Qty Filled: %s\n", 
            buyRes.OrderID, buyRes.ExecutedQty)
    }
}
```

- Market SELL (Jumlah Koin)
  Gunakan helper `PlaceMarketSell`. Pastikan menggunakan saldo riil dari API `Balances()` untuk menghindari rejection karena floating point error.

```go
// Asumsi sudah panggil balances sebelumnya
balances, _ := client.Balances(ctx, "ETHIDR")

// Jual seluruh saldo ETH yang dimiliki
sellRes, err := client.PlaceMarketSell(ctx, "ETHIDR", balances.AssetRaw)
if err != nil {
    log.Printf("Error submit sell: %v", err)
} else {
    if sellRes.OrderID > 0 {
        fmt.Printf("[✓] SELL Success | ID: %d | Qty Sold: %s\n", 
            sellRes.OrderID, sellRes.ExecutedQty)
    }
}
```


> 💡 **Idempotency:** untuk order yang dikirim langsung lewat `SubmitOrder`, isi `NewClientOrderID` (maks. 36 karakter, alfanumerik + `_` `-`). Ini membantu mencegah order dobel kalau terjadi timeout setelah server menerima order.

### Ambil Detail Eksekusi Market Order (Private - Signed GET)

> **⚠️ CATATAN KRUSIAL:**
> 
> Endpoint `GET /api/v2/order` **TIDAK** mengembalikan field `price` untuk order bertipe `MARKET`.
> Untuk mendapatkan **harga eksekusi aktual** dan **waktu fill**, wajib gunakan `GET /api/v2/myTrades` dengan filter `FullOrderID`.

```go
// 1. Submit Market Order dulu
buyRes, err := client.PlaceMarketBuy(ctx, "ETHIDR", 100000.00)
if err != nil {
    log.Printf("Error submit: %v", err)
    return
}

// 2. Ambil detail eksekusi menggunakan FullOrderID
trades, err := client.TradeHistory(ctx, indodax.TradeHistoryRequest{
    Symbol:  "ethidr",
    FullOrderID: buyRes.FullOrderID, // e.g., "ethidr-market-6423"
})
if err != nil {
    log.Printf("Error trade history: %v", err)
    return
}

// 3. Baca detail eksekusi (presisi aman via json.Number)
for _, t := range trades {
    fmt.Printf("Price     : %s\n", t.Price.String())
    fmt.Printf("Qty       : %s\n", t.Qty.String())
    fmt.Printf("QuoteQty  : %s\n", t.QuoteQty.String())
    fmt.Printf("Fee       : %s %s\n", t.Commission.String(), t.CommissionAsset)
    fmt.Printf("Time (ms) : %d\n", t.Time)
    fmt.Printf("IsBuyer   : %v\n", t.IsBuyer)
    fmt.Printf("IsMaker   : %v\n", t.IsMaker)
}
```
📌 **Supported Parameter Combinations:**

| Kombinasi | Deskripsi |
| :-- | :-- |
| `symbol` | Semua trade pada pair tersebut (default 24 jam terakhir) |
| `symbol` + `orderId` | Trade milik order tertentu (pakai `FullOrderID`) |
| `symbol` + `clientOrderId` | Trade milik order berdasarkan client ID |
| `symbol` + `startTime` | Trade sejak waktu tertentu |
| `symbol` + `endTime` | Trade hingga waktu tertentu |
| `symbol` + `startTime` + `endTime` | Trade dalam rentang waktu (max 7 hari) |


## Typed Error Handling (Cerdas Menghadapi Error API)
Library mengembalikan `*IndodaxError` yang bisa di-assert menggunakan `errors.As`. Bot Anda bisa mengambil keputusan logis tanpa perlu parsing string manual.

```go
import "errors"

_, err := client.SubmitOrder(ctx, req)
if err != nil {
    var apiErr *indodax.IndodaxError
    if errors.As(err, &apiErr) {
        // Error dari Indodax API (JSON error)
        switch {
        case apiErr.IsRateLimit():
            // Code -1003: Bot tahu harus sleep lalu retry
            time.Sleep(2 * time.Second)
        case apiErr.IsInsufficientBalance():
            // Code -4026: Stop trading pair ini
            log.Println("Saldo habis, stop trading")
            return
        case apiErr.IsInvalidTimestamp():
            // Code -1021: Clock drift, perlu sinkronisasi
            log.Println("Clock drift terdeteksi")
        case apiErr.IsInvalidSignature():
            // Code -1022: Cek ulang secret key
            log.Println("Signature invalid")
        case apiErr.IsOrderRejected():
            // Code -2010: Order ditolak
            log.Printf("Order rejected: %s", apiErr.Msg)
        default:
            log.Printf("API Error [%d]: %s", apiErr.Code, apiErr.Msg)
        }
    } else {
        // Error jaringan/sistem (bukan dari JSON Indodax)
        log.Printf("Network/System error: %v", err)
    }
    return
}
```

- 📌 **Helper Methods Error yang Tersedia:**

| Method | Code | Arti |
| :-- | :-- | :-- |
| `IsRateLimit()` | `-1003` | Too many requests |
| `IsInvalidCredentials()` | `-1002` | API key invalid / expired |
| `IsInvalidTimestamp()` | `-1021` | Timestamp di luar recvWindow |
| `IsInvalidSignature()` | `-1022` | HMAC signature invalid |
| `IsInsufficientBalance()` | `-4026` | Saldo tidak cukup |
| `IsOrderNotFound()` | `-2013` / `1112` | Order tidak ditemukan |
| `IsMarketSuspended()` | `-1016` | Pair sedang disuspend |
| `IsOrderRejected()` | `-2010` | Order ditolak |


## 🛠️ Arsitektur & Design Choices

| Komponen | Implementasi | Alasan Teknis |
| :-- | :-- | :-- |
| **Base URLs** | Per-client, default dari global var | Bisa di-override lewat `WithBaseURLPrivate` / `WithBaseURLPublic`; aman untuk multi-endpoint dan test paralel. |
| **Signing Payload** | Sorted Query String `GET` / Form Body `POST` | Sesuai protokol ketat Indodax TAPI v2. Salah satu saja = reject silent. |
| **Response Parsing** | Strict JSON Unmarshal + LimitReader (2MB) | Mencegah memory exhaustion dari response abnormal/DDoS ringan. |
| **Error Handling** | Typed `*IndodaxError` + wrapped errors (`%w`) | Mempertahankan stack trace debugging + keputusan logis di bot. |
| **HTTP Transport** | `myhttp` (library internal) | Ringan, fleksibel, retry & rate-limit built-in. |
| **HMAC Signing** | `hmacgo` (library internal) | Deterministik, URL-safe, zero-dependency eksternal. |


## 🧪 Testing

Unit tests menggunakan `httptest.Server` lokal (mock server). Tidak butuh koneksi internet asli. Validasi meliputi:  
1. Logika Signature (GET vs POST).
2. Presisi String Aset (`AssetRaw`).
3. Separation of Concerns (Public tidak bocor header auth).

```bash
go test -v ./...
```


## 📦 Data Types (Response)

SDK ini mengembalikan data mentah dari API dengan presisi tinggi. Berikut adalah struct utama yang akan Anda terima:

### 1. `OrderResult` (`BUY` & `SELL`)
Menyimpan detail transaksi. Angka desimal disimpan sebagai `json.Number` untuk mencegah *floating-point loss*.

| Field | Tipe | Deskripsi |
| :--- | :--- | :--- |
| `Symbol` | `string` | Trading pair symbol. |
| `OrderID` | `int64` | Unique identifier for the order. |
| `ClientOrderID` | `string` | Client-specified order ID (kalau diisi). |
| `Side` | `string` | Order side (`BUY` or `SELL`). |
| `Type` | `string` | Order type (`MARKET`). |
| `Price` | `json.Number` | Harga order (hanya ada untuk `LIMIT`; market bisa kosong). |
| `OrigQty` | `json.Number` | Original order quantity. |
| `ExecutedQty` | `json.Number` | Quantity yang sudah tereksekusi. |
| `CummulativeQuoteQty` | `json.Number` | Total nilai quote yang tereksekusi (mis. IDR), kalau dikirim API. |
| `FullOrderID` | `string` | System-generated order reference (`ethidr-market-6423`) |

### 2. `BalanceResult`
| Field | Tipe | Deskripsi |
| :--- | :--- | :--- |
| `IDR` | `float64` | Saldo IDR |
| `Asset` | `float64` | Saldo aset/coin |
| `AssetRaw` | `string` | Saldo aset **mentah** dari API. |

### 3. `TickerResponse` (dari `Ticker`)

Harga terakhir untuk satu pair. Menggunakan `json.Number` untuk mencegah *error parsing* tipe data.

Akses nilainya langsung dari field:
* `ticker.Symbol` (`string`)
* `ticker.Price.String()` — string asli, presisi aman
* `ticker.Price.Float64()` — konversi ke `float64` kalau perlu kalkulasi

### 4. `PairInfo`

| Field | Tipe | Deskripsi |
| :--- | :--- | :--- |
| `ID` | `string` | Nama pair (contoh: `ETHIDR`). |
| `MinQty` | `float64` | Batas minimum kuantitas yang boleh ditransaksikan. |

### 5. Fetch Trade History (Private - Signed GET)

Because Market Orders do not return an execution price directly in the initial response, you must use the `TradeHistory` endpoint (via `GET /api/v2/myTrades`) to retrieve the actual filled price. 

> [!NOTE]  
> To filter trades for a specific order, pass the `FullOrderID` (e.g., `ethidr-market-6423`) into the `FullOrderID` field. The SDK will automatically map this to the correct API parameter.

```go
req := indodax.TradeHistoryRequest{
    Symbol:      "ethidr",
    FullOrderID: "ethidr-market-6423", // Use the FullOrderID from your SubmitOrder response
}

trades, err := client.TradeHistory(ctx, req)
if err != nil {
    log.Printf("Error fetching trade history: %v", err)
} else if len(trades) > 0 {
    // trades[0].Price is a json.Number. Convert to float64 for calculations.
    execPrice, _ := strconv.ParseFloat(trades[0].Price.String(), 64)
    filledQty, _ := strconv.ParseFloat(trades[0].Qty.String(), 64)
    
    fmt.Printf("Actual Execution Price: Rp %.2f\n", execPrice)
    fmt.Printf("Filled Quantity: %.8f\n", filledQty)
}
```

### 6. `myTradesResponse`

Detail eksekusi trade fill dari `GET /api/v2/myTrades`. Semua angka desimal disimpan sebagai `json.Number` untuk menjaga presisi.

| Field | Tipe | Deskripsi |
| :-- | :-- | :-- |
| `TradeID` | `string` | Unique identifier for the trade. |
| `OrderID` | `string` | Full order ID (e.g., `ethidr-market-6423`). |
| `ClientOrderID` | `string` | Client-specified ID for the order. |
| `Symbol` | `string` | Trading pair symbol. |
| `Price` | `json.Number` | Harga eksekusi per unit base asset. |
| `Qty` | `json.Number` | Base asset quantity yang dieksekusi. |
| `QuoteQty` | `json.Number` | Total nilai trade dalam quote asset (IDR). |
| `Commission` | `json.Number` | Total fee + pajak yang dibayar. |
| `CommissionAsset` | `string` | Asset yang dipakai untuk bayar fee (IDR/USDT). |
| `IsBuyer` | `bool` | `true` jika akun Anda sebagai Buyer. |
| `IsMaker` | `bool` | `true` jika akun Anda sebagai Maker. |
| `Time` | `int64` | Timestamp eksekusi trade (Unix milliseconds). |

### 7. `IndodaxError` (Typed API Error)

Error terstruktur dari Indodax API. Bisa di-assert menggunakan `errors.As`.

| Field | Tipe | Deskripsi |
| :-- | :-- | :-- |
| `Code` | `int` | Kode error dari Indodax (e.g., `-1003`, `-4026`). |
| `Msg` | `string` | Pesan error dari Indodax. |

## 🤝 Support & Exchange

Silakan mendaftar melalui tautan resmi berikut:

👉 **[Daftar Akun Indodax](https://indodax.com/deeplink?page=register&id=AkaKen)**

Jika library ini membantu project bot trading anda, bisa juga **[Traktir ☕](https://saweria.co/AKaAturDompet)**.

*(Tautan di atas adalah link referral standar untuk pendaftaran akun baru di platform Indodax.)*
