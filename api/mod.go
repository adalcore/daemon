package api

import (
	"net"
)

type Api struct {
	listener net.Listener
}

type Request struct {
	Conn net.Conn
	Err  error
}

func New(socketPath string) (*Api, error) {
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, err
	}

	return &Api{
		listener: listener,
	}, nil
}

func (api *Api) Listen(interrupt chan struct{}, handler chan Request) {
	go func() {
		<-interrupt
		api.listener.Close()
	}()

	for {
		conn, err := api.listener.Accept()
		handler <- Request{Err: err, Conn: conn}
	}
}

func (api *Api) Close() {
	api.listener.Close()
}
