package cache

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/module"
)

// TestDefaultsFromConfig checks that the config's cache member fills in what the middleware leaves
// out: a zone's size and default lifetime, and whether a full zone evicts the least recently used.
// / TestDefaultsFromConfig 检查配置的 cache 成员补全中间件未写的参数：缓存区大小与默认保鲜时长，以及区满时是否
// 淘汰最久未用的响应。
func TestDefaultsFromConfig(t *testing.T) {
	off := false
	env := &module.Env{Cache: &config.Cache{MaxSize: 8 << 20, DefaultTTL: config.Duration(time.Minute), LRU: &off}}
	v, err := config.ParseValue([]byte(`{"module": "cache", "params": {"zone": "defaults-test"}}`), "middleware")
	if err != nil {
		t.Fatal(err)
	}
	var ref config.ModuleRef
	if err := v.Decode(&ref); err != nil {
		t.Fatal(err)
	}
	m, err := module.Load(module.Middlewares, ref, env)
	if err != nil {
		t.Fatal(err)
	}
	c := m.(*Cache)
	defer c.Cleanup()
	if c.MaxBytes != 8<<20 || c.DefaultTTL != config.Duration(time.Minute) {
		t.Errorf("defaults: max_bytes %d, default_ttl %v", c.MaxBytes, c.DefaultTTL)
	}
	// The middleware's own params still win. / 中间件自己的参数仍然优先。
	v, err = config.ParseValue([]byte(`{"module": "cache", "params": {"zone": "defaults-test", "max_bytes": 4194304, "default_ttl": "2m"}}`), "middleware")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Decode(&ref); err != nil {
		t.Fatal(err)
	}
	m, err = module.Load(module.Middlewares, ref, env)
	if err != nil {
		t.Fatal(err)
	}
	c = m.(*Cache)
	defer c.Cleanup()
	if c.MaxBytes != 4<<20 || c.DefaultTTL != config.Duration(2*time.Minute) {
		t.Errorf("own params: max_bytes %d, default_ttl %v", c.MaxBytes, c.DefaultTTL)
	}
}

// TestNoLRU checks a zone with LRU off: a full shard keeps what it holds, and a response that does
// not fit goes without being kept, rather than dropping an older one.
// / TestNoLRU 检查关闭 LRU 的缓存区：满的分片保留已有内容，放不下的响应不被保留，而不是淘汰更早的。
func TestNoLRU(t *testing.T) {
	// A store of 16 shards of 4096 bytes: the keys are picked from one shard, so that the third does
	// not fit beside the two before it. / 16 个分片、每片 4096 字节：三个键取自同一分片，第三个因此放不下。
	s := newStore("no-lru", shards*4096, false)
	first := "/k0"
	var keys []string
	for i := 0; len(keys) < 3; i++ {
		k := fmt.Sprintf("/k%d", i)
		if s.shard(k) == s.shard(first) {
			keys = append(keys, k)
		}
	}
	for i, k := range keys {
		body := make([]byte, 1200)
		body[0] = byte('a' + i)
		kept := s.put(k, &entry{status: 200, header: http.Header{}, body: body})
		if i < 2 && !kept {
			t.Fatalf("%q was not kept", k)
		}
		if i == 2 && kept {
			t.Fatal("a response that does not fit in a full zone was kept")
		}
	}
	if e, _ := s.get(keys[0], nil); e == nil {
		t.Error("the zone dropped an older response with LRU off")
	}
	if e, _ := s.get(keys[2], nil); e != nil {
		t.Error("a response that did not fit is served")
	}
}
