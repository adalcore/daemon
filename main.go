package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/adalspace/gohome/api"
	"github.com/adalspace/gohome/itp"
	"github.com/adalspace/gohome/node"
	"github.com/joho/godotenv"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		panic(err)
	}

	pwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}

	UCORE_SOCKET_DIR := filepath.Join(pwd, "socket/")

	apiSocketPath := filepath.Join(UCORE_SOCKET_DIR, "api.sock")
	listener, err := net.Listen("unix", apiSocketPath)
	if err != nil {
		panic(err)
	}

	server := itp.NewServer(listener)

	sessionManager, err := api.NewSessionManager(UCORE_SOCKET_DIR)
	if err != nil {
		panic(err)
	}

	bootNodeConfigPath := os.Getenv("BOOTSTRAP_NODE_CONFIG")
	if len(bootNodeConfigPath) == 0 {
		log.Fatalln("ERROR: No bootstrap image has been provided")
	}

	var bootNodeConfig node.NodeConfig

	configContent, err := os.ReadFile(bootNodeConfigPath)
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(configContent, &bootNodeConfig); err != nil {
		panic(err)
	}

	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		<-stopChan
		fmt.Println("shutting down...")
		server.Close()
	}()

	server.Get("/health", func(req *itp.Message) (*itp.Message, error) {
		payload, err := json.Marshal(map[string]any{
			"status": "ok",
		})
		if err != nil {
			return nil, err
		}
		resp, err := itp.NewResponse(req, payload)
		if err != nil {
			return nil, err
		}
		return resp, nil
	})
	server.Get("/ping", func(req *itp.Message) (*itp.Message, error) {
		payload := map[string]any{
			"message": "pong",
		}
		resp, err := itp.NewResponse(req, payload)
		if err != nil {
			return nil, err
		}
		return resp, nil
	})
	server.Post("/ack", func(req *itp.Message) (*itp.Message, error) {
		type AckPayload struct {
			NodeID node.NodeID `json:"nodeId"`
		}
		var payload AckPayload
		if err := json.Unmarshal(req.Payload, &payload); err != nil {
			return nil, err
		}

		if len(payload.NodeID) == 0 {
			return nil, fmt.Errorf("Node ID field is required")
		}

		log.Printf("Acknowledgement from client with payload: %+v\n", payload)
		if err := sessionManager.Acknowledge(payload.NodeID); err != nil {
			if sessionManager.SessionPresent(payload.NodeID) {
				fmt.Printf("ERROR: Failed to acknowledge session with ID = '%s': %v\n", payload.NodeID, err)
				if err := sessionManager.Attempt(payload.NodeID); err != nil {
					log.Printf("ERROR: Failed to decrease an attempt from session with node ID = '%s': %v\n", payload.NodeID, err)
				}
			}
			return nil, err
		}
		resp, err := itp.NewResponse(req, map[string]any{
			"status":       "success",
			"acknowledged": true,
		})
		if _, err := sessionManager.NewSession(&bootNodeConfig, time.Now().Add(30*time.Second), 2); err != nil {
			log.Printf("ERROR: Failed to spawn new session: %v\n", err)
		}
		if err != nil {
			return nil, err
		}
		return resp, nil
	})

	if _, err := sessionManager.NewSession(&bootNodeConfig, time.Now().Add(30*time.Second), 3); err != nil {
		log.Fatalf("ERROR: Failed to create new session for bootstrap node: %v\n", err)
	}

	server.Serve()
}
