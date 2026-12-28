package ws

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"

	"github.com/redis/go-redis/v9"
)

type Publisher interface {
	Publish(ctx context.Context, event Event) error
}

type RedisBus struct {
	client  *redis.Client
	channel string
	hub     *Hub
	id      string
}

func NewRedisBus(redisURL string, hub *Hub) (*RedisBus, error) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(opt)
	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, err
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	return &RedisBus{id: fmt.Sprintf("%x", id), client: client, channel: "queue_events", hub: hub}, nil
}

func (b *RedisBus) Publish(ctx context.Context, event Event) error {
	payload, err := json.Marshal(envelope{Event: event, Source: b.id})
	if err != nil {
		return err
	}
	return b.client.Publish(ctx, b.channel, payload).Err()
}

func (b *RedisBus) Run(ctx context.Context) {
	sub := b.client.Subscribe(ctx, b.channel)
	defer func() { _ = sub.Close() }()
	for {
		msg, err := sub.ReceiveMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("redis subscribe error: %v", err)
			continue
		}
		var event envelope
		if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
			log.Printf("redis payload error: %v", err)
			continue
		}
		if b.hub != nil && event.Source != b.id {
			b.hub.Broadcast(event.Event)
		}
	}
}

type envelope struct {
	Event
	Source string `json:"source"`
}
