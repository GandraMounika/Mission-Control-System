package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"sync"
	"time"
	"github.com/streadway/amqp"
)

const (
	ordersQueue = "orders_queue"
	statusQueue = "status_queue"
)

// Config from env
var (
	rabbitHost    = getEnv("RABBITMQ_HOST", "rabbitmq")
	rabbitUser    = getEnv("RABBITMQ_USER", "guest")
	rabbitPass    = getEnv("RABBITMQ_PASS", "guest")
	commanderURL  = getEnv("COMMANDER_URL", "http://commander:8000")
	unitID        = getEnv("UNIT_ID", "soldier-1")
	tokenTTL      = 30 * time.Second // matches commander
	refreshBefore = 5 * time.Second  // refresh token this much before expiry
	maxWorkers    = getEnvInt("WORKER_POOL", 1)
	minDur        = getEnvInt("MISSION_MIN_DURATION", 5)
	maxDur        = getEnvInt("MISSION_MAX_DURATION", 15)
	successRate   = 0.9
)

// runtime state
var (
	tokenMu    sync.RWMutex
	currentTok string
	expiry     time.Time
	httpClient = &http.Client{Timeout: 10 * time.Second}

	// AMQP publisher channel (shared)
	pubMu        sync.Mutex
	pubConn      *amqp.Connection
	pubChannel   *amqp.Channel
	pubConnected bool
)

type orderMsg struct {
	MissionID   string                 `json:"mission_id"`
	Objective   string                 `json:"objective,omitempty"`
	MissionData map[string]interface{} `json:"mission_data,omitempty"`
	Timestamp   string                 `json:"timestamp,omitempty"`
}

func main() {
	rand.Seed(time.Now().UnixNano())

	log.Printf("[SOLDIER] Starting worker (unit=%s)\n", unitID)

	// Start token refresher
	if err := fetchToken(); err != nil {
		log.Printf("[AUTH] initial token fetch failed: %v (will retry in background)", err)
	}
	go tokenRefresher()

	// Establish publishing connection (kept open)
	if err := initPublisher(); err != nil {
		log.Printf("[AMQP] failed to init publisher: %v (will try to re-init on publish)", err)
	}

	// Start consumer
	for {
		if err := consumeOrders(); err != nil {
			log.Printf("[AMQP] consumeOrders exited with error: %v — retrying in 5s", err)
			time.Sleep(5 * time.Second)
			continue
		}
		break
	}
}

// Helpers: env
func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		var i int
		if _, err := fmt.Sscanf(v, "%d", &i); err == nil {
			return i
		}
	}
	return fallback
}

// Token management
func fetchToken() error {
	url := fmt.Sprintf("%s/auth/request?unit_id=%s", commanderURL, unitID)

	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("token request status %d", resp.StatusCode)
	}

	var body struct {
		Token     string `json:"token"`
		ExpiresIn int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return err
	}
	if body.Token == "" {
		return errors.New("empty token in response")
	}

	tokenMu.Lock()
	currentTok = body.Token
	expiry = time.Now().Add(time.Duration(body.ExpiresIn) * time.Second)
	tokenMu.Unlock()

	log.Printf("[AUTH] obtained token %s... expires in %ds", currentTok[:8], body.ExpiresIn)
	return nil
}

func tokenRefresher() {
	// keep ensuring a valid token: refresh before expiry
	for {
		tokenMu.RLock()
		exp := expiry
		tokenMu.RUnlock()

		wait := time.Until(exp.Add(-refreshBefore))
		if wait <= 0 {
			// either expired or about to expire — fetch immediately
			if err := fetchToken(); err != nil {
				log.Printf("[AUTH] token refresh failed: %v", err)
				time.Sleep(3 * time.Second)
				continue
			}
			continue
		}
		// sleep until the refresh window or until a shorter interval
		if wait > 10*time.Second {
			// sleep but wake periodically in case something changes
			time.Sleep(10 * time.Second)
		} else {
			time.Sleep(wait)
		}
	}
}

func getToken() (string, time.Time) {
	tokenMu.RLock()
	defer tokenMu.RUnlock()
	return currentTok, expiry
}

// AMQP publisher init / publish
func initPublisher() error {
	pubMu.Lock()
	defer pubMu.Unlock()

	if pubConnected && pubConn != nil && pubChannel != nil {
		return nil
	}

	url := fmt.Sprintf("amqp://%s:%s@%s:5672/", rabbitUser, rabbitPass, rabbitHost)
	conn, err := amqp.Dial(url)
	if err != nil {
		return fmt.Errorf("amqp dial publisher: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return fmt.Errorf("open channel publisher: %w", err)
	}
	// declare status queue durable
	if _, err := ch.QueueDeclare(statusQueue, true, false, false, false, nil); err != nil {
		ch.Close()
		conn.Close()
		return fmt.Errorf("queue declare: %w", err)
	}

	pubConn = conn
	pubChannel = ch
	pubConnected = true
	return nil
}

func safePublishStatus(missionID, status string) bool {
	// ensure token exists
	tok, _ := getToken()
	if tok == "" {
		log.Printf("[PUBLISH] no token, cannot publish status for %s", missionID)
		return false
	}

	// ensure publisher is initialized
	if err := initPublisher(); err != nil {
		log.Printf("[PUBLISH] initPublisher failed: %v", err)
		// try once more after short sleep
		time.Sleep(1 * time.Second)
		if err := initPublisher(); err != nil {
			log.Printf("[PUBLISH] initPublisher (retry) failed: %v", err)
			return false
		}
	}

	// prepare message
	msg := map[string]interface{}{
		"mission_id": missionID,
		"status":     status,
		"token":      tok,
		"timestamp":  time.Now().UTC().Format(time.RFC3339),
	}

	b, _ := json.Marshal(msg)

	pubMu.Lock()
	defer pubMu.Unlock()
	if pubChannel == nil {
		log.Printf("[PUBLISH] channel nil")
		return false
	}
	err := pubChannel.Publish("", statusQueue, false, false, amqp.Publishing{
		ContentType:  "application/json",
		Body:         b,
		DeliveryMode: amqp.Persistent,
	})
	if err != nil {
		log.Printf("[PUBLISH] publish error: %v", err)
		// try to reset publisher next time
		_ = resetPublisher()
		return false
	}
	return true
}

func resetPublisher() error {
	pubMu.Lock()
	defer pubMu.Unlock()
	if pubChannel != nil {
		_ = pubChannel.Close()
		pubChannel = nil
	}
	if pubConn != nil {
		_ = pubConn.Close()
		pubConn = nil
	}
	pubConnected = false
	return nil
}

// AMQP consumer: consume orders and schedule execution
func consumeOrders() error {
	url := fmt.Sprintf("amqp://%s:%s@%s:5672/", rabbitUser, rabbitPass, rabbitHost)
	conn, err := amqp.Dial(url)
	if err != nil {
		return fmt.Errorf("amqp dial consumer: %w", err)
	}
	defer func() {
		_ = conn.Close()
	}()

	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open channel consumer: %w", err)
	}
	defer ch.Close()

	_, err = ch.QueueDeclare(ordersQueue, true, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("queue declare consumer: %w", err)
	}

	// prefetch to allow concurrency
	prefetch := int(maxWorkers)
	if prefetch < 1 {
		prefetch = 1
	}
	if err := ch.Qos(prefetch, 0, false); err != nil {
		log.Printf("[AMQP] qos error: %v", err)
	}

	msgs, err := ch.Consume(ordersQueue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume: %w", err)
	}

	log.Printf("[AMQP] waiting for orders on %s (prefetch=%d).", ordersQueue, prefetch)

	sem := make(chan struct{}, maxWorkers) // limit concurrent mission goroutines

	for d := range msgs {
		// parse order
		var o orderMsg
		if err := json.Unmarshal(d.Body, &o); err != nil {
			log.Printf("[AMQP] invalid order payload: %v", err)
			d.Ack(false) // discard invalid
			continue
		}
		log.Printf("[ORDER] received mission %s objective=%s", o.MissionID, o.Objective)

		// schedule execution
		sem <- struct{}{}
		go func(delivery amqp.Delivery, order orderMsg) {
			defer func() { <-sem }()
			// run mission
			executeMission(order.MissionID, order)
			// ack delivery (we ack after scheduling; if you prefer ack after final status is sent, adjust)
			_ = delivery.Ack(false)
		}(d, o)
	}

	// if msgs channel closes, exit and reconnect
	return nil
}

// Mission execution
func executeMission(missionID string, order orderMsg) {
	log.Printf("[MISSION] %s: starting (objective=%s)", missionID, order.Objective)

	// IN_PROGRESS
	if !safePublishStatus(missionID, "IN_PROGRESS") {
		log.Printf("[MISSION] %s: failed to publish IN_PROGRESS", missionID)
	}

	// simulate work
	duration := time.Duration(rand.Intn(maxDur-minDur+1)+minDur) * time.Second
	time.Sleep(duration)

	// decide outcome
	final := "COMPLETED"
	if rand.Float64() > successRate {
		final = "FAILED"
	}

	// publish final
	if !safePublishStatus(missionID, final) {
		log.Printf("[MISSION] %s: failed to publish final status %s", missionID, final)
	} else {
		log.Printf("[MISSION] %s: finished → %s", missionID, final)
	}
}
