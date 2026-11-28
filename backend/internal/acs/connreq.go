package acs

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/tikman/olt-provisioning/internal/models"
	"go.uber.org/zap"
)

// WakeChannel is the Redis channel a device id is published on to have acsd
// send it a Connection Request.
const WakeChannel = "acs:wake"

// connReqTimeout bounds one Connection Request; a CPE answers at once or not at all.
const connReqTimeout = 5 * time.Second

// ErrCRNotAllowed is a Connection Request URL acsd will not call.
var ErrCRNotAllowed = errors.New("acs: connection request URL not allowed")

// ConnReq sends Connection Requests, only to IP addresses inside Allowed. The
// URL comes from the CPE's own Inform, so without that check a forged Inform
// could make acsd call anything it can reach.
type ConnReq struct {
	Store   *Store
	Allowed []*net.IPNet
	Client  *http.Client
}

// NewConnReq returns a ConnReq whose client times out and follows no redirects.
func NewConnReq(s *Store, allowed []*net.IPNet) *ConnReq {
	return &ConnReq{Store: s, Allowed: allowed, Client: &http.Client{
		Timeout:       connReqTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ParseCIDRs parses a list of networks.
func ParseCIDRs(list []string) ([]*net.IPNet, error) {
	out := make([]*net.IPNet, 0, len(list))
	for _, item := range list {
		_, n, err := net.ParseCIDR(strings.TrimSpace(item))
		if err != nil {
			return nil, fmt.Errorf("parse CIDR %q: %w", item, err)
		}
		out = append(out, n)
	}
	return out, nil
}

// Wake sends a device a Connection Request, so it opens a session now.
func (c *ConnReq) Wake(ctx context.Context, deviceID uuid.UUID) error {
	d, err := c.Store.DeviceByID(deviceID)
	if err != nil {
		return err
	}
	if d.State != models.ACSStateActive || d.CRUsername == "" {
		return fmt.Errorf("acs: device %s cannot be woken in state %s", d.DeviceKey, d.State)
	}
	if err := c.check(d.CRURL); err != nil {
		return err
	}
	pass, err := c.Store.CRPassword(d)
	if err != nil {
		return err
	}
	status, err := DigestGet(ctx, c.Client, d.CRURL, d.CRUsername, pass)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusNoContent {
		return fmt.Errorf("acs: connection request to %s answered %d", d.DeviceKey, status)
	}
	return nil
}

func (c *ConnReq) check(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("%w: %q", ErrCRNotAllowed, raw)
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil {
		return fmt.Errorf("%w: %q is not an IP address", ErrCRNotAllowed, u.Hostname())
	}
	for _, n := range c.Allowed {
		if n.Contains(ip) {
			return nil
		}
	}
	return fmt.Errorf("%w: %s is outside the allowed networks", ErrCRNotAllowed, ip)
}

// Listen wakes every device whose id is published on WakeChannel, until ctx ends.
func (c *ConnReq) Listen(ctx context.Context, rdb *redis.Client, log *zap.Logger) {
	sub := rdb.Subscribe(ctx, WakeChannel)
	defer sub.Close()
	messages := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-messages:
			if !ok {
				return
			}
			c.wakePayload(ctx, msg.Payload, log)
		}
	}
}

func (c *ConnReq) wakePayload(ctx context.Context, payload string, log *zap.Logger) {
	id, err := uuid.Parse(payload)
	if err != nil {
		log.Warn("Ignoring wake for a malformed device id", zap.String("payload", payload))
		return
	}
	if err := c.Wake(ctx, id); err != nil {
		log.Warn("Connection request failed", zap.String("device", id.String()), zap.Error(err))
	}
}
