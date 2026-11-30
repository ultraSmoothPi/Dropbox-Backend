package models

type LineLinkStart struct {
	LIFFURL   string
	ExpiresAt string
}

type LineLinkStatus struct {
	Linked bool
}
