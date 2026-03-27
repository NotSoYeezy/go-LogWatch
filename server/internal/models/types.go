package models

import "time"

type LogEntry struct {
	Ts       time.Time         `json:"ts"`
	HostID   string            `json:"host_id"`
	HostName string            `json:"host_name"`
	Level    string            `json:"level"`
	Source   string            `json:"source"`
	Message  string            `json:"message"`
	Parsed   string            `json:"parsed"`
	Tags     map[string]string `json:"tags"`
}

type RawLogEntry struct {
	Ts      time.Time         `json:"ts"`
	Level   string            `json:"level"`
	Source  string            `json:"source"`
	Message string            `json:"message"`
	Parsed  map[string]any    `json:"parsed"`
	Tags    map[string]string `json:"tags"`
}

type IngestBatch struct {
	Host  string        `json:"host"`
	Batch []RawLogEntry `json:"batch"`
}

type Host struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Status       string         `json:"status"`
	IP           string         `json:"ip"`
	AgentVersion string         `json:"agent_version"`
	Tags         map[string]any `json:"tags"`
	LastSeen     *time.Time     `json:"last_seen"`
	CreatedAt    time.Time      `json:"created_at"`
}

type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	Disabled  bool      `json:"disabled"`
	CreatedAt time.Time `json:"created_at"`
	LastLogin *time.Time `json:"last_login"`
}

type RegisterAgentRequest struct {
	Name  string         `json:"name"`
	Token string         `json:"token"`
	Tags  map[string]any `json:"tags"`
}

type RegisterAgentResponse struct {
	HostID string `json:"host_id"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	User         User   `json:"user"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type LogSearchResponse struct {
	Logs    []LogEntry `json:"logs"`
	Total   int        `json:"total"`
	HasMore bool       `json:"has_more"`
}

type LogSearchParams struct {
	Q      string
	Host   string
	Level  string
	Source string
	From   time.Time
	To     time.Time
	Limit  int
	Offset int
	Order  string
}

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
