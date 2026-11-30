package models

import "time"

type MQTTMessage struct {
	ID      *string    `json:"id"`
	Topic   *string    `json:"topic"`
	Payload *string    `json:"payload"`
	Time    *time.Time `json:"time"`
	QoS     *byte      `json:"qos"`
}

type MQTTQuery struct {
	Limit   *int
	Topic   *string
	Search  *string
	Channel *string
}

type MQTTIngress struct {
	Topic   *string
	Payload *[]byte
	QoS     *byte
}
