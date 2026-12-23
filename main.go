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
}

type reply struct {
	Parameters jsontext.Value `json:"parameters"`
	Error      string         `json:"error"`
}

type info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Interface int    `json:"interface"`
	Digest    string `json:"digest"`
	Rootful   bool   `json:"rootful"`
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
	fmt.Printf("%+v\n", i)
}

// call sends a varlink request to the engine and decodes the reply into out.
func call(ctx context.Context, method string, params, out any) error {
	// connect
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return err
	}
	defer conn.Close()

	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	msg, err := json.Marshal(request{"org.velarx.Engine." + method, params})
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(msg, 0)); err != nil {
		return err
	}

	data, err := bufio.NewReader(conn).ReadBytes(0)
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
	if out == nil {
		return nil
	}
	return json.Unmarshal(rep.Parameters, out)
}
