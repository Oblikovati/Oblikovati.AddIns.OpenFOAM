// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

// callLimit is the longest time of one call. The deactivation is the slowest one, because Flow
// ends its programs in it.
const callLimit = 90 * time.Second

// automation is the connection to the desktop: one JSON object on each line, in both
// directions. It implements client.Caller.
type automation struct {
	mu      sync.Mutex
	conn    net.Conn
	replies *bufio.Reader
	last    uint64 // the ID of the last call
}

type automationCall struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type automationReply struct {
	ID    uint64          `json:"id"`
	OK    json.RawMessage `json:"ok"`
	Error string          `json:"error"`
}

func connect(address string) (*automation, error) {
	conn, err := net.Dial("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("connect to the desktop at %q: %w", address, err)
	}
	return &automation{conn: conn, replies: bufio.NewReader(conn)}, nil
}

// Call implements client.Caller.
//
//	raw, err := line.Call("documents.list", nil)
func (a *automation) Call(method string, req []byte) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if req == nil {
		req = []byte("{}")
	}
	a.last++
	err := a.conn.SetDeadline(time.Now().Add(callLimit))
	err = errors.Join(err, json.NewEncoder(a.conn).Encode(automationCall{ID: a.last, Method: method, Params: req}))
	if err != nil {
		return nil, fmt.Errorf("%s: send the call: %w", method, err)
	}
	reply, err := a.answer()
	if err != nil {
		return nil, fmt.Errorf("%s: read the reply: %w", method, err)
	}
	if reply.Error != "" {
		return nil, errors.New(reply.Error)
	}
	return reply.OK, nil
}

// answer reads until the reply to the last call. A line without an ID is an event. The host
// sends only viewport.picked, and only to the client that started the pick, so a pick of Flow
// does not come here.
func (a *automation) answer() (automationReply, error) {
	for {
		line, err := a.replies.ReadBytes('\n')
		if err != nil {
			return automationReply{}, err
		}
		var reply automationReply
		if err := json.Unmarshal(line, &reply); err != nil {
			return automationReply{}, fmt.Errorf("%.200q: %w, expected one JSON object", line, err)
		}
		if reply.ID == a.last {
			return reply, nil
		}
	}
}
