package runner

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestRequestCannotBeAnsweredAfterExpiryOrWithdrawal(t *testing.T) {
	for _, withdraw := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			j := new(Job)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var id string
			reply, err := j.ask(ctx, Question{Kind: "approval"}, 15*time.Minute, func(q *Question) error {
				if q != nil {
					id = q.ID
					if withdraw {
						cancel()
					}
				} else if j.Answer(id, Reply{Allow: true}) == nil {
					t.Fatal("answered after withdrawal")
				}
				return nil
			})
			if reply.Allow || (err != nil) != withdraw || j.Answer(id, Reply{Allow: true}) == nil {
				t.Fatal("revoked request accepted", reply, err)
			}
		})
	}
}
