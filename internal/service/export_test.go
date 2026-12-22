package service

import "context"

func (s *Scheduler) ProcessDueForTest(ctx context.Context) { s.processDue(ctx) }
