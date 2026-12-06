package calc

import "strings"

// currencyAliases maps each currency to the spellings that name it. Symbols and uppercase
// codes match exactly; everything else matches case-insensitively.
var currencyAliases = []struct {
	code  string
	names []string
}{
	{"USD", n("$", "dollar", "dollars", "buck", "bucks", "usd")},
	{"EUR", n("€", "euro", "euros", "eur")},
	{"GBP", n("£", "sterling", "quid", "gbp")},
	{"JPY", n("¥", "yen", "jpy")},
	{"CNY", n("yuan", "rmb", "cny")},
	{"INR", n("₹", "rupee", "rupees", "inr")},
	{"RUB", n("₽", "ruble", "rubles")},
	{"KRW", n("₩", "won")},
	{"TRY", n("₺", "lira")},
	{"CHF", n("franc", "francs", "chf")},
	{"MXN", n("peso", "pesos")},
	{"PHP", n("₱")},
	{"BRL", n("real", "reais")},
	{"CAD", n("cad")},
	{"AUD", n("aud")},
	{"BTC", n("₿", "bitcoin", "bitcoins", "btc")},
	{"ETH", n("ether", "ethereum", "eth")},
}

// cryptoCodes are shown with up to 8 decimals and a code suffix.
var cryptoCodes = map[string]bool{
	"BTC": true, "ETH": true, "SOL": true, "BNB": true, "XRP": true, "ADA": true, "DOGE": true,
	"LTC": true, "DOT": true, "USDT": true, "USDC": true, "TRX": true, "AVAX": true, "LINK": true,
	"XMR": true,
}

// currencySymbols are the fiat currencies shown with a prefix symbol.
var currencySymbols = map[string]string{
	"USD": "$", "EUR": "€", "GBP": "£", "JPY": "¥", "INR": "₹", "KRW": "₩", "PHP": "₱",
}

// isoCodes are the active ISO 4217 codes. They are currencies even with no rate, so 100 SEK
// in USD reports "no rate for SEK" rather than reading as prose.
var isoCodes = strings.Fields(`
	AED AFN ALL AMD ANG AOA ARS AUD AWG AZN BAM BBD BDT BGN BHD BIF BMD BND BOB BRL BSD BTN
	BWP BYN BZD CAD CDF CHF CLP CNY COP CRC CUP CVE CZK DJF DKK DOP DZD EGP ERN ETB EUR FJD
	FKP GBP GEL GHS GIP GMD GNF GTQ GYD HKD HNL HTG HUF IDR ILS INR IQD IRR ISK JMD JOD JPY
	KES KGS KHR KMF KPW KRW KWD KYD KZT LAK LBP LKR LRD LSL LYD MAD MDL MGA MKD MMK MNT MOP
	MRU MUR MVR MWK MXN MYR MZN NAD NGN NIO NOK NPR NZD OMR PAB PEN PGK PHP PKR PLN PYG QAR
	RON RSD RUB RWF SAR SBD SCR SDG SEK SGD SHP SLE SOS SRD SSP STN SVC SYP SZL THB TJS TMT
	TND TOP TRY TTD TWD TZS UAH UGX USD UYU UZS VES VND VUV WST XAF XCD XOF XPF YER ZAR ZMW
	ZWL`)

// currencyRunes are the single-rune currency symbols the lexer splits off as words.
const currencyRunes = "$€£¥₹₽₩₺₿₱"

var currencyExact, currencyNames = buildCurrencies()

func buildCurrencies() (exact, lower map[string]string) {
	exact, lower = map[string]string{}, map[string]string{}
	for _, a := range currencyAliases {
		exact[a.code] = a.code
		for _, s := range a.names {
			if strings.ContainsAny(s, currencyRunes) {
				exact[s] = a.code
			} else {
				lower[s] = a.code
			}
		}
	}
	for c := range cryptoCodes {
		exact[c] = c
	}
	for _, c := range isoCodes {
		exact[c] = c
	}
	return exact, lower
}
