package main

import (
	"encoding/json"

	"github.com/grodt-app/grodt/sdk"
)

// convergeRequest is the body of the job verb converge: the prefix of the keys of the rows to converge, and the rows
// expected, each with its key and its transaction as sdk.NewTransaction.
type convergeRequest struct {
	Prefix string `json:"prefix"`
	Rows   []struct {
		Key         string             `json:"key"`
		Transaction sdk.NewTransaction `json:"transaction"`
	} `json:"rows"`
}

// convergeJob is a call of the job verb "converge <body>" (see converge_test.go): it makes the probe's own rows of the
// call's owner under the body's prefix equal to its rows with the SDK's Converge, and finishes with the result's
// summary; an error of Converge fails the call.
func convergeJob(c *sdk.Call, body string) (sdk.JobResult, error) {
	var req convergeRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		return sdk.JobResult{}, err
	}
	expected := []sdk.Expected{}
	for _, r := range req.Rows {
		expected = append(expected, sdk.Expected{Key: r.Key, Transaction: r.Transaction})
	}
	r, err := c.Converge(req.Prefix, expected)
	if err != nil {
		return sdk.JobResult{}, err
	}
	return sdk.Done(r.Summary()), nil
}
