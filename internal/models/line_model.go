package models

type LineWebhookEvent struct {
	Type        string
	UserID      string
	MessageType string
	Text        string
	LinkResult  string
	Nonce       string
}

type LineLinkStart struct {
	FriendURL string
	ExpiresAt string
}

type LineLinkStatus struct {
	Linked bool
}
