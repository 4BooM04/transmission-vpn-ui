package geoip

import (
	"encoding/json"
	"net"
	"net/http"
	"sync"

	"github.com/oschwald/maxminddb-golang"
)

// Country represents a resolved GeoIP country entry.
type Country struct {
	ISO  string `json:"iso"`
	Name string `json:"name"`
}

// Lookup provides thread-safe IP-to-country lookups backed by an MMDB file.
type Lookup struct {
	mu     sync.RWMutex
	reader *maxminddb.Reader
}

type mmdbRecord struct {
	Country struct {
		ISOCode string            `maxminddb:"iso_code"`
		Names   map[string]string `maxminddb:"names"`
	} `maxminddb:"country"`
}

// New opens an MMDB database at path. If path is empty, returns an empty Lookup.
func New(path string) (*Lookup, error) {
	if path == "" {
		return &Lookup{}, nil
	}
	r, err := maxminddb.Open(path)
	if err != nil {
		return nil, err
	}
	return &Lookup{reader: r}, nil
}

// Close releases the underlying MMDB reader.
func (l *Lookup) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.reader != nil {
		err := l.reader.Close()
		l.reader = nil
		return err
	}
	return nil
}

// CountryOf resolves an IP string to its Country. Returns "Unknown" for private or unmapped IPs.
func (l *Lookup) CountryOf(ipStr string) Country {
	ip := net.ParseIP(ipStr)
	if ip == nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() {
		return Country{Name: "Unknown"}
	}

	l.mu.RLock()
	r := l.reader
	l.mu.RUnlock()
	if r == nil {
		return Country{Name: "Unknown"}
	}

	var rec mmdbRecord
	if err := r.Lookup(ip, &rec); err != nil || rec.Country.ISOCode == "" {
		return Country{Name: "Unknown"}
	}
	name := rec.Country.Names["en"]
	if name == "" {
		name = rec.Country.ISOCode
	}
	return Country{
		ISO:  rec.Country.ISOCode,
		Name: name,
	}
}

type batchRequest struct {
	IPs []string `json:"ips"`
}

// Handler handles POST /api/geoip with {"ips": [...]} and returns a map of IP -> Country.
func (l *Lookup) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req batchRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		res := make(map[string]Country, len(req.IPs))
		for _, ip := range req.IPs {
			if _, seen := res[ip]; !seen {
				res[ip] = l.CountryOf(ip)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	}
}
