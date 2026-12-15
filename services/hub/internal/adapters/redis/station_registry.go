package redis

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/go-redis/redis/v8"
)

func stationOwnerKey(stationID string) string {
	return "stations:" + stationID + ":owner"
}

func stationMetaKey(stationID string) string {
	return "stations:" + stationID + ":meta"
}

func stationsByAddressKey(address string) string {
	return "stations:by_address:" + address
}

// StationRegistry keeps per-station ownership leases, tunnel addresses, and connection metadata
// in Redis so multiple hub instances share station state without scanning the keyspace.
type StationRegistry struct {
	client   redisClient.RedisClient
	leaseTTL time.Duration
}

// NewStationRegistry creates a Redis-backed station registry with the given lease TTL.
func NewStationRegistry(client redisClient.RedisClient, leaseTTL time.Duration) *StationRegistry {
	return &StationRegistry{client: client, leaseTTL: leaseTTL}
}

// Register records the station's metadata and acquires an ownership lease for instanceID.
func (r *StationRegistry) Register(ctx context.Context, station stations.Station, instanceID string) error {
	healthJSON, err := json.Marshal(station.Health)
	if err != nil { //coverage:ignore Health is plain JSON fields
		return err
	}

	_, err = r.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.SAdd(ctx, knownKey, station.ID)
		pipe.Set(ctx, stationOwnerKey(station.ID), instanceID, r.leaseTTL)
		pipe.HSet(ctx, stationMetaKey(station.ID), map[string]any{
			"address":      station.Address,
			"connected_at": station.ConnectedAt.UTC().Format(time.RFC3339Nano),
			"owner":        instanceID,
			"detached":     "0",
			"generation":   "0",
			"health":       string(healthJSON),
		})

		if station.Address != "" {
			pipe.SAdd(ctx, stationsByAddressKey(station.Address), station.ID)
		}

		return nil
	})

	return err
}

// RenewLease refreshes the ownership lease for stationID held by instanceID.
func (r *StationRegistry) RenewLease(ctx context.Context, stationID, instanceID string) error {
	return r.client.Set(ctx, stationOwnerKey(stationID), instanceID, r.leaseTTL)
}

// HasOwner reports whether any hub instance currently holds a live lease for stationID.
func (r *StationRegistry) HasOwner(ctx context.Context, stationID string) (bool, error) {
	_, err := r.client.Get(ctx, stationOwnerKey(stationID))
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}

		return false, err
	}

	return true, nil
}

// Owner returns the hub instance ID owning stationID, if any.
func (r *StationRegistry) Owner(ctx context.Context, stationID string) (string, bool, error) {
	owner, err := r.client.Get(ctx, stationOwnerKey(stationID))
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", false, nil
		}

		return "", false, err
	}

	return owner, owner != "", nil
}

// Address returns the tunnel address stationID registered from.
func (r *StationRegistry) Address(ctx context.Context, stationID string) (string, bool, error) {
	addr, err := r.client.HGet(ctx, stationMetaKey(stationID), "address")
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", false, nil
		}

		return "", false, err
	}

	return addr, addr != "", nil
}

// SetDetached updates the station's detached state and stream generation in Redis.
func (r *StationRegistry) SetDetached(ctx context.Context, stationID string, detached bool, generation uint64) error {
	detVal := "0"
	if detached {
		detVal = "1"
	}

	pipe := r.client.TxPipeline()
	pipe.HSet(ctx, stationMetaKey(stationID), map[string]any{
		"detached":   detVal,
		"generation": strconv.FormatUint(generation, 10),
	})
	_, err := pipe.Exec(ctx)

	return err
}

// DetachedAt returns stationID -> generation for detached stations that registered from address.
func (r *StationRegistry) DetachedAt(ctx context.Context, address string) (map[string]uint64, error) {
	if address == "" {
		return nil, nil
	}

	ids, err := r.client.SMembers(ctx, stationsByAddressKey(address))
	if err != nil || len(ids) == 0 {
		return nil, err
	}

	pipe := r.client.Pipeline()
	cmds := make(map[string]*redis.StringStringMapCmd, len(ids))

	for _, id := range ids {
		cmds[id] = pipe.HGetAll(ctx, stationMetaKey(id))
	}

	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) { //coverage:ignore Redis failing between two calls of one operation
		return nil, err
	}

	out := map[string]uint64{}

	for _, id := range ids {
		meta, err := cmds[id].Result()
		if err != nil || len(meta) == 0 {
			continue
		}

		if meta["address"] == address && meta["detached"] == "1" {
			gen, _ := strconv.ParseUint(meta["generation"], 10, 64)
			out[id] = gen
		}
	}

	return out, nil
}

// Unregister removes the station's registry metadata and address index from Redis.
func (r *StationRegistry) Unregister(ctx context.Context, stationID string) error {
	addr, _, _ := r.Address(ctx, stationID)

	_, err := r.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(ctx, stationOwnerKey(stationID), stationMetaKey(stationID))

		if addr != "" {
			pipe.SRem(ctx, stationsByAddressKey(addr), stationID)
		}

		return nil
	})

	return err
}
