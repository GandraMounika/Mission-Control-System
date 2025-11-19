# Mission Control System

A distributed, asynchronous mission management system built using **Go (Commander)**, **Go (Soldier Workers)**, **RabbitMQ**, and a **React-based frontend**.  
This project simulates secure military-style mission execution, token‑based authentication, concurrency, worker scaling, and real‑time mission tracking.

---

## 🚀 Setup Instructions

### **Prerequisites**
- Docker installed  
- Docker Compose installed  
- Ports available:
  - **3000** → Frontend  
  - **8000** → Commander API  
  - **5672 / 15672** → RabbitMQ  

---

## ▶️ **Quick Start**

Start the entire application:
```bash
docker-compose up --build
```

### **Access the system**
| Service | URL |
|--------|------|
| **Frontend** | http://localhost:3000 |
| **Commander API** | http://localhost:8000 |
| **RabbitMQ Dashboard** | http://localhost:15672 (guest / guest) |

---

## 🧩 Services Overview

### **1. Commander (Go API) – Port 8000**
- Accepts missions  
- Tracks all mission statuses  
- Manages token-based authentication  
- Listens for worker updates via RabbitMQ  

### **2. Soldier Workers (Go)**
- Pull missions from RabbitMQ  
- Execute missions with controlled randomness  
- Report status back using tokens  
- Handles token refresh & retries  

### **3. RabbitMQ**
- Provides durable queues  
- Enables asynchronous communication  
- Queues:  
  - `orders_queue` → Commander → Soldiers  
  - `status_queue` → Soldiers → Commander  

### **4. Frontend (React)**
- Real-time mission visualization  
- Mission creation panel  
- Status tracking dashboard  

---

## 📡 API Documentation

### **Base URL**
```
http://localhost:8000
```

---

### **🔹 POST /missions**
Submit a mission.

**Request**
```json
{
  "objective": "Test mission"
}
```

**Response**
```json
{
  "mission_id": "uuid",
  "status": "QUEUED"
}
```

---

### **🔹 GET /missions**
Returns all missions.

---

### **🔹 GET /missions/{mission_id}**
Returns mission details by ID.

---

### **🔹 GET /health**
Health check endpoint.

---

## 🔐 Authentication – Token Based

Workers request tokens using:
```
POST /auth/request?unit_id=soldier-1
```

### Token Characteristics
- UUID4 secure tokens  
- Valid for **30 seconds**  
- Workers auto-refresh tokens every **25 seconds**  
- Tokens are required for sending mission status  

---

## 🧵 Mission Processing Flow

1. Client submits a mission  
2. Commander queues it in `orders_queue`  
3. Available soldier picks it up  
4. Worker updates status:
   - `QUEUED`
   - `IN_PROGRESS`
   - `COMPLETED`
   - `FAILED`
5. Commander stores latest status in memory  
6. Frontend fetches updates every 5 seconds  

---

## ⚙️ Design Rationale

| Component | Choice | Reason |
|----------|--------|--------|
| **Backend** | Go (Gin) | Fast, concurrent, minimal memory |
| **Worker** | Go | Built-in concurrency (goroutines) |
| **Broker** | RabbitMQ | Reliable, durable message queues |
| **Frontend** | React | Clean UI, reusable components |
| **Docker** | Compose | Easy multi-service orchestration |

---

### AI Tools Usage

- AI assisted in outlining the initial multi-service architecture, including Docker and RabbitMQ configuration.
- Helped generate boilerplate code for Go APIs, worker logic, message publishers/consumers, and React components.
- Suggested improvements for concurrency handling, worker lifecycle management, and asynchronous communication patterns.
- Provided guidance on implementing reliable error-handling mechanisms such as retries, acknowledgements, and token validation checks.
- Assisted in writing and formatting API documentation and organizing the overall README structure.
- Helped create automated testing files used to simulate mission flow, concurrency behaviour, and token operations.
- Supported improvements in documentation clarity, tone, and explanation quality throughout the project.


## 📄 Testing Overview

Automated tests verify:
- Single mission flow  
- Concurrent missions  
- Token refresh behavior  
- Message ordering & durable queue operations  

---

