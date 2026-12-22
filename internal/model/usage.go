package model

import (
	"strconv"
	"strings"
	"time"
)

// UsageDetail is one line of a recorded usage turn, kept for the local daily
// ledger shown in Settings → Account.
type UsageDetail struct {
	Title    string `json:"title,omitempty"`
	Quantity string `json:"quantity,omitempty"`
	Cost     string `json:"cost,omitempty"`
}

// UsageRecord is one completed assistant turn recorded in the local ledger.
type UsageRecord struct {
	MessageID string        `json:"message_id"`
	SessionID string        `json:"session_id,omitempty"`
	Title     string        `json:"title,omitempty"`
	Day       string        `json:"day"`
	CreatedAt int64         `json:"created_at"`
	Tokens    int64         `json:"tokens"`
	CostCNY   float64       `json:"cost_cny"`
	Details   []UsageDetail `json:"details,omitempty"`
}

// UsageDay groups recorded turns by local calendar day.
type UsageDay struct {
	Day     string
	Tokens  int64
	CostCNY float64
	Turns   int
	Records []UsageRecord
}

// ParseUsageQuantity extracts the integer token count from strings such as
// "3,968 tokens" or "1212".
func ParseUsageQuantity(s string) int64 {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	start := -1
	for i, r := range s {
		if r >= '0' && r <= '9' {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			n, _ := strconv.ParseInt(s[start:i], 10, 64)
			return n
		}
	}
	if start >= 0 {
		n, _ := strconv.ParseInt(s[start:], 10, 64)
		return n
	}
	return 0
}

// ParseUsageCost extracts the numeric amount from strings such as
// "0.00760236 元" or "0.000072".
func ParseUsageCost(s string) float64 {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	start, end := -1, -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if start < 0 {
			if (c >= '0' && c <= '9') || (c == '-' && i == 0) {
				start = i
				end = i + 1
			}
			continue
		}
		if (c >= '0' && c <= '9') || c == '.' {
			end = i + 1
			continue
		}
		break
	}
	if start >= 0 && end > start {
		v, _ := strconv.ParseFloat(strings.TrimSuffix(s[start:end], "."), 64)
		return v
	}
	return 0
}

// UsageSummary totals token quantities and CNY cost from a server usage
// breakdown, returning per-item details for the local ledger.
func UsageSummary(u *UsageBreakdown) (tokens int64, cost float64, details []UsageDetail) {
	if u == nil {
		return 0, 0, nil
	}
	for _, sec := range u.Sections {
		for _, it := range sec.Items {
			q := ParseUsageQuantity(it.Quantity)
			tokens += q
			title := strings.TrimSpace(it.Title)
			if title == "" {
				title = strings.TrimSpace(sec.Title)
			}
			details = append(details, UsageDetail{Title: title, Quantity: it.Quantity, Cost: it.Cost})
			cost += ParseUsageCost(it.Cost)
		}
	}
	for _, c := range u.Cost {
		v := ParseUsageCost(c.Value)
		cur := strings.ToUpper(strings.TrimSpace(c.Currency))
		if strings.Contains(cur, "USD") || strings.Contains(c.Value, "$") {
			v *= 7.2
		}
		if v > 0 {
			cost = v
			break
		}
	}
	return tokens, cost, details
}

// FormatTokens groups an integer with thousands separators.
func FormatTokens(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// IsOffPeak reports whether t falls in DeepSeek's discounted 00:30–08:30
// window (local time).
func IsOffPeak(t time.Time) bool {
	m := t.Hour()*60 + t.Minute()
	return m >= 30 && m < 8*60+30
}

// LocalUsageEstimate returns a conservative CNY estimate when the server did
// not include a usage breakdown.
func LocalUsageEstimate(tokens int64, when time.Time) (float64, []UsageDetail) {
	if tokens <= 0 {
		return 0, nil
	}
	price := 8.0
	if IsOffPeak(when) {
		price = 4.0
	}
	cost := float64(tokens) * price / 1e6
	return cost, []UsageDetail{{
		Title:    "输出（本地估算）",
		Quantity: FormatTokens(tokens) + " tokens",
		Cost:     strconv.FormatFloat(cost, 'f', -1, 64) + " 元",
	}}
}

// GenerationStat is a locally persisted generation-speed sample for one
// assistant turn. It survives restarts and expires after 15 days.
type GenerationStat struct {
	MessageID string  `json:"message_id"`
	SessionID string  `json:"session_id,omitempty"`
	CreatedAt int64   `json:"created_at"` // Unix milliseconds
	Speed     float64 `json:"speed"`      // tokens per second
	Tokens    int64   `json:"tokens"`     // completed turn's total tokens
	Elapsed   float64 `json:"elapsed"`    // generation seconds
}

// GenerationStatDays is how long speed/token/elapsed samples stay on disk.
const GenerationStatDays = 15

// SharedLink is a locally recorded share created from this app. The server
// share page is opened in the browser; this record powers the settings list.
type SharedLink struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CreatedAt int64  `json:"created_at"` // Unix milliseconds
}
