// SPDX-License-Identifier: AGPL-3.0-or-later

package bifrost

import (
	"bytes"
	"io"
	"net/http"
)

// fakeDoer is a scripted HTTP transport for hermetic tests: it records every
// request and returns a pre-scripted (status, body) per call index. This is the
// injected seam that lets the HTTP client be exercised without a live gateway —
// no device is ever contacted.
type fakeResp struct {
	status int
	body   string
	err    error
}

type fakeDoer struct {
	responses []fakeResp
	reqs      []*http.Request
	bodies    []string
	idx       int
}

func (f *fakeDoer) Do(req *http.Request) (*http.Response, error) {
	f.reqs = append(f.reqs, req)
	var body string
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		body = string(b)
	}
	f.bodies = append(f.bodies, body)
	var r fakeResp
	if f.idx < len(f.responses) {
		r = f.responses[f.idx]
	} else {
		r = fakeResp{status: http.StatusOK, body: "{}"}
	}
	f.idx++
	if r.err != nil {
		return nil, r.err
	}
	status := r.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(bytes.NewBufferString(r.body)),
		Header:     make(http.Header),
	}, nil
}

// fakeExec is a scripted Executor for hermetic tests of the SSH-driven
// install/service logic: it records each command and returns a scripted
// (stdout, err) per call index. No host is ever contacted.
type fakeExecResp struct {
	out string
	err error
}

type fakeExec struct {
	responses []fakeExecResp
	calls     []string
	stdins    []string
	idx       int
}

func (f *fakeExec) Run(cmd string, stdin []byte) ([]byte, error) {
	f.calls = append(f.calls, cmd)
	f.stdins = append(f.stdins, string(stdin))
	var r fakeExecResp
	if f.idx < len(f.responses) {
		r = f.responses[f.idx]
	}
	f.idx++
	return []byte(r.out), r.err
}
