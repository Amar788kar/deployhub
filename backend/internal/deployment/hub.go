package deployment

import "sync"

// Event types sent to log subscribers.
const (
	EventLog    = "log"
	EventStatus = "status"
)

// Event is one message for the subscribers of a deployment.
type Event struct {
	Type       string      `json:"type"`
	Log        *Log        `json:"log,omitempty"`
	Status     Status      `json:"status,omitempty"`
	Deployment *Deployment `json:"deployment,omitempty"`
	// Final is true when the deployment process is over and no more logs will come.
	Final bool `json:"final,omitempty"`
}

// subscriberBuffer is the number of events a slow subscriber may lag behind
// before it is dropped. A dropped client reconnects with ?after=<last id>.
const subscriberBuffer = 256

// Hub broadcasts deployment events to the WebSocket clients.
type Hub struct {
	mu   sync.Mutex
	subs map[int64]map[chan Event]struct{}
}

// NewHub returns an empty hub.
func NewHub() *Hub { return &Hub{subs: map[int64]map[chan Event]struct{}{}} }

// Subscribe returns a channel of events for one deployment. The channel is
// closed when cancel is called or when the subscriber falls too far behind.
func (h *Hub) Subscribe(deploymentID int64) (<-chan Event, func()) {
	ch := make(chan Event, subscriberBuffer)
	h.mu.Lock()
	if h.subs[deploymentID] == nil {
		h.subs[deploymentID] = map[chan Event]struct{}{}
	}
	h.subs[deploymentID][ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	return ch, func() { once.Do(func() { h.remove(deploymentID, ch) }) }
}

func (h *Hub) remove(deploymentID int64, ch chan Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if set, ok := h.subs[deploymentID]; ok {
		if _, ok := set[ch]; ok {
			delete(set, ch)
			close(ch)
		}
		if len(set) == 0 {
			delete(h.subs, deploymentID)
		}
	}
}

// Publish sends ev to every subscriber of the deployment without blocking.
func (h *Hub) Publish(deploymentID int64, ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[deploymentID] {
		select {
		case ch <- ev:
		default:
			delete(h.subs[deploymentID], ch)
			close(ch)
		}
	}
	if len(h.subs[deploymentID]) == 0 {
		delete(h.subs, deploymentID)
	}
}

// Subscribers returns the number of subscribers of a deployment.
func (h *Hub) Subscribers(deploymentID int64) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[deploymentID])
}
