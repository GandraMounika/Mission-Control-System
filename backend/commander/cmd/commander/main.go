package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/streadway/amqp"
)

var (
	mu       sync.Mutex
	missions = make(map[string]string) // mission_id -> status
	tokens   = make(map[string]int64)  // token -> unix expiry
)

// Queues / host from env (defaults)
var (
	rabbitHost = getEnv("RABBITMQ_HOST", "rabbitmq")
	rabbitUser = getEnv("RABBITMQ_USER", "guest")
	rabbitPass = getEnv("RABBITMQ_PASS", "guest")
)

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getChannel(queueName string) (*amqp.Connection, *amqp.Channel, error) {
	url := fmt.Sprintf("amqp://%s:%s@%s:5672/", rabbitUser, rabbitPass, rabbitHost)
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, nil, fmt.Errorf("amqp dial: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("open channel: %w", err)
	}
	_, err = ch.QueueDeclare(queueName, true, false, false, false, nil)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, nil, fmt.Errorf("queue declare: %w", err)
	}
	return conn, ch, nil
}

func main() {
	router := gin.Default()

	router.Use(func(c *gin.Context) {
    c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
    c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type")
    c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
    
    if c.Request.Method == "OPTIONS" {
        c.AbortWithStatus(204)
        return
    }
    c.Next()
    })


	// POST /auth/request?unit_id=...
	router.POST("/auth/request", func(c *gin.Context) {
		unitID := c.Query("unit_id")
		if unitID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "unit_id required"})
			return
		}
		token := uuid.New().String()
		expiry := time.Now().Add(30 * time.Second).Unix()

		mu.Lock()
		tokens[token] = expiry
		// cleanup expired tokens (simple)
		now := time.Now().Unix()
		for t, e := range tokens {
			if e < now {
				delete(tokens, t)
			}
		}
		mu.Unlock()

		log.Printf("[AUTH] Issued token %s for %s (expires in 30s)\n", token[:8], unitID)
		c.JSON(http.StatusOK, gin.H{"token": token, "expires_in": 30})
	})

	type missionReq struct {
		Objective string `json:"objective" binding:"required"`
		Unit      string `json:"unit,omitempty"`
	}

	// POST /missions
	router.POST("/missions", func(c *gin.Context) {
		var body missionReq
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload, 'objective' required"})
			return
		}

		missionID := uuid.New().String()

		mu.Lock()
		missions[missionID] = "QUEUED"
		mu.Unlock()

		conn, ch, err := getChannel("orders_queue")
		if err != nil {
			log.Println("[ERR] rabbitmq connect:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "cannot publish mission"})
			return
		}
		defer conn.Close()
		defer ch.Close()

		msgMap := map[string]interface{}{
			"mission_id": missionID,
			"objective":  body.Objective,
			"unit":       body.Unit,
			"timestamp":  time.Now().UTC().Format(time.RFC3339),
		}
		b, _ := json.Marshal(msgMap)
		if err := ch.Publish("", "orders_queue", false, false, amqp.Publishing{
			ContentType:  "application/json",
			Body:         b,
			DeliveryMode: amqp.Persistent,
		}); err != nil {
			log.Println("[ERR] publish:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "publish failed"})
			return
		}

		c.JSON(202, gin.H{"mission_id": missionID, "status": "QUEUED"})
	})

	// GET /missions (list all missions)
	router.GET("/missions", func(c *gin.Context) {
		mu.Lock()
		defer mu.Unlock()

		list := []map[string]interface{}{}
		for id, status := range missions {
			list = append(list, gin.H{
				"mission_id": id,
				"status":     status,
				"timestamp":  time.Now().UTC().Format(time.RFC3339),
			})
		}

		c.JSON(200, gin.H{"missions": list})
	})


	// GET /missions/:id
	router.GET("/missions/:id", func(c *gin.Context) {
		id := c.Param("id")
		mu.Lock()
		status, ok := missions[id]
		mu.Unlock()
		if !ok {
			c.JSON(404, gin.H{"error": "mission not found"})
			return
		}
		c.JSON(200, gin.H{"mission_id": id, "status": status})
	})

	// GET /health
	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})


	// Start listener in background
	go listenStatusQueue()

	port := getEnv("COMMANDER_PORT", "8000")
	addr := fmt.Sprintf(":%s", port)
	log.Printf("Commander API running on %s\n", addr)
	router.Run(addr)
}

func listenStatusQueue() {
	conn, ch, err := getChannel("status_queue")
	if err != nil {
		log.Fatalf("status listener connect: %v", err)
	}
	defer conn.Close()
	defer ch.Close()

	msgs, err := ch.Consume("status_queue", "", false, false, false, false, nil)
	if err != nil {
		log.Fatalf("status consume: %v", err)
	}
	log.Println("[COMMANDER] listening for status updates on status_queue...")
	for d := range msgs {
		var payload map[string]string
		if err := json.Unmarshal(d.Body, &payload); err != nil {
			log.Println("[STATUS] invalid payload:", err)
			// ack to avoid retry loop or nack depending on policy; here ack to drop invalid
			d.Ack(false)
			continue
		}
		token := payload["token"]
		mid := payload["mission_id"]
		status := payload["status"]

		mu.Lock()
		expiry, ok := tokens[token]
		if !ok || expiry < time.Now().Unix() {
			mu.Unlock()
			log.Printf("[SECURITY] invalid/expired token in status update (token=%s)\n", token[:8])
			// reject the message (nack, don't requeue)
			d.Nack(false, false)
			continue
		}
		// valid token → update mission if exists
		if _, exists := missions[mid]; exists {
			missions[mid] = status
			log.Printf("[STATUS] mission %s → %s (token %s)\n", mid[:8], status, token[:8])
		} else {
			log.Printf("[STATUS] mission %s not found\n", mid[:8])
		}
		mu.Unlock()
		d.Ack(false)
	}
}
