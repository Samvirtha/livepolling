// Load test: fires N concurrent votes with distinct voter IDs at a fresh
// poll, then verifies the final counts are exactly correct.
//
//	go run ./cmd/loadtest -base http://localhost:8080 -n 500 -c 50
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	base := flag.String("base", "http://localhost:8080", "base URL of the API")
	n := flag.Int("n", 500, "total votes to send")
	c := flag.Int("c", 50, "concurrent workers")
	options := flag.Int("options", 3, "number of poll options")
	flag.Parse()

	if err := run(*base, *n, *c, *options); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}

func run(base string, n, c, options int) error {
	client := &http.Client{Timeout: 15 * time.Second}

	// 1. Fresh owner account (random email so reruns never collide).
	email := fmt.Sprintf("loadtest-%d@test.io", time.Now().UnixNano())
	token, err := signup(client, base, email)
	if err != nil {
		return err
	}

	// 2. Fresh poll.
	optLabels := make([]string, options)
	for i := range optLabels {
		optLabels[i] = fmt.Sprintf("Option %d", i)
	}
	pollID, err := createPoll(client, base, token, "Load test: which option wins?", optLabels)
	if err != nil {
		return err
	}
	fmt.Printf("poll %s created with %d options\n", pollID, options)

	// 3. Fire n votes, round-robin over options so expected counts are exact.
	var (
		wg      sync.WaitGroup
		okCount atomic.Int64
		failLog = make(chan string, n)
		start   = time.Now()
	)
	jobs := make(chan int)
	for w := 0; w < c; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				voter := fmt.Sprintf("voter-load-%06d", i)
				opt := i % options
				if err := vote(client, base, pollID, voter, opt); err != nil {
					failLog <- fmt.Sprintf("vote %d: %v", i, err)
					continue
				}
				okCount.Add(1)
			}
		}()
	}
	for i := 0; i < n; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	close(failLog)
	elapsed := time.Since(start)

	for f := range failLog {
		fmt.Println("  error:", f)
	}

	fmt.Printf("sent %d votes in %v (%.0f votes/sec), %d accepted\n",
		n, elapsed.Round(time.Millisecond), float64(n)/elapsed.Seconds(), okCount.Load())

	// 4. Wait for Redis/Mongo to settle, then fetch final results.
	time.Sleep(500 * time.Millisecond)
	results, err := getResults(client, base, pollID)
	if err != nil {
		return err
	}

	// 5. Verify exactness.
	pass := true
	fmt.Println("\nexpected -> actual:")
	for i := 0; i < options; i++ {
		expected := int64(n / options)
		if i < n%options {
			expected++
		}
		actual := results.Counts[fmt.Sprintf("%d", i)]
		mark := "✓"
		if actual != expected {
			mark = "✗ MISMATCH"
			pass = false
		}
		fmt.Printf("  option %d: %d -> %d %s\n", i, expected, actual, mark)
	}
	if results.Total != int64(n) {
		fmt.Printf("  total: %d -> %d ✗ MISMATCH\n", n, results.Total)
		pass = false
	}

	// Cross-check Redis counters against Mongo (source of truth).
	if err := verifyMongo(client, base, token, pollID, n, options); err != nil {
		return err
	}

	if !pass {
		return fmt.Errorf("counts did not match expectations")
	}
	fmt.Printf("\nPASS: %d/%d votes counted, Redis == Mongo, totals exact\n", okCount.Load(), n)
	return nil
}

func signup(client *http.Client, base, email string) (string, error) {
	body, _ := json.Marshal(map[string]string{"email": email, "password": "supersecret1"})
	res, err := client.Post(base+"/api/auth/signup", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var out struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.Token == "" {
		return "", fmt.Errorf("signup: status %d", res.StatusCode)
	}
	return out.Token, nil
}

func createPoll(client *http.Client, base, token, question string, options []string) (string, error) {
	body, _ := json.Marshal(map[string]any{"question": question, "options": options})
	req, _ := http.NewRequest(http.MethodPost, base+"/api/polls", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.ID == "" {
		return "", fmt.Errorf("create poll: status %d", res.StatusCode)
	}
	return out.ID, nil
}

func vote(client *http.Client, base, pollID, voter string, option int) error {
	body, _ := json.Marshal(map[string]any{"option_index": option, "voter_id": voter})
	res, err := client.Post(fmt.Sprintf("%s/api/polls/%s/vote", base, pollID), "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

type results struct {
	Counts map[string]int64 `json:"counts"`
	Total  int64            `json:"total"`
}

func getResults(client *http.Client, base, pollID string) (*results, error) {
	res, err := client.Get(fmt.Sprintf("%s/api/polls/%s", base, pollID))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var out struct {
		Results *results `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.Results == nil {
		return nil, fmt.Errorf("get results: status %d", res.StatusCode)
	}
	return out.Results, nil
}

// verifyMongo reads the owner dashboard (Mongo aggregation) and checks the
// totals agree with what Redis served, proving both layers see the same truth.
func verifyMongo(client *http.Client, base, token, pollID string, n, options int) error {
	req, _ := http.NewRequest(http.MethodGet, base+"/api/polls", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var out struct {
		Polls []struct {
			ID      string `json:"id"`
			Results *struct {
				Total int64 `json:"total"`
			} `json:"results"`
		} `json:"polls"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return err
	}
	for _, p := range out.Polls {
		if p.ID == pollID {
			if p.Results == nil || p.Results.Total != int64(n) {
				return fmt.Errorf("mongo aggregation total %v != %d", p.Results, n)
			}
			fmt.Printf("mongo aggregation total: %d ✓ (matches Redis)\n", p.Results.Total)
			return nil
		}
	}
	_ = options
	return fmt.Errorf("poll %s not found in owner list", pollID)
}
