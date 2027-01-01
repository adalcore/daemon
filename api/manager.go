package api

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/adalspace/gohome/node"
)

type SessionManager struct {
	client   *node.NodeClient
	sessions map[node.NodeID]*Session
}

func NewSessionManager(socketDir string) (*SessionManager, error) {
	nodeClient, err := node.NewClient(socketDir)
	if err != nil {
		return nil, err
	}

	return &SessionManager{
		client:   nodeClient,
		sessions: map[node.NodeID]*Session{},
	}, nil
}

func (sm *SessionManager) serveSession(ctx context.Context, node *node.Node, session *Session) {
	if err := session.Wait(ctx); err != nil {
		log.Printf("INFO: session awaited with failure: %v\n", err)
		if err := sm.client.StopNode(node); err != nil {
			fmt.Printf("ERROR: Failed to stop node: %v\n", err)
		}
		if err := sm.client.RemoveNode(node); err != nil {
			fmt.Printf("ERROR: Failed to remove node: %v\n", err)
		}
		delete(sm.sessions, node.ID)
	}
}

func (sm *SessionManager) SessionPresent(nodeId node.NodeID) bool {
	_, present := sm.sessions[nodeId]
	return present
}

func (sm *SessionManager) Acknowledge(nodeId node.NodeID) error {
	session, present := sm.sessions[nodeId]
	if !present {
		return fmt.Errorf("No session for node with ID = '%s' found", nodeId)
	}

	return session.Acknowledge()
}

func (sm *SessionManager) Reject(nodeId node.NodeID, rejectErr error) error {
	session, present := sm.sessions[nodeId]
	if !present {
		return fmt.Errorf("No session for node with ID = '%s' found", nodeId)
	}

	return session.Reject(rejectErr)
}

func (sm *SessionManager) Attempt(nodeId node.NodeID) error {
	session, present := sm.sessions[nodeId]
	if !present {
		return fmt.Errorf("No session for node with ID = '%s' found", nodeId)
	}

	return session.Attempt()
}

// TODO: In future accept nodeID and fetch node information from db
func (sm *SessionManager) NewSession(config *node.NodeConfig, deadline time.Time, attempts int) (*Session, error) {
	node, err := sm.client.CreateNode(context.Background(), config)
	if err != nil {
		return nil, err
	}

	session := NewSession(deadline, attempts)
	if _, present := sm.sessions[node.ID]; present {
		return nil, fmt.Errorf("Node with ID = '%s' already has a session", node.ID)
	}

	sm.sessions[node.ID] = session
	go sm.serveSession(context.Background(), node, session)

	if err = sm.client.StartNode(node); err != nil {
		return nil, err
	}

	return session, nil
}
