package selfhost

import "testing"

// 探测是系统级调用，不依赖具体机器装了什么；只验证结构完整性。
func TestProbeIsolationRuntimesShape(t *testing.T) {
	list := ProbeIsolationRuntimes(true)
	if len(list) != len(isolationProbes) {
		t.Fatalf("应探测 %d 类运行时，得到 %d", len(isolationProbes), len(list))
	}
	seen := map[string]bool{}
	for _, r := range list {
		if r.Key == "" || r.Label == "" {
			t.Fatalf("运行时缺少 key/label: %+v", r)
		}
		if seen[r.Key] {
			t.Fatalf("重复 key: %s", r.Key)
		}
		seen[r.Key] = true
		if !r.Available && r.Requirement == "" {
			t.Fatalf("不可用但没给原因（站长需要看到为什么）: %s", r.Key)
		}
		// 不可用的运行时绝不能算作安全边界
		if !r.Available && r.HardBoundary && HasHardBoundary([]IsolationRuntime{r}) {
			t.Fatalf("不可用的运行时不应算安全边界: %s", r.Key)
		}
	}
}

func TestHasHardBoundary(t *testing.T) {
	// 未安装的硬边界运行时不算
	list := []IsolationRuntime{
		{Key: "gvisor", HardBoundary: true, Available: false},
	}
	if HasHardBoundary(list) {
		t.Fatal("不可用的 gVisor 不应算硬边界")
	}
	// Docker 即使可用也不算安全边界
	list = []IsolationRuntime{
		{Key: "docker", HardBoundary: false, Available: true},
	}
	if HasHardBoundary(list) {
		t.Fatal("Docker 不是安全边界")
	}
	// 已安装的硬边界运行时才算
	list = []IsolationRuntime{
		{Key: "gvisor", HardBoundary: true, Available: true},
	}
	if !HasHardBoundary(list) {
		t.Fatal("可用的 gVisor 应算硬边界")
	}
}
