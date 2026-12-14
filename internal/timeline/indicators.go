package timeline

import (
	"context"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const MaxFeedBytes = 2 << 20
const maxIndicators = 10000

type Indicator struct {
	Original, Value, Kind, Source, Date, Assessment string
	Line                                            int
}
type FeedResult struct {
	Added, Duplicates, Rejected int
	Problems                    []string
	Canceled                    bool
}

func hostValue(s string) (string, string) {
	s = strings.TrimSuffix(strings.ToLower(s), ".")
	if ip, err := netip.ParseAddr(s); err == nil && ip.Zone() == "" {
		return "IP", ip.Unmap().String()
	}
	if !strings.Contains(s, ".") || len(s) > 253 {
		return "", ""
	}
	parts := strings.Split(s, ".")
	if strings.Trim(parts[len(parts)-1], "0123456789") == "" {
		return "", ""
	}
	for _, part := range parts {
		if len(part) == 0 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return "", ""
		}
		for _, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", ""
			}
		}
	}
	return "Host", s
}

func normalizeIndicator(v string) (kind, value, host string) {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 4096 || strings.IndexFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return
	}
	if strings.Contains(v, "://") {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || strings.HasSuffix(u.Host, ":") {
			return
		}
		k, h := hostValue(u.Hostname())
		if k == "" {
			return
		}
		port := u.Port()
		u.Host = h
		if strings.Contains(h, ":") {
			u.Host = "[" + h + "]"
		}
		if p := port; p != "" {
			n, err := strconv.ParseUint(p, 10, 16)
			if err != nil || n == 0 {
				return
			}
			if !(n == 443 && u.Scheme == "https" || n == 80 && u.Scheme == "http") {
				u.Host += ":" + strconv.Itoa(int(n))
			}
		}
		if u.Path == "" {
			u.Path = "/"
		}
		return "URL", u.String(), h
	}
	if typ := map[int]string{32: "MD5", 40: "SHA1", 64: "SHA256"}[len(v)]; typ != "" {
		if _, err := hex.DecodeString(v); err == nil {
			return typ, strings.ToLower(v), ""
		}
	}
	kind, value = hostValue(v)
	return
}

// Keep separate sources and assessments for the same value. Repeated uploads
// of the same feed should never inflate the number of matches or alerts.
func ParseIndicators(existing []Indicator, input, source string, now time.Time) ([]Indicator, FeedResult, error) {
	var result FeedResult
	if len(input) > MaxFeedBytes {
		return existing, result, errors.New("use an indicator file up to 2 MiB")
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(input, "\ufeff")))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	out := append([]Indicator(nil), existing...)
	seen := map[[4]string]bool{}
	for _, i := range existing {
		seen[[4]string{i.Value, i.Source, i.Date, i.Assessment}] = true
	}
	reject := func(line int, reason string) {
		result.Rejected++
		if len(result.Problems) < 8 {
			result.Problems = append(result.Problems, fmt.Sprintf("Line %d · %s", line, reason))
		}
	}
	columns := map[string]int{}
	for n := 0; ; n++ {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return existing, FeedResult{}, fmt.Errorf("check CSV quotes and separators. %w", err)
		}
		if n == 0 {
			for idx, c := range record {
				switch name := key(c); name {
				case "indicator", "value", "ioc":
					columns["value"] = idx
				case "source", "date", "assessment", "type":
					columns[name] = idx
				}
			}
			if _, ok := columns["value"]; ok {
				continue
			}
			columns = nil
		}
		line, _ := r.FieldPos(0)
		get := func(k string) string {
			if idx, ok := columns[k]; ok && idx < len(record) {
				return strings.TrimSpace(record[idx])
			}
			return ""
		}
		original := get("value")
		if columns == nil {
			if len(record) != 1 {
				reject(line, "Use one value per line or add a CSV header with Indicator, Source, Date, Assessment.")
				continue
			}
			original = strings.TrimSpace(record[0])
		}
		kind, value, _ := normalizeIndicator(original)
		if value == "" {
			reject(line, "Enter an IP, full hostname, HTTP(S) URL or MD5, SHA1 or SHA256 digest.")
			continue
		}
		if typ := get("type"); typ != "" && key(typ) != key(kind) && !(kind == "Host" && (key(typ) == "domain" || key(typ) == "hostname")) {
			reject(line, "The type and value disagree.")
			continue
		}
		src, day, verdict := get("source"), get("date"), strings.ToLower(get("assessment"))
		if src == "" {
			src = source
		}
		if len(src) > 256 {
			reject(line, "Limit the source name to 256 bytes.")
			continue
		}
		if day != "" {
			d, e := time.Parse(time.DateOnly, day)
			if e != nil || d.After(now.UTC()) {
				reject(line, "Use a date on or before today in YYYY-MM-DD format.")
				continue
			}
		}
		if verdict == "" {
			verdict = "unknown"
		}
		switch verdict {
		case "unknown", "malicious", "suspicious", "benign":
		default:
			reject(line, "Use malicious, suspicious, benign or unknown for Assessment.")
			continue
		}
		id := [4]string{value, src, day, verdict}
		if seen[id] {
			result.Duplicates++
			continue
		}
		if len(out) >= maxIndicators {
			return existing, FeedResult{}, errors.New("this case can hold up to 10,000 feed entries. Clear the previous list or reduce the file")
		}
		seen[id] = true
		out = append(out, Indicator{original, value, kind, src, day, verdict, line})
		result.Added++
	}
	return out, result, nil
}

type indicatorHit struct{ value, field string }

func indicatorHits(f fieldList, feeds map[string][]int) []indicatorHit {
	if len(feeds) == 0 {
		return nil
	}
	var hits []indicatorHit
	add := func(value, field string) {
		if len(feeds[value]) == 0 {
			return
		}
		for _, h := range hits {
			if h.value == value {
				return
			}
		}
		hits = append(hits, indicatorHit{value, field})
	}
	for _, p := range f {
		switch p.Key {
		case "remoteip", "localip", "sourceip", "ipaddress", "destinationipaddress", "destinationip", "sourceipaddress", "clientip", "remoteipaddress", "localipaddress":
			if ip, err := netip.ParseAddr(strings.TrimSpace(p.Value)); err == nil && ip.Zone() == "" {
				add(ip.Unmap().String(), p.Name)
			}
		case "remoteurl", "url", "domainname", "devicename", "hostname", "dnsquery", "queryname", "destinationhostname", "fileoriginurl", "fileoriginreferrerurl", "requesturl", "domain", "remotehostname":
			k, v, h := normalizeIndicator(p.Value)
			if k == "URL" || k == "Host" || k == "IP" {
				add(v, p.Name)
				add(h, p.Name+" (host)")
			}
		case "sha256", "sha1", "md5", "filesha256", "filesha1", "filemd5", "initiatingprocesssha256", "initiatingprocesssha1", "initiatingprocessmd5", "processsha256", "processsha1", "processmd5":
			k, v, _ := normalizeIndicator(p.Value)
			if k != "" && strings.HasSuffix(p.Key, strings.ToLower(k)) {
				add(v, p.Name)
			}
		}
	}
	return hits
}

func (s *Store) writeMatches(ctx context.Context, path string) (int, error) {
	if s.hunts == nil {
		return 0, errors.New("open a case first")
	}
	f, err := os.OpenFile(path, os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	err = w.Write([]string{"Indicator", "Type", "Original", "Source", "Line", "Date", "Assessment", "Conflict", "Event ID", "Timestamp", "Device", "Account", "Event source", "Field", "Activity"})
	n := 0
	for _, m := range s.hunts.matches {
		e := s.hunts.events[m.id]
		for _, idx := range s.hunts.feeds[m.value] {
			if err != nil {
				return 0, err
			}
			if err = ctx.Err(); err != nil {
				return 0, err
			}
			i := s.Work.Indicators[idx]
			cells := []string{i.Value, i.Kind, i.Original, i.Source, strconv.Itoa(i.Line), i.Date, i.Assessment, strconv.FormatBool(s.hunts.conflicts[m.value]), strconv.Itoa(m.id), e.Time, e.Device, e.Account, e.Source, m.field, e.Activity}
			for j, v := range cells {
				cells[j] = safeCell(v)
			}
			err = w.Write(cells)
			n++
		}
	}
	w.Flush()
	if err != nil {
		return 0, err
	}
	if err = w.Error(); err != nil {
		return 0, err
	}
	return n, f.Close()
}
