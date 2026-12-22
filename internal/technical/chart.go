package technical

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/astrojerms/doct/internal/diagram"
)

type chartRecord struct {
	id, label, number string
	value             float64
	start, end        int
}

func newChartRecord(id, label, number string, start, end int) (chartRecord, error) {
	if !ValidKey(ChartValue, id) || strings.IndexByte(label, 0) >= 0 {
		return chartRecord{}, ErrUnsupported
	}
	// CSV permits signed decimal spellings that JSON does not (e.g. +.5),
	// but ParseFloat also permits Go-specific hex floats and separators.
	nonzero, exponent := false, false
	for i := range len(number) {
		switch c := number[i]; {
		case c >= '0' && c <= '9':
			nonzero = nonzero || !exponent && c != '0'
		case c == 'e' || c == 'E':
			exponent = true
		case c == '.' || c == '+' || c == '-':
		default:
			return chartRecord{}, ErrUnsupported
		}
	}
	value, err := strconv.ParseFloat(number, 64)
	// ParseFloat reports overflow but can round a nonzero decimal to zero
	// without an error. Digits in the exponent don't make a zero nonzero.
	if err != nil || value == 0 && nonzero {
		return chartRecord{}, ErrUnsupported
	}
	return chartRecord{id: id, label: label, number: number, value: value, start: start, end: end}, nil
}

func chartCSVReader(body string) *csv.Reader {
	r := csv.NewReader(strings.NewReader(body))
	r.FieldsPerRecord = 3
	r.ReuseRecord = true
	return r
}

// csv.Reader skips blank lines and consumes the trailing row separator. Neither
// belongs to the record, but line endings inside a quoted field do.
func readChartCSVRow(r *csv.Reader, body string) (fields []string, start, end int, err error) {
	start = int(r.InputOffset())
	fields, err = r.Read()
	if err != nil {
		return nil, 0, 0, err
	}
	end = int(r.InputOffset())
	for start < end {
		if body[start] == '\n' {
			start++
		} else if strings.HasPrefix(body[start:end], "\r\n") {
			start += 2
		} else {
			break
		}
	}
	switch body[end-1] {
	case '\n':
		end--
		if end > start && body[end-1] == '\r' {
			end--
		}
	case '\r':
		// csv.Reader silently drops a bare CR at EOF; it is not
		// an LF or CRLF separator.
		return nil, 0, 0, ErrUnsupported
	}
	return fields, start, end, nil
}

func readChartCSV(body string) ([]chartRecord, error) {
	r := chartCSVReader(body)
	header, _, _, err := readChartCSVRow(r, body)
	if err != nil || header[0] != "id" || header[1] != "label" || header[2] != "value" {
		return nil, ErrUnsupported
	}
	var records []chartRecord
	for {
		fields, start, end, err := readChartCSVRow(r, body)
		if err == io.EOF {
			return records, nil
		}
		if err != nil {
			return nil, ErrUnsupported
		}
		if len(records) == MaxElements {
			return nil, ErrLimit
		}
		record, err := newChartRecord(fields[0], fields[1], fields[2], start, end)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
}

func chartJSONDecoder(body string) *json.Decoder {
	d := json.NewDecoder(strings.NewReader(body))
	d.UseNumber()
	return d
}

func readChartJSONRow(d *json.Decoder, body string, start int) (chartRecord, error) {
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return chartRecord{}, ErrUnsupported
	}
	const (
		hasID = 1 << iota
		hasLabel
		hasValue
	)
	var id, label, number string
	seen := 0
	for d.More() {
		offset := int(d.InputOffset())
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok || !validJSONString(body[offset:int(d.InputOffset())], key) {
			return chartRecord{}, ErrUnsupported
		}
		offset = int(d.InputOffset())
		value, err := d.Token()
		if err != nil {
			return chartRecord{}, ErrUnsupported
		}
		if s, ok := value.(string); ok && !validJSONString(body[offset:int(d.InputOffset())], s) {
			return chartRecord{}, ErrUnsupported
		}
		switch key {
		case "id":
			var ok bool
			if id, ok = value.(string); !ok || seen&hasID != 0 {
				return chartRecord{}, ErrUnsupported
			}
			seen |= hasID
		case "label":
			var ok bool
			if label, ok = value.(string); !ok || seen&hasLabel != 0 {
				return chartRecord{}, ErrUnsupported
			}
			seen |= hasLabel
		case "value":
			n, ok := value.(json.Number)
			if !ok || seen&hasValue != 0 {
				return chartRecord{}, ErrUnsupported
			}
			number = n.String()
			seen |= hasValue
		default:
			return chartRecord{}, ErrUnsupported
		}
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') || seen != hasID|hasLabel|hasValue {
		return chartRecord{}, ErrUnsupported
	}
	return newChartRecord(id, label, number, start, int(d.InputOffset()))
}

func readChartJSON(body string) ([]chartRecord, error) {
	d := chartJSONDecoder(body)
	if token, err := d.Token(); err != nil || token != json.Delim('[') {
		return nil, ErrUnsupported
	}
	var records []chartRecord
	for d.More() {
		if len(records) == MaxElements {
			return nil, ErrLimit
		}
		// InputOffset is after the previous token, not necessarily at the
		// next object. The decoder validates all skipped separators.
		start := len(body) - len(strings.TrimLeft(body[int(d.InputOffset()):], " \t\r\n,"))
		record, err := readChartJSONRow(d, body, start)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	if token, err := d.Token(); err != nil || token != json.Delim(']') {
		return nil, ErrUnsupported
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, ErrUnsupported
	}
	return records, nil
}

func chartMember(key, quote string) bool {
	if strings.HasPrefix(quote, "{") {
		record, err := readChartJSONRow(chartJSONDecoder(quote), quote, 0)
		if err == nil && record.end == len(quote) && record.id == key {
			return true
		}
	}
	// A CSV ID may also begin with '{'. Only accept a quote comprising one
	// complete record with no header, separator, or neighboring content.
	fields, start, end, err := readChartCSVRow(chartCSVReader(quote), quote)
	if err != nil || start != 0 || end != len(quote) || fields[0] != key {
		return false
	}
	_, err = newChartRecord(fields[0], fields[1], fields[2], start, end)
	return err == nil
}

func parseChart(body string, csv bool) (Preview, error) {
	var records []chartRecord
	var err error
	if csv {
		records, err = readChartCSV(body)
	} else {
		records, err = readChartJSON(body)
	}
	if err != nil {
		return Preview{}, err
	}
	if len(records) == 0 {
		return Preview{Markup: `<p class="technical-chart">No chart values.</p>`}, nil
	}

	counts := make(map[string]int, len(records))
	var low, high float64
	for _, record := range records {
		counts[record.id]++
		low = math.Min(low, record.value)
		high = math.Max(high, record.value)
	}
	// Normalize before subtracting bounds: the distance between two
	// opposite finite extremes may overflow even though each is finite.
	magnitude := math.Max(-low, high)
	if magnitude == 0 {
		magnitude = 1
	}
	low, high = low/magnitude, high/magnitude
	units, zero := 0.0, 50.0
	if low != high {
		units = 98 / (high - low)
		zero = 1 - low*units
	}

	var markup strings.Builder
	markup.WriteString(`<div class="technical-chart"><p>The vertical line marks zero.</p><ul>`)
	elements := make([]diagram.Element, len(records))
	for i, record := range records {
		label := record.label
		if label == "" {
			label = record.id
		}
		description := label
		if label != record.id {
			description = record.id + ": " + label
		}
		e := diagram.Element{Kind: ChartValue, Key: record.id, Description: description + " = " + record.number, Start: record.start, End: record.end}
		if counts[record.id] > 1 {
			e.Reason = "ambiguous"
		}
		elements[i] = e

		fmt.Fprintf(&markup, `<li data-element="%d"><bdi>%s</bdi>: <bdi>%s</bdi><div><svg aria-hidden="true" focusable="false" width="100%%" height="16" viewBox="0 0 100 16" preserveAspectRatio="none">`, i, html.EscapeString(label), html.EscapeString(record.number))
		if record.value != 0 {
			width := math.Abs(record.value/magnitude) * units
			x := zero
			if record.value < 0 {
				x -= width
			}
			fmt.Fprintf(&markup, `<rect x="%.4f" y="3" width="%.4f" height="10" fill="currentColor"/>`, x, width)
		}
		fmt.Fprintf(&markup, `<line x1="%.4f" x2="%.4f" y1="0" y2="16" stroke="currentColor" vector-effect="non-scaling-stroke"/></svg></div></li>`, zero, zero)
		if markup.Len()+len(`</ul></div>`) > MaxOutput {
			return Preview{}, ErrLimit
		}
	}
	markup.WriteString(`</ul></div>`)
	return Preview{Markup: markup.String(), Elements: elements}, nil
}
