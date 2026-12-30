package agents

// Slots 是一次调度扫描内的名额快照。排队中的续接让出名额，
// 只有已在执行或在本次扫描中被唤醒的调用占用项目和会话。
type Slots struct {
	remaining int
	used      map[string]int
	busy      map[string]bool
}

func NewSlots(limit int) Slots {
	return Slots{remaining: limit, used: map[string]int{}, busy: map[string]bool{}}
}

func (s *Slots) Available(projectID string, limit int, session string) bool {
	return s.remaining > 0 && (limit == 0 || s.used[projectID] < limit) && !s.busy[session]
}

func (s *Slots) Take(projectID, session string) {
	s.remaining--
	s.used[projectID]++
	if session != "" {
		s.busy[session] = true
	}
}
