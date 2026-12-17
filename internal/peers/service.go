package peers

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/awaleha/wg-messenger/internal/store"
)

// Service validates peer input and persists peers through the store.
type Service struct {
	store *store.Store
}

func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Add validates and stores a new peer.
func (s *Service) Add(name, ip string, port int, publicKey string) (Peer, error) {
	name = strings.TrimSpace(name)
	ip = strings.TrimSpace(ip)
	publicKey = strings.TrimSpace(publicKey)

	if err := ValidateName(name); err != nil {
		return Peer{}, err
	}
	if err := ValidateIP(ip); err != nil {
		return Peer{}, err
	}
	if err := ValidatePort(port); err != nil {
		return Peer{}, err
	}
	if err := ValidatePublicKey(publicKey); err != nil {
		return Peer{}, err
	}

	rec := store.PeerRecord{
		ID:        uuid.NewString(),
		Name:      name,
		PublicKey: publicKey,
		WGIP:      ip,
		Port:      port,
		CreatedAt: time.Now().UTC(),
	}
	if err := s.store.AddPeer(rec); err != nil {
		if errors.Is(err, store.ErrPeerExists) {
			return Peer{}, fmt.Errorf("peer %q already exists", name)
		}
		return Peer{}, err
	}
	return fromRecord(rec), nil
}

// Lookup returns the peer with the given name.
func (s *Service) Lookup(name string) (Peer, error) {
	rec, err := s.store.GetPeer(strings.TrimSpace(name))
	if err != nil {
		if errors.Is(err, store.ErrPeerNotFound) {
			return Peer{}, fmt.Errorf("unknown peer %q", name)
		}
		return Peer{}, err
	}
	return fromRecord(rec), nil
}

// List returns all peers ordered by name.
func (s *Service) List() ([]Peer, error) {
	recs, err := s.store.ListPeers()
	if err != nil {
		return nil, err
	}
	out := make([]Peer, 0, len(recs))
	for _, rec := range recs {
		out = append(out, fromRecord(rec))
	}
	return out, nil
}

// Remove deletes a peer by name.
func (s *Service) Remove(name string) error {
	if err := s.store.RemovePeer(strings.TrimSpace(name)); err != nil {
		if errors.Is(err, store.ErrPeerNotFound) {
			return fmt.Errorf("unknown peer %q", name)
		}
		return err
	}
	return nil
}

// Touch records that the peer was seen at t.
func (s *Service) Touch(name string, t time.Time) error {
	return s.store.TouchPeer(strings.TrimSpace(name), t)
}
