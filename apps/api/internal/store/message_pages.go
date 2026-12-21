package store

import "fmt"

func NormalizeMessagePageRequest(req MessagePageRequest) (MessagePageRequest, error) {
	if req.Limit <= 0 || req.Limit > 200 {
		req.Limit = 100
	}
	count := 0
	for _, cursor := range []*int64{req.BeforeSeq, req.AfterSeq, req.AroundSeq} {
		if cursor == nil {
			continue
		}
		if *cursor < 0 {
			return req, fmt.Errorf("%w: cursor must be non-negative", ErrInvalidMessagePage)
		}
		count++
	}
	if count > 1 {
		return req, fmt.Errorf("%w: before_seq, after_seq, and around_seq are mutually exclusive", ErrInvalidMessagePage)
	}
	return req, nil
}
