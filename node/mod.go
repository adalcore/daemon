package node

import (
	"context"
	"fmt"
	"path/filepath"
	"uuid"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

type NodeClient struct {
	client     *client.Client
	runtimeDir string
}

type Node struct {
	ID           NodeID
	ApiSocket    string
	EntryPieceID NodeID
	Pieces       []NodePiece
}

type NodePiece struct {
	ID          NodeID
	ContainerID string
	Image       string
}

type NodePieceConfig struct {
	Image string `json:"image"`
}

type NodeConfig struct {
	ApiSocket       string            `json:"apiSocket"`
	EntryPieceIndex int               `json:"entryPieceId"`
	Pieces          []NodePieceConfig `json:"pieces"`
}

type NodeID string

const LabelNodeID = "io.adalspace.com.homelab.node.id"
const EnvNodeID = "UCORE_NODE_UID"

func NewClient(runtimeDir string) (*NodeClient, error) {
	apiClient, err := client.New(client.FromEnv)
	if err != nil {
		return nil, err
	}
	return &NodeClient{
		client:     apiClient,
		runtimeDir: runtimeDir,
	}, nil
}

func (nodeClient *NodeClient) CreateNode(ctx context.Context, config *NodeConfig) (*Node, error) {
	nodeId := uuid.NewV4().String()
	apiSocket := filepath.Join(nodeClient.runtimeDir, "api.sock")

	containerConfig := &container.Config{
		Labels: map[string]string{
			LabelNodeID: nodeId,
		},
		Env: []string{
			fmt.Sprintf("%s=%s", EnvNodeID, nodeId),
		},
	}

	node := &Node{
		ID:        NodeID(nodeId),
		ApiSocket: apiSocket,
		Pieces:    []NodePiece{},
	}

	for index, piece := range config.Pieces {
		hostPiece := index == config.EntryPieceIndex

		hostConfig := &container.HostConfig{
			AutoRemove: true,
			RestartPolicy: container.RestartPolicy{
				Name: container.RestartPolicyDisabled,
			},
			NetworkMode: network.NetworkNone,
			Mounts:      []mount.Mount{},
		}
		if hostPiece {
			hostConfig.Mounts = append(hostConfig.Mounts, mount.Mount{
				Type:   mount.TypeBind,
				Source: nodeClient.runtimeDir,
				Target: "/etc/udaemon/api/",
			})
		}
		result, err := nodeClient.client.ContainerCreate(ctx, client.ContainerCreateOptions{
			Image:      piece.Image,
			Config:     containerConfig,
			HostConfig: hostConfig,
		})
		if err != nil {
			return nil, err
		}

		nodePieceID := fmt.Sprintf("%s/%s", nodeId, uuid.NewV4().String())
		node.Pieces = append(node.Pieces, NodePiece{
			ID:          NodeID(nodePieceID),
			ContainerID: result.ID,
			Image:       piece.Image,
		})
		if hostPiece {
			node.EntryPieceID = NodeID(nodePieceID)
		}
	}

	return node, nil
}

func (nodeClient *NodeClient) StartNode(node *Node) error {
	for _, piece := range node.Pieces {
		_, err := nodeClient.client.ContainerStart(context.Background(), piece.ContainerID, client.ContainerStartOptions{})
		if err != nil {
			return err
		}
	}
	return nil
}

func (nodeClient *NodeClient) StopNode(node *Node) error {
	for _, piece := range node.Pieces {
		_, err := nodeClient.client.ContainerStop(context.Background(), piece.ContainerID, client.ContainerStopOptions{})
		if err != nil {
			return err
		}
	}
	return nil
}

func (nodeClient *NodeClient) RemoveNode(node *Node) error {
	for _, piece := range node.Pieces {
		_, err := nodeClient.client.ContainerRemove(context.Background(), piece.ContainerID, client.ContainerRemoveOptions{RemoveVolumes: true, RemoveLinks: true, Force: true})
		if err != nil {
			return err
		}
	}
	return nil
}

// func createContainer(image string) {
// 	apiClient, err := client.New(client.FromEnv)
// 	if err != nil {
// 		panic(err)
// 	}
// 	defer apiClient.Close()
//
// 	pwd, err := os.Getwd()
// 	if err != nil {
// 		panic(err)
// 	}
//
// 	createResult, err := apiClient.ContainerCreate(context.Background(), client.ContainerCreateOptions{
// 		Image: image,
// 		HostConfig: &container.HostConfig{
// 			Mounts: []mount.Mount{{
// 				Type:   mount.TypeBind,
// 				Source: filepath.Join(pwd, "socket/"),
// 				Target: "/etc/udaemon/api/",
// 			}},
// 		},
// 	})
// 	if err != nil {
// 		panic(err)
// 	}
//
// 	fmt.Printf("ID of the container: %s\n", createResult.ID)
//
// 	_, err = apiClient.ContainerStart(context.Background(), createResult.ID, client.ContainerStartOptions{})
// 	if err != nil {
// 		panic(err)
// 	}
//
// 	timeout := 5
// 	_, err = apiClient.ContainerStop(context.Background(), createResult.ID, client.ContainerStopOptions{
// 		Timeout: &timeout,
// 	})
// 	if err != nil {
// 		panic(err)
// 	}
//
// 	_, err = apiClient.ContainerRemove(context.Background(), createResult.ID, client.ContainerRemoveOptions{
// 		RemoveVolumes: true,
// 	})
// 	if err != nil {
// 		panic(err)
// 	}
// }
