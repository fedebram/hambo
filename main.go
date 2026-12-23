package main

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log"
	"net"
	"time"
)

const socket = "/run/velarx/engine/engine.sock"

// for now we just place the velarx digest interface in a cost.
// Later we can generate the digest from the interface file.

// velarx commit 2c2bcdf3
const (
	velarxVersion   = "0.1.0"
	velarxInterface = 1
	velarxDigest    = "ee952659c42edba0"
)

type request struct {
	Method     string `json:"method"`
	Parameters any    `json:"parameters,omitzero"`
	More       bool   `json:"more,omitzero"`
}

type reply struct {
	Parameters jsontext.Value `json:"parameters"`
	Continues  bool           `json:"continues"`
	Error      string         `json:"error"`
}

type info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Interface int    `json:"interface"`
	Digest    string `json:"digest"`
	Rootful   bool   `json:"rootful"`
}

type container struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Image  string            `json:"image"`
	State  string            `json:"state"`
	Labels map[string]string `json:"labels"`
}

type filter struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

type listParams struct {
	Filters   []filter `json:"filters"`
	All       bool     `json:"all"`
	Size      bool     `json:"size"`
	Namespace bool     `json:"namespace"`
	Limit     int      `json:"limit"`
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var i info
	if err := call(ctx, "GetInfo", nil, &i); err != nil {
		log.Fatal(err)
	}
	if i.Version != velarxVersion || i.Interface != velarxInterface || i.Digest != velarxDigest {
		log.Fatalf("unsupported velarx: got version %s, interface %d, digest %s; want %s, %d, %s",
			i.Version, i.Interface, i.Digest, velarxVersion, velarxInterface, velarxDigest)
	}

	containers, err := listContainers(ctx)
	if err != nil {
		log.Fatal(err)
	}
	for _, c := range containers {
		fmt.Println(c.Name, c.Image, c.State)
	}
}

// listContainers returns all the containers, stopped ones too.
func listContainers(ctx context.Context) ([]container, error) {
	req := request{
		Method:     "ContainerList",
		Parameters: listParams{All: true, Limit: -1},
		More:       true,
	}
	var list []container
	err := stream(ctx, req, func(params jsontext.Value) error {
		var out struct {
			Container *container `json:"container"`
		}
		if err := json.Unmarshal(params, &out); err != nil {
			return err
		}
		if out.Container != nil {
			list = append(list, *out.Container)
		}
		return nil
	})
	return list, err
}

// call sends a varlink request to the engine and decodes the reply into out.
func call(ctx context.Context, method string, params, out any) error {
	req := request{Method: method, Parameters: params}
	return stream(ctx, req, func(params jsontext.Value) error {
		if out == nil {
			return nil
		}
		return json.Unmarshal(params, out)
	})
}

// stream sends a varlink request to the engine and calls fn with the
// parameters of each reply.
func stream(ctx context.Context, req request, fn func(params jsontext.Value) error) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return err
	}
	defer conn.Close()

	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	method := req.Method
	req.Method = "org.velarx.Engine." + method
	msg, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(msg, 0)); err != nil {
		return err
	}

	r := bufio.NewReader(conn)
	for {
		data, err := r.ReadBytes(0)
		if err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		var rep reply
		if err := json.Unmarshal(data[:len(data)-1], &rep); err != nil {
			return err
		}
		if rep.Error != "" {
			return fmt.Errorf("%s: %s %s", method, rep.Error, rep.Parameters)
		}
		if err := fn(rep.Parameters); err != nil {
			return err
		}
		if !rep.Continues {
			return nil
		}
	}
}
