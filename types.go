package mailgoat

// Message represents a MailGoat message payload and response model.
type Message struct {
	ID          string   `json:"id,omitempty"`
	MessageID   string   `json:"message_id,omitempty"`
	To          []string `json:"to,omitempty"`
	Subject     string   `json:"subject,omitempty"`
	Body        string   `json:"body,omitempty"`
	FromAddress string   `json:"from_address,omitempty"`
	FromName    string   `json:"from_name,omitempty"`
	Status      string   `json:"status,omitempty"`
}

// SendResult is returned by Send.
type SendResult struct {
	MessageID string `json:"message_id"`
}

// BatchResult summarizes a BatchSend operation.
type BatchResult struct {
	Total      int            `json:"total"`
	Successful int            `json:"successful"`
	Failed     int            `json:"failed"`
	Results    []SendResult   `json:"results"`
	Errors     []error        `json:"-"`
	FailedTo   map[int]string `json:"failed_to"`
}
