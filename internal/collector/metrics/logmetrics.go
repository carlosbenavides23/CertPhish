package metrics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type (
	// OperatorLogs is a map of operator names to a list of CT log urls, operated by said operator.
	OperatorLogs map[string][]string
	// OperatorMetric is a map of CT log urls to the number of certs processed by said log.
	OperatorMetric map[string]int64
	// CTMetrics is a map of operator names to a map of CT log urls to the number of certs processed by said log.
	CTMetrics map[string]OperatorMetric
	// CTCertIndex is a map of CT log urls to the last processed certficate index on the said log.
	CTCertIndex map[string]uint64
)

var (
	ProcessedCerts      int64
	ProcessedPrecerts   int64
	ParserRejected      int64
	AcquisitionExpired  int64
	AcquisitionCanceled int64
	Metrics             = LogMetrics{metrics: make(CTMetrics), index: make(CTCertIndex)}
)

// LogMetrics is a struct that holds a map of metrics for each CT log grouped by operator.
// Metrics can be accessed and written concurrently through the Get, Set and Inc methods.
type LogMetrics struct {
	mutex   sync.RWMutex
	metrics CTMetrics
	index   CTCertIndex
}

// GetCTMetrics returns a copy of the internal metrics map.
func (m *LogMetrics) GetCTMetrics() CTMetrics {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	// Using maps.copy() does not copy the nested maps.
	// That leads to an issue where simultaneous reads and writes to the same nested map can happen.
	copiedMap := make(CTMetrics)
	for operator, urls := range m.metrics {
		copiedMap[operator] = make(OperatorMetric)
		for url, count := range urls {
			//nolint:modernize
			copiedMap[operator][url] = count
		}
	}

	return copiedMap
}

// OperatorLogMapping returns a map of operator names to a list of CT logs.
func (m *LogMetrics) OperatorLogMapping() OperatorLogs {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	logOperators := make(map[string][]string, len(m.metrics))

	for operator, urls := range m.metrics {
		urlList := make([]string, len(urls))
		counter := 0

		for url := range urls {
			urlList[counter] = url
			counter++
		}

		logOperators[operator] = urlList
	}

	return logOperators
}

// Init initializes the internal metrics map with the given operator names and CT log urls if it doesn't exist yet.
func (m *LogMetrics) Init(operator, url string) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	// if the operator does not exist, create a new entry
	if _, ok := m.metrics[operator]; !ok {
		m.metrics[operator] = make(OperatorMetric)
	}

	// if the operator exists but the url does not, create a new entry
	if _, ok := m.metrics[operator][url]; !ok {
		m.metrics[operator][url] = 0
	}

}

// Get the metric for a given operator and ct url.
func (m *LogMetrics) Get(operator, url string) int64 {
	// Despite this being a getter, we still need to fully lock the mutex because we might modify the map if the requested operator does not exist.
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if _, ok := m.metrics[operator]; !ok {
		m.metrics[operator] = make(OperatorMetric)
	}

	return m.metrics[operator][url]
}

// Set the metric for a given operator and ct url.
func (m *LogMetrics) Set(operator, url string, value int64) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if _, ok := m.metrics[operator]; !ok {
		m.metrics[operator] = make(OperatorMetric)
	}

	m.metrics[operator][url] = value
}

// Inc the metric for a given operator and ct url.
func (m *LogMetrics) Inc(operator, url string, index uint64) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if _, ok := m.metrics[operator]; !ok {
		m.metrics[operator] = make(OperatorMetric)
	}

	m.metrics[operator][url]++

	m.index[url] = index
}

// GetAllCTIndexes returns a copy of the internal CT index map.
func (m *LogMetrics) GetAllCTIndexes() CTCertIndex {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	// make a copy of the index and return it, since map is a reference type
	copyOfIndex := make(CTCertIndex)
	maps.Copy(copyOfIndex, m.index)

	return copyOfIndex
}

// GetCTIndex returns the last cert index processed for a given CT url.
func (m *LogMetrics) GetCTIndex(url string) uint64 {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	index, ok := m.index[url]
	if !ok {
		return 0
	}

	return index
}

// SetCTIndex sets the index for a given CT url.
func (m *LogMetrics) SetCTIndex(url string, index uint64) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	log.Printf("Setting CT index for %s to %d\n", url, index)
	m.index[url] = index
}

// NormalizeKey preserves the existing URL-key convention.
func NormalizeKey(key string) string {
	key = strings.TrimPrefix(key, "https://")
	key = strings.TrimPrefix(key, "http://")
	return strings.TrimRight(key, "/")
}
func (m *LogMetrics) LookupCTIndex(key string) (uint64, bool) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	i, ok := m.index[key]
	return i, ok
}

// LoadCTIndex validates into a temporary map and never creates or overwrites a file.
func (m *LogMetrics) LoadCTIndex(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read checkpoint: %w", err)
	}
	indexes, err := decodeIndexes(data)
	if err != nil {
		return err
	}
	m.mutex.Lock()
	m.index = indexes
	m.mutex.Unlock()
	return nil
}
func decodeIndexes(data []byte) (CTCertIndex, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	token, err := d.Token()
	if err != nil {
		return nil, fmt.Errorf("checkpoint object: %w", err)
	}
	if token != json.Delim('{') {
		return nil, errors.New("checkpoint must be a non-null object")
	}
	result := make(CTCertIndex)
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, errors.New("invalid checkpoint key")
		}
		normalized := NormalizeKey(key)
		u, e := url.Parse("https://" + normalized)
		if e != nil || u.Hostname() == "" || strings.TrimSpace(key) != key || u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.Contains(normalized, "://") {
			return nil, fmt.Errorf("invalid checkpoint key %q", key)
		}
		if _, exists := result[normalized]; exists {
			return nil, fmt.Errorf("conflicting normalized checkpoint key %q", key)
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return nil, err
		}
		var index uint64
		if string(value) == "null" {
			return nil, errors.New("null checkpoint position")
		}
		if err = json.Unmarshal(value, &index); err != nil {
			return nil, fmt.Errorf("checkpoint position %q: %w", key, err)
		}
		result[normalized] = index
	}
	if _, err = d.Token(); err != nil {
		return nil, err
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, errors.New("trailing checkpoint data")
	}
	return result, nil
}

// All process-local saves share a writer lock, including different LogMetrics instances.
var checkpointWriter sync.Mutex

func (m *LogMetrics) SaveCertIndexes(path string) error {
	checkpointWriter.Lock()
	defer checkpointWriter.Unlock()
	return writeIndexes(path, m.GetAllCTIndexes())
}
func SaveIndexes(path string, indexes CTCertIndex) error {
	checkpointWriter.Lock()
	defer checkpointWriter.Unlock()
	return writeIndexes(path, indexes)
}
func writeIndexes(path string, indexes CTCertIndex) error {
	data, err := json.MarshalIndent(indexes, "", " ")
	if err != nil {
		return err
	}
	return replaceCheckpoint(path, data, defaultFileOps())
}
func (m *LogMetrics) SaveCertIndexesAtInterval(ctx context.Context, interval time.Duration, path string) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := m.SaveCertIndexes(path); err != nil {
				return err
			}
		}
	}
}

// Reset is only legal while the process-wide collector ownership guard is held.
func (m *LogMetrics) Reset() {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.metrics = make(CTMetrics)
	m.index = make(CTCertIndex)
	atomic.StoreInt64(&ProcessedCerts, 0)
	atomic.StoreInt64(&ProcessedPrecerts, 0)
	atomic.StoreInt64(&ParserRejected, 0)
	atomic.StoreInt64(&AcquisitionExpired, 0)
	atomic.StoreInt64(&AcquisitionCanceled, 0)
}

// GetProcessedCerts returns the total number of processed certificates.
func GetProcessedCerts() int64 {
	return atomic.LoadInt64(&ProcessedCerts)
}

// GetProcessedPrecerts returns the total number of processed precertificates.
func GetProcessedPrecerts() int64 {
	return atomic.LoadInt64(&ProcessedPrecerts)
}

// GetCertMetrics returns a copy of the internal metrics map.
func GetCertMetrics() CTMetrics {
	return Metrics.GetCTMetrics()
}

// GetLogOperators returns a map of operator names to a list of CT logs.
func GetLogOperators() map[string][]string {
	return Metrics.OperatorLogMapping()
}

// Snapshot copies synchronized per-log state. Process counters are atomic reads;
// the snapshot is diagnostic, not a transaction or consumer acknowledgement.
type Snapshot struct {
	Certificates, Precertificates                           int64
	ParserRejected, AcquisitionExpired, AcquisitionCanceled int64
	Counts                                                  CTMetrics
	Indexes                                                 CTCertIndex
}

func (m *LogMetrics) Snapshot() Snapshot {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	counts := make(CTMetrics, len(m.metrics))
	for operator, logs := range m.metrics {
		counts[operator] = maps.Clone(logs)
	}
	return Snapshot{ParserRejected: atomic.LoadInt64(&ParserRejected), AcquisitionExpired: atomic.LoadInt64(&AcquisitionExpired), AcquisitionCanceled: atomic.LoadInt64(&AcquisitionCanceled), Certificates: GetProcessedCerts(), Precertificates: GetProcessedPrecerts(), Counts: counts, Indexes: maps.Clone(m.index)}
}
