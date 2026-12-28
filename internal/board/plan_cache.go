package board

import (
	"container/list"
	"sync"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

const planLimit = 128

type planKey struct {
	id      string
	version int
}

type compiledVersion struct {
	planKey
	plan *bp.Plan
}

// 仅缓存数据库中的不可变版本。淘汰时正在执行的步骤仍持有自己的计划。
type planCache struct {
	mu     sync.Mutex
	recent list.List
	index  map[planKey]*list.Element
}

func (c *planCache) get(key planKey) *bp.Plan {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.index[key]; e != nil {
		c.recent.MoveToFront(e)
		return e.Value.(compiledVersion).plan
	}
	return nil
}

func (c *planCache) put(key planKey, plan *bp.Plan) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.index == nil {
		c.index = make(map[planKey]*list.Element)
	}
	if e := c.index[key]; e != nil {
		c.recent.MoveToFront(e)
		return
	}
	c.index[key] = c.recent.PushFront(compiledVersion{key, plan})
	if c.recent.Len() > planLimit {
		old := c.recent.Remove(c.recent.Back()).(compiledVersion)
		delete(c.index, old.planKey)
	}
}
