package config

// Cache is the cache middleware's defaults for every zone: what a zone keeps in memory, how long a
// response that gives no lifetime of its own stays fresh, and whether the least recently used
// responses go when a zone is full. A route's own cache params win over these.
//
// Cache 是缓存中间件为所有缓存区提供的默认值：每个区在内存中保留多少、没有自带有效期的响应可保持多久，
// 以及区满时是否淘汰最久未用的响应。路由自己的 cache 参数优先。
type Cache struct {
	MaxSize    int64    `json:"max_size,omitempty" fit:"common" min:"0" default:"134217728" doc:"The most bytes a zone keeps in memory, bodies, fields and keys counted, when the cache middleware that takes it names no max_size: past it the least recently used responses go, unless lru is off. 128 MiB when left out or 0."`
	DefaultTTL Duration `json:"default_ttl,omitempty" fit:"common" doc:"How long a response is fresh for when it gives no lifetime of its own (no s-maxage, max-age or Expires) and the cache middleware that keeps it names no default_ttl: in place of a tenth of the time since its Last-Modified, at most a day, when left out."`
	LRU        *bool    `json:"lru,omitempty" default:"true" doc:"When a zone is full, drop its least recently used responses to keep the newest. On when left out. Off, a full zone keeps what it holds, and responses that would not fit go to their clients without being kept, until what is kept expires or is purged."`
}

// MaxBytes is the most bytes a zone keeps, or 0 when c names none. / 每个区保留的最大字节数，未设置时为 0。
func (c *Cache) MaxBytes() int64 {
	if c == nil || c.MaxSize <= 0 {
		return 0
	}
	return c.MaxSize
}

// LRUOn reports whether the least recently used responses go when a zone is full. / 区满时是否淘汰最久未用的响应。
func (c *Cache) LRUOn() bool {
	return c == nil || c.LRU == nil || *c.LRU
}

// TTL is the fresh lifetime given a response that names none, or 0 when c names none.
// TTL 为没有自带有效期的响应给出的保鲜时长，未设置时为 0。
func (c *Cache) TTL() Duration {
	if c == nil {
		return 0
	}
	return c.DefaultTTL
}
